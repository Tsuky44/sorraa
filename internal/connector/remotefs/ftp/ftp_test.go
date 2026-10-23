package ftp_test

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Tsuky44/sorraa/internal/connector/remotefs/ftp"
	"github.com/Tsuky44/sorraa/internal/core"
)

// serve starts a small FTP server of this process, with the passive mode
// and the Unix listing, serving the folder root; it returns the share that
// reaches it.
func serve(t *testing.T, root string) core.RemoteShare {
	t.Helper()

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
			go session(conn, root)
		}
	}()

	share, err := core.NewRemoteShare(core.RemoteShareDraft{
		Name: "Seedbox", Protocol: core.RemoteShareFTP, Host: "127.0.0.1", Port: listener.Addr().(*net.TCPAddr).Port,
		Username: "me", Password: "secret",
	})
	if err != nil {
		t.Fatal(err)
	}

	return share
}

func session(conn net.Conn, root string) {
	defer func() { _ = conn.Close() }()
	reply := func(format string, args ...any) { _, _ = fmt.Fprintf(conn, format+"\r\n", args...) }
	local := func(p string) string { return filepath.Join(root, filepath.FromSlash(strings.TrimPrefix(p, "/"))) }
	reply("220 ready")

	var (
		data net.Listener
		user string
	)
	scanner := bufio.NewScanner(conn)
	for scanner.Scan() {
		command, argument, _ := strings.Cut(scanner.Text(), " ")
		switch strings.ToUpper(command) {
		case "USER":
			user = argument
			reply("331 password please")
		case "PASS":
			if user == "me" && argument == "secret" {
				reply("230 welcome")
			} else {
				reply("530 not logged in")
			}
		case "FEAT":
			reply("211 no extensions")
		case "TYPE", "OPTS":
			reply("200 ok")
		case "CWD":
			if info, err := os.Stat(local(argument)); err == nil && info.IsDir() {
				reply("250 ok")
			} else {
				reply("550 no such folder")
			}
		case "SIZE":
			if info, err := os.Stat(local(argument)); err == nil && !info.IsDir() {
				reply("213 %d", info.Size())
			} else {
				reply("550 no such file")
			}
		case "PASV":
			data, _ = net.Listen("tcp", "127.0.0.1:0")
			port := data.Addr().(*net.TCPAddr).Port
			reply("227 Entering Passive Mode (127,0,0,1,%d,%d)", port/256, port%256)
		case "LIST", "RETR":
			var payload []byte
			path := local(argument)
			if strings.ToUpper(command) == "RETR" {
				var err error
				if payload, err = os.ReadFile(path); err != nil {
					reply("550 no such file")

					continue
				}
			} else {
				entries, err := os.ReadDir(path)
				if err != nil {
					reply("550 no such folder")

					continue
				}
				for _, entry := range entries {
					info, _ := entry.Info()
					mode := "-rw-r--r--"
					if entry.IsDir() {
						mode = "drwxr-xr-x"
					}
					payload = fmt.Appendf(payload, "%s 1 user group %d Jan 01 2020 %s\r\n", mode, info.Size(), entry.Name())
				}
			}
			reply("150 here it comes")
			out, err := data.Accept()
			if err == nil {
				_, _ = out.Write(payload)
				_ = out.Close()
			}
			_ = data.Close()
			reply("226 done")
		case "DELE":
			if err := os.Remove(local(argument)); err != nil {
				reply("550 cannot remove")
			} else {
				reply("250 removed")
			}
		case "QUIT":
			reply("221 bye")

			return
		default:
			reply("502 not implemented")
		}
	}
}

func TestListOpenAndRemoveOnAnFTPShare(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "downloads", "Film", "Extras"), 0o755); err != nil {
		t.Fatal(err)
	}
	film := filepath.Join(root, "downloads", "Film", "film.mkv")
	for file, text := range map[string]string{film: "video", filepath.Join(root, "downloads", "Film", "Extras", "making-of.mkv"): "extra"} {
		if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	ctx := context.Background()
	remote, err := ftp.New().Dial(ctx, serve(t, root))
	if err != nil {
		t.Fatalf("Dial() error = %v", err)
	}
	t.Cleanup(func() { _ = remote.Close() })
	if remote.HostKey() != "" {
		t.Errorf("HostKey() = %q, want none for FTP", remote.HostKey())
	}

	entries, err := remote.List(ctx, "/downloads/Film")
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

	single, err := remote.List(ctx, "/downloads/Film/film.mkv")
	if err != nil || len(single) != 1 || single[0].Path != "" || single[0].Size != 5 {
		t.Errorf("List(file) = %+v, %v; want the file itself, sized", single, err)
	}
	if _, err := remote.List(ctx, "/downloads/missing"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("List(missing) error = %v, want fs.ErrNotExist", err)
	}

	in, err := remote.Open(ctx, "/downloads/Film/film.mkv")
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	got, _ := io.ReadAll(in)
	if err := in.Close(); err != nil || string(got) != "video" {
		t.Errorf("Open() read %q, closed with %v; want %q", got, err, "video")
	}

	if err := remote.Remove(ctx, "/downloads/Film/film.mkv"); err != nil {
		t.Fatalf("Remove() error = %v", err)
	}
	if _, err := os.Stat(film); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the file is still there after Remove(): %v", err)
	}
}

func TestDialNamesTheFailure(t *testing.T) {
	t.Parallel()

	share := serve(t, t.TempDir())
	ctx := context.Background()

	wrong := share
	wrong.Password = "not-the-password"
	_, err := ftp.New().Dial(ctx, wrong)
	if !errors.Is(err, core.ErrRemoteShareUnauthorized) {
		t.Errorf("Dial(wrong password) error = %v, want %v", err, core.ErrRemoteShareUnauthorized)
	} else if strings.Contains(err.Error(), "not-the-password") {
		t.Errorf("the error quotes the password: %q", err)
	}

	closed := share
	closed.Port = 1
	if _, err := ftp.New().Dial(ctx, closed); !errors.Is(err, core.ErrRemoteShareUnreachable) {
		t.Errorf("Dial(closed port) error = %v, want %v", err, core.ErrRemoteShareUnreachable)
	}
}
