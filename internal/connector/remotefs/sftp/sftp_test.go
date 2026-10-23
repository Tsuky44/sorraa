package sftp_test

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"io"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	pkgsftp "github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"

	"github.com/Tsuky44/sorraa/internal/connector/remotefs/sftp"
	"github.com/Tsuky44/sorraa/internal/core"
)

// serve starts an SFTP server of this process on a free port, serving the
// disk, and returns the share that reaches it.
func serve(t *testing.T) core.RemoteShare {
	t.Helper()

	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(key)
	if err != nil {
		t.Fatal(err)
	}
	config := &ssh.ServerConfig{
		PasswordCallback: func(conn ssh.ConnMetadata, password []byte) (*ssh.Permissions, error) {
			if conn.User() == "me" && string(password) == "secret" {
				return nil, nil
			}

			return nil, errors.New("denied")
		},
	}
	config.AddHostKey(signer)

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go handle(conn, config)
		}
	}()

	port := listener.Addr().(*net.TCPAddr).Port
	share, err := core.NewRemoteShare(core.RemoteShareDraft{
		Name: "Seedbox", Protocol: core.RemoteShareSFTP, Host: "127.0.0.1", Port: port, Username: "me", Password: "secret",
	})
	if err != nil {
		t.Fatal(err)
	}

	return share
}

func handle(conn net.Conn, config *ssh.ServerConfig) {
	_, channels, requests, err := ssh.NewServerConn(conn, config)
	if err != nil {
		return
	}
	go ssh.DiscardRequests(requests)
	for newChannel := range channels {
		if newChannel.ChannelType() != "session" {
			_ = newChannel.Reject(ssh.UnknownChannelType, "session only")

			continue
		}
		channel, requests, err := newChannel.Accept()
		if err != nil {
			return
		}
		go func() {
			for request := range requests {
				ok := request.Type == "subsystem" && len(request.Payload) >= 8 && string(request.Payload[4:]) == "sftp"
				_ = request.Reply(ok, nil)
				if ok {
					server, err := pkgsftp.NewServer(channel)
					if err == nil {
						_ = server.Serve()
					}
					_ = channel.Close()
				}
			}
		}()
	}
}

// remotePath is how the server names a folder of the disk.
func remotePath(dir string) string { return filepath.ToSlash(dir) }

func TestListOpenAndRemoveOnAnSFTPShare(t *testing.T) {
	t.Parallel()

	share := serve(t)
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "Film (2020)", "Extras"), 0o755); err != nil {
		t.Fatal(err)
	}
	film := filepath.Join(dir, "Film (2020)", "film.mkv")
	for file, text := range map[string]string{film: "video", filepath.Join(dir, "Film (2020)", "Extras", "making-of.mkv"): "extra"} {
		if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	ctx := context.Background()
	remote, err := sftp.New().Dial(ctx, share)
	if err != nil {
		t.Fatalf("Dial() error = %v", err)
	}
	t.Cleanup(func() { _ = remote.Close() })
	if remote.HostKey() == "" {
		t.Error("HostKey() is empty after a connection, want the fingerprint seen")
	}

	entries, err := remote.List(ctx, remotePath(filepath.Join(dir, "Film (2020)")))
	if err != nil {
		t.Fatalf("List(folder) error = %v", err)
	}
	var names []string
	for _, entry := range entries {
		names = append(names, entry.Path)
	}
	slices.Sort(names)
	if !slices.Equal(names, []string{"Extras/making-of.mkv", "film.mkv"}) {
		t.Errorf("List(folder) = %v, want both files, relative to the folder", names)
	}

	single, err := remote.List(ctx, remotePath(film))
	if err != nil || len(single) != 1 || single[0].Path != "" || single[0].Size != 5 {
		t.Errorf("List(file) = %+v, %v; want the file itself, sized", single, err)
	}
	if _, err := remote.List(ctx, remotePath(filepath.Join(dir, "missing"))); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("List(missing) error = %v, want fs.ErrNotExist", err)
	}

	in, err := remote.Open(ctx, remotePath(film))
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	got, _ := io.ReadAll(in)
	_ = in.Close()
	if string(got) != "video" {
		t.Errorf("Open() read %q, want %q", got, "video")
	}

	if err := remote.Remove(ctx, remotePath(film)); err != nil {
		t.Fatalf("Remove() error = %v", err)
	}
	if _, err := os.Stat(film); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the file is still there after Remove(): %v", err)
	}
}

func TestDialNamesTheFailure(t *testing.T) {
	t.Parallel()

	share := serve(t)
	ctx := context.Background()

	wrong := share
	wrong.Password = "not-the-password"
	if _, err := sftp.New().Dial(ctx, wrong); !errors.Is(err, core.ErrRemoteShareUnauthorized) {
		t.Errorf("Dial(wrong password) error = %v, want %v", err, core.ErrRemoteShareUnauthorized)
	} else if got := err.Error(); strings.Contains(got, "not-the-password") {
		t.Errorf("the error quotes the password: %q", got)
	}

	// The key pinned is the one the host shows.
	first, err := sftp.New().Dial(ctx, share)
	if err != nil {
		t.Fatal(err)
	}
	pinned := share
	pinned.HostKey = first.HostKey()
	_ = first.Close()
	again, err := sftp.New().Dial(ctx, pinned)
	if err != nil {
		t.Fatalf("Dial(pinned) error = %v", err)
	}
	_ = again.Close()

	pinned.HostKey = "SHA256:another"
	if _, err := sftp.New().Dial(ctx, pinned); !errors.Is(err, core.ErrRemoteShareHostKeyChanged) {
		t.Errorf("Dial(another key) error = %v, want %v", err, core.ErrRemoteShareHostKeyChanged)
	}

	closed := share
	closed.Port = 1
	if _, err := sftp.New().Dial(ctx, closed); !errors.Is(err, core.ErrRemoteShareUnreachable) {
		t.Errorf("Dial(closed port) error = %v, want %v", err, core.ErrRemoteShareUnreachable)
	}
}
