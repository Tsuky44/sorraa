// Package smb reads files from a remote share over SMB, the protocol of
// Windows and Samba network shares.
//
// No error this package returns carries the password of the share. SMB has
// no host key: nothing is pinned.
package smb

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

	smb2 "github.com/cloudsoda/go-smb2"

	"github.com/Tsuky44/sorraa/internal/core"
)

// dialTimeout bounds the connection and the login.
const dialTimeout = 30 * time.Second

// Connector opens SMB remote shares.
type Connector struct {
	timeout time.Duration
}

// New returns a connector.
func New() *Connector { return &Connector{timeout: dialTimeout} }

// Dial connects to the host, logs in and mounts the share. It returns an
// error wrapping core.ErrRemoteShareUnreachable or
// core.ErrRemoteShareUnauthorized.
func (c *Connector) Dial(ctx context.Context, share core.RemoteShare) (core.RemoteFS, error) {
	domain, user := "", share.Username
	if before, after, found := strings.Cut(user, `\`); found {
		domain, user = before, after
	}
	dialer := &smb2.Dialer{Initiator: &smb2.NTLMInitiator{User: user, Password: share.Password, Domain: domain}}

	dialCtx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	session, err := dialer.Dial(dialCtx, net.JoinHostPort(share.Host, strconv.Itoa(share.Port)))
	if err != nil {
		return nil, dialError(err)
	}
	session = session.WithContext(ctx)

	mounted, err := session.Mount(share.Share)
	if err != nil {
		_ = session.Logoff()

		return nil, fmt.Errorf("%w: the host has no share %q, or this user may not open it: %s",
			core.ErrRemoteShareUnreachable, share.Share, describe(err))
	}

	return &remote{session: session, share: mounted.WithContext(ctx)}, nil
}

// dialError names why connecting or logging in failed.
func dialError(err error) error {
	text := strings.ToUpper(err.Error())
	if strings.Contains(text, "LOGON_FAILURE") || strings.Contains(text, "ACCESS_DENIED") || strings.Contains(text, "ACCOUNT_") {
		return fmt.Errorf("%w: the user name or the password is wrong", core.ErrRemoteShareUnauthorized)
	}

	return fmt.Errorf("%w: %s", core.ErrRemoteShareUnreachable, describe(err))
}

// describe returns what an error says, as one line.
func describe(err error) string {
	return strings.Join(strings.Fields(err.Error()), " ")
}

type remote struct {
	session *smb2.Session
	share   *smb2.Share
}

// HostKey is empty: SMB hosts show none.
func (r *remote) HostKey() string { return "" }

func (r *remote) Close() error {
	return errors.Join(r.share.Umount(), r.session.Logoff())
}

// inShare turns a path with slashes into one relative to the root of the
// share.
func inShare(p string) string {
	return strings.Trim(path.Clean("/"+p), "/")
}

func (r *remote) List(ctx context.Context, folder string) ([]core.RemoteEntry, error) {
	root := inShare(folder)
	info, err := r.share.Stat(root)
	if err != nil {
		return nil, fmt.Errorf("stat %s: %w", folder, err)
	}
	if !info.IsDir() {
		return []core.RemoteEntry{{Size: info.Size()}}, nil
	}

	var entries []core.RemoteEntry
	err = fs.WalkDir(r.share.DirFS(root), ".", func(file string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		entries = append(entries, core.RemoteEntry{Path: file, Size: info.Size()})

		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("list %s: %w", folder, err)
	}

	return entries, nil
}

func (r *remote) Open(_ context.Context, file string) (io.ReadCloser, error) {
	opened, err := r.share.Open(inShare(file))
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", file, err)
	}

	return opened, nil
}

func (r *remote) Remove(_ context.Context, file string) error {
	if err := r.share.Remove(inShare(file)); err != nil {
		return fmt.Errorf("remove %s: %w", file, err)
	}

	return nil
}
