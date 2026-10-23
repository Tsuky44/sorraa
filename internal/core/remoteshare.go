package core

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
)

// RemoteShareProtocol is how a remote share is reached.
type RemoteShareProtocol string

// The protocols a remote share may speak.
const (
	RemoteShareSFTP RemoteShareProtocol = "sftp"
	RemoteShareFTP  RemoteShareProtocol = "ftp"
	// RemoteShareFTPS is FTP made secure by an explicit TLS upgrade.
	RemoteShareFTPS RemoteShareProtocol = "ftps"
	RemoteShareSMB  RemoteShareProtocol = "smb"
)

// DefaultPort returns the port a protocol is served on when none is
// stated.
func (p RemoteShareProtocol) DefaultPort() int {
	switch p {
	case RemoteShareSFTP:
		return 22
	case RemoteShareFTP, RemoteShareFTPS:
		return 21
	case RemoteShareSMB:
		return 445
	default:
		return 0
	}
}

// Valid tells a protocol sorraa can speak.
func (p RemoteShareProtocol) Valid() bool { return p.DefaultPort() != 0 }

// RemoteShare is a place on another machine a download is read from, and
// opened only when an import needs it (ADR 0019).
type RemoteShare struct {
	ID       int64
	Name     string
	Protocol RemoteShareProtocol
	Host     string
	// Port is the port the share is served on; never 0.
	Port     int
	Username string
	// Password is sealed once it leaves the application layer's open path,
	// and never reaches an API response.
	Password string
	// Share is the name of the share on the host: SMB only.
	Share string
	// HostKey is the fingerprint of the SSH host key seen on the first
	// connection (SFTP only); "" until then.
	HostKey string
}

// RemoteShareDraft is what an administrator states of a remote share.
type RemoteShareDraft struct {
	Name     string
	Protocol RemoteShareProtocol
	Host     string
	// Port 0 means the default port of the protocol.
	Port     int
	Username string
	Password string
	Share    string
}

// Limits on the text of a remote share.
const (
	maxRemoteShareName = 100
	maxRemoteShareText = 255
)

