// Package ftp reads files from a remote share over FTP, or over FTP with an
// explicit TLS upgrade (FTPS).
//
// No error this package returns carries the password of the share. FTP has
// no host key: nothing is pinned.
package ftp

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/textproto"
	"path"
	"strconv"
	"strings"
	"time"

	pkgftp "github.com/jlaffaye/ftp"

	"github.com/Tsuky44/sorraa/internal/core"
)

// dialTimeout bounds the connection and the login; commandTimeout bounds
// the wait for the answer of the host.
const (
	dialTimeout    = 30 * time.Second
	commandTimeout = 60 * time.Second
)

// Connector opens FTP and FTPS remote shares.
type Connector struct {
	timeout time.Duration
}

// New returns a connector.
func New() *Connector { return &Connector{timeout: dialTimeout} }

// Dial connects to the share and logs in. It returns an error wrapping
// core.ErrRemoteShareUnreachable or core.ErrRemoteShareUnauthorized.
func (c *Connector) Dial(ctx context.Context, share core.RemoteShare) (core.RemoteFS, error) {
	options := []pkgftp.DialOption{
		pkgftp.DialWithContext(ctx),
		pkgftp.DialWithDialer(net.Dialer{Timeout: c.timeout}),
		pkgftp.DialWithTimeout(commandTimeout),
	}
	if share.Protocol == core.RemoteShareFTPS {
		options = append(options, pkgftp.DialWithExplicitTLS(&tls.Config{ServerName: share.Host, MinVersion: tls.VersionTLS12}))
	}

	conn, err := pkgftp.Dial(net.JoinHostPort(share.Host, strconv.Itoa(share.Port)), options...)
	if err != nil {
		return nil, fmt.Errorf("%w: %s", core.ErrRemoteShareUnreachable, describe(err))
	}
	username, password := share.Username, share.Password
	if username == "" {
		username, password = "anonymous", "anonymous"
	}
	if err := conn.Login(username, password); err != nil {
		_ = conn.Quit()

		var protocolErr *textproto.Error
		if errors.As(err, &protocolErr) && (protocolErr.Code == pkgftp.StatusNotLoggedIn || protocolErr.Code == pkgftp.StatusBadArguments) {
			return nil, fmt.Errorf("%w: the user name or the password is wrong", core.ErrRemoteShareUnauthorized)
		}

		return nil, fmt.Errorf("%w: %s", core.ErrRemoteShareUnreachable, describe(err))
	}

	return &remote{conn: conn}, nil
}

// describe returns what an error says, as one line.
func describe(err error) string {
	return strings.Join(strings.Fields(err.Error()), " ")
}

type remote struct {
	conn *pkgftp.ServerConn
}

// HostKey is empty: FTP hosts show none.
func (r *remote) HostKey() string { return "" }

func (r *remote) Close() error { return r.conn.Quit() }

func (r *remote) List(ctx context.Context, folder string) ([]core.RemoteEntry, error) {
	if err := r.conn.ChangeDir(folder); err != nil {
		// Not a folder: a file, or nothing.
		size, sizeErr := r.conn.FileSize(folder)
		if sizeErr != nil {
			return nil, fmt.Errorf("stat %s: %w: %w", folder, fs.ErrNotExist, sizeErr)
		}

		return []core.RemoteEntry{{Size: size}}, nil
	}

	var entries []core.RemoteEntry
	walker := r.conn.Walk(folder)
	for walker.Next() {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if walker.Stat().Type != pkgftp.EntryTypeFile {
			continue
		}
		relative := strings.TrimPrefix(strings.TrimPrefix(walker.Path(), strings.TrimRight(folder, "/")), "/")
		entries = append(entries, core.RemoteEntry{Path: path.Clean(relative), Size: int64(walker.Stat().Size)}) //nolint:gosec // a file size
	}
	if err := walker.Err(); err != nil {
		return nil, fmt.Errorf("list %s: %w", folder, err)
	}

	return entries, nil
}

// Open reads a file. The connection serves one transfer at a time: the
// reader is closed before anything else is asked of it.
func (r *remote) Open(_ context.Context, file string) (io.ReadCloser, error) {
	response, err := r.conn.Retr(file)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", file, err)
	}

	return response, nil
}

func (r *remote) Remove(_ context.Context, file string) error {
	if err := r.conn.Delete(file); err != nil {
		return fmt.Errorf("remove %s: %w", file, err)
	}

	return nil
}
