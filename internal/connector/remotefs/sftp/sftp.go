// Package sftp reads files from a remote share over SFTP, through SSH.
//
// No error this package returns carries the password of the share. The
// host key is checked against the fingerprint pinned on the first
// connection (ADR 0019).
package sftp

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"path"
	"strconv"
	"strings"
	"time"

	pkgsftp "github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"

	"github.com/Tsuky44/sorraa/internal/core"
)

// dialTimeout bounds the connection and the login.
const dialTimeout = 30 * time.Second

// Connector opens SFTP remote shares.
type Connector struct {
	timeout time.Duration
}

// New returns a connector.
func New() *Connector { return &Connector{timeout: dialTimeout} }

// Dial connects to the share and logs in. It returns an error wrapping
// core.ErrRemoteShareUnreachable, core.ErrRemoteShareUnauthorized or
// core.ErrRemoteShareHostKeyChanged.
func (c *Connector) Dial(ctx context.Context, share core.RemoteShare) (core.RemoteFS, error) {
	seen := ""
	config := &ssh.ClientConfig{
		User: share.Username,
		Auth: []ssh.AuthMethod{
			ssh.Password(share.Password),
			ssh.KeyboardInteractive(func(_, _ string, questions []string, _ []bool) ([]string, error) {
				answers := make([]string, len(questions))
				for i := range answers {
					answers[i] = share.Password
				}

				return answers, nil
			}),
		},
		HostKeyCallback: func(_ string, _ net.Addr, key ssh.PublicKey) error {
			seen = ssh.FingerprintSHA256(key)
			if share.HostKey != "" && share.HostKey != seen {
				return core.ErrRemoteShareHostKeyChanged
			}

			return nil
		},
		Timeout: c.timeout,
	}

	address := net.JoinHostPort(share.Host, strconv.Itoa(share.Port))
	dialer := net.Dialer{Timeout: c.timeout}
	conn, err := dialer.DialContext(ctx, "tcp", address)
	if err != nil {
		return nil, fmt.Errorf("%w: %s", core.ErrRemoteShareUnreachable, describe(err))
	}
	// The handshake has no context: a deadline stops a host that stays mute.
	_ = conn.SetDeadline(time.Now().Add(c.timeout))
	sshConn, channels, requests, err := ssh.NewClientConn(conn, address, config)
	if err != nil {
		_ = conn.Close()

		return nil, handshakeError(err)
	}
	_ = conn.SetDeadline(time.Time{})

	client := ssh.NewClient(sshConn, channels, requests)
	sftpClient, err := pkgsftp.NewClient(client)
	if err != nil {
		_ = client.Close()

		return nil, fmt.Errorf("%w: the host does not offer SFTP: %s", core.ErrRemoteShareUnreachable, describe(err))
	}

	return &remote{ssh: client, sftp: sftpClient, hostKey: seen}, nil
}

// handshakeError names why the SSH handshake failed.
func handshakeError(err error) error {
	switch {
	case errors.Is(err, core.ErrRemoteShareHostKeyChanged):
		return fmt.Errorf("%w: the host shows another key than the one pinned, nothing was sent to it", core.ErrRemoteShareHostKeyChanged)
	case strings.Contains(err.Error(), "unable to authenticate"):
		return fmt.Errorf("%w: the user name or the password is wrong", core.ErrRemoteShareUnauthorized)
	default:
		return fmt.Errorf("%w: %s", core.ErrRemoteShareUnreachable, describe(err))
	}
}

// describe returns what an error says, as one line.
func describe(err error) string {
	return strings.Join(strings.Fields(err.Error()), " ")
}

type remote struct {
	ssh     *ssh.Client
	sftp    *pkgsftp.Client
	hostKey string
}

func (r *remote) HostKey() string { return r.hostKey }

func (r *remote) Close() error {
	return errors.Join(r.sftp.Close(), r.ssh.Close())
}

func (r *remote) List(ctx context.Context, folder string) ([]core.RemoteEntry, error) {
	info, err := r.sftp.Stat(folder)
	if err != nil {
		return nil, fmt.Errorf("stat %s: %w", folder, normalise(err))
	}
	if !info.IsDir() {
		return []core.RemoteEntry{{Size: info.Size()}}, nil
	}

	var entries []core.RemoteEntry
	walker := r.sftp.Walk(folder)
	for walker.Step() {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if err := walker.Err(); err != nil {
			return nil, fmt.Errorf("list %s: %w", folder, normalise(err))
		}
		if walker.Stat().IsDir() {
			continue
		}
		relative := strings.TrimPrefix(strings.TrimPrefix(walker.Path(), strings.TrimRight(folder, "/")), "/")
		entries = append(entries, core.RemoteEntry{Path: path.Clean(relative), Size: walker.Stat().Size()})
	}

	return entries, nil
}

func (r *remote) Open(_ context.Context, file string) (io.ReadCloser, error) {
	opened, err := r.sftp.Open(file)
	if err != nil {
		return nil, normalise(err)
	}

	return opened, nil
}

func (r *remote) Remove(_ context.Context, file string) error {
	if err := r.sftp.Remove(file); err != nil {
		return normalise(err)
	}

	return nil
}

// normalise makes a missing file an fs.ErrNotExist, whatever the server
// says.
func normalise(err error) error {
	var status *pkgsftp.StatusError
	if errors.As(err, &status) && status.FxCode() == pkgsftp.ErrSSHFxNoSuchFile {
		return fmt.Errorf("%w: %w", fs.ErrNotExist, err)
	}

	return err
}