// NewRemoteShare validates a draft. It returns an error wrapping
// ErrInvalid.
func NewRemoteShare(draft RemoteShareDraft) (RemoteShare, error) {
	name := strings.TrimSpace(draft.Name)
	host := strings.TrimSpace(draft.Host)
	share := strings.Trim(strings.TrimSpace(draft.Share), `/\`)
	switch {
	case name == "" || len(name) > maxRemoteShareName:
		return RemoteShare{}, fmt.Errorf("%w: a remote share needs a name of up to %d characters", ErrInvalid, maxRemoteShareName)
	case !draft.Protocol.Valid():
		return RemoteShare{}, fmt.Errorf("%w: the protocol of a remote share is sftp, ftp, ftps or smb", ErrInvalid)
	case host == "" || len(host) > maxRemoteShareText || strings.ContainsAny(host, "/\\ @?#"):
		return RemoteShare{}, fmt.Errorf("%w: the host of a remote share is a name or an address, without a scheme or a path", ErrInvalid)
	case draft.Port < 0 || draft.Port > 65535:
		return RemoteShare{}, fmt.Errorf("%w: the port of a remote share is between 1 and 65535", ErrInvalid)
	case len(draft.Username) > maxRemoteShareText || len(draft.Password) > maxRemoteShareText || len(share) > maxRemoteShareText:
		return RemoteShare{}, fmt.Errorf("%w: the credentials and the share name of a remote share are at most %d characters", ErrInvalid, maxRemoteShareText)
	case draft.Protocol == RemoteShareSMB && share == "":
		return RemoteShare{}, fmt.Errorf("%w: an smb remote share needs the name of the share", ErrInvalid)
	}
	if draft.Protocol != RemoteShareSMB {
		share = ""
	}
	port := draft.Port
	if port == 0 {
		port = draft.Protocol.DefaultPort()
	}

	return RemoteShare{
		Name: name, Protocol: draft.Protocol, Host: host, Port: port,
		Username: strings.TrimSpace(draft.Username), Password: draft.Password, Share: share,
	}, nil
}

// RemoteEntry is a file found on a remote share.
type RemoteEntry struct {
	// Path is relative to the path that was listed, with slashes; the name
	// of the file when the path is that one file.
	Path string
	Size int64
}

// RemoteFS is an open connection to a remote share: what an import reads
// of it. Paths are absolute on the share, with slashes.
type RemoteFS interface {
	// List returns the file at path, or every file under the folder. An entry
	// whose Path is "" is the file at path itself. It
	// returns an error wrapping fs.ErrNotExist when nothing is there.
	List(ctx context.Context, path string) ([]RemoteEntry, error)
	// Open reads the file at path.
	Open(ctx context.Context, path string) (io.ReadCloser, error)
	// Remove deletes the file at path.
	Remove(ctx context.Context, path string) error
	// HostKey returns the fingerprint the host showed while connecting,
	// or "" for a protocol without one.
	HostKey() string
	Close() error
}

var (
	// ErrRemoteShareNotFound reports a remote share that does not exist.
	ErrRemoteShareNotFound = errors.New("remote share not found")
	// ErrRemoteShareExists reports a name another remote share has.
	ErrRemoteShareExists = errors.New("remote share name already used")
	// ErrRemoteShareInUse reports a remote share a path mapping still
	// points to.
	ErrRemoteShareInUse = errors.New("remote share is used by a path mapping")
	// ErrRemoteShareUnreachable reports a host that cannot be reached.
	ErrRemoteShareUnreachable = errors.New("remote share unreachable")
	// ErrRemoteShareUnauthorized reports credentials the host refuses.
	ErrRemoteShareUnauthorized = errors.New("remote share refused the credentials")
	// ErrRemoteShareHostKeyChanged reports an SSH host that shows another
	// key than the one pinned.
	ErrRemoteShareHostKeyChanged = errors.New("remote share host key changed")
	// ErrRemoteSharePasswordUnreadable reports a password that can no
	// longer be opened: the secret key changed, and it has to be entered
	// again.
	ErrRemoteSharePasswordUnreadable = errors.New("remote share password cannot be read: enter it again")
)

// RemoteShareFailure names why a connection to a remote share failed.
type RemoteShareFailure string

// The failures a connection test names.
const (
	RemoteShareFailureUnreachable        RemoteShareFailure = "unreachable"
	RemoteShareFailureUnauthorized       RemoteShareFailure = "unauthorized"
	RemoteShareFailureHostKeyChanged     RemoteShareFailure = "host_key_changed"
	RemoteShareFailurePasswordUnreadable RemoteShareFailure = "password_unreadable"
)

// RemoteShareFailureOf names the failure an error of a remote share
// stands for, or "" when the error is not one.
func RemoteShareFailureOf(err error) RemoteShareFailure {
	switch {
	case errors.Is(err, ErrRemoteShareUnauthorized):
		return RemoteShareFailureUnauthorized
	case errors.Is(err, ErrRemoteShareUnreachable):
		return RemoteShareFailureUnreachable
	case errors.Is(err, ErrRemoteShareHostKeyChanged):
		return RemoteShareFailureHostKeyChanged
	case errors.Is(err, ErrRemoteSharePasswordUnreadable):
		return RemoteShareFailurePasswordUnreadable
	default:
		return ""
	}
}

// OnShare returns the mapping with its local folder placed on a remote
// share. A folder of a share is a path with slashes that starts at the root
// of the share. It returns an error wrapping ErrInvalid.
func (m PathMapping) OnShare(shareID int64) (PathMapping, error) {
	if shareID <= 0 {
		return PathMapping{}, fmt.Errorf("%w: a remote share has an identifier of at least 1", ErrInvalid)
	}
	if !strings.HasPrefix(m.Local, "/") {
		return PathMapping{}, fmt.Errorf("%w: a folder on a remote share is a path starting with /, like /home/user/files", ErrInvalid)
	}
	m.RemoteShareID = shareID

	return m, nil
}
