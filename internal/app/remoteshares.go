package app

import (
	"context"
	"fmt"

	"github.com/Tsuky44/sorraa/internal/core"
)

// RemoteShareStore is the port to the persisted remote shares.
type RemoteShareStore interface {
	// CreateRemoteShare returns core.ErrRemoteShareExists for a name
	// another share has.
	CreateRemoteShare(ctx context.Context, share core.RemoteShare) (core.RemoteShare, error)
	RemoteShare(ctx context.Context, id int64) (core.RemoteShare, error)
	RemoteShares(ctx context.Context) ([]core.RemoteShare, error)
	UpdateRemoteShare(ctx context.Context, share core.RemoteShare) error
	PinRemoteShareHostKey(ctx context.Context, id int64, hostKey string) error
	// DeleteRemoteShare returns core.ErrRemoteShareInUse while a path
	// mapping points to the share.
	DeleteRemoteShare(ctx context.Context, id int64) error
}

// RemoteConnector is the port to one protocol of remote share. The share it
// is given carries its password in clear.
type RemoteConnector interface {
	// Dial connects and logs in. It checks the host key against
	// share.HostKey when that is not empty, and returns
	// core.ErrRemoteShareHostKeyChanged on a mismatch.
	Dial(ctx context.Context, share core.RemoteShare) (core.RemoteFS, error)
}

// RemoteShareSettings is what an administrator states of a remote share.
type RemoteShareSettings struct {
	Name     string
	Protocol core.RemoteShareProtocol
	Host     string
	Port     int
	Username string
	// Password is the password in clear; nil keeps the one the share has.
	Password *string
	Share    string
}

// RemoteShareTest is the outcome of connecting to a remote share.
type RemoteShareTest struct {
	// Failure is empty when the share let sorraa in.
	Failure core.RemoteShareFailure
	// Detail explains a failure.
	Detail string
	// HostKey is the fingerprint the host showed, when the protocol has
	// one.
	HostKey string
}

// RemoteShares is the use cases around remote shares (ADR 0019): places on
// another machine a download is read from, connected to only while an
// import needs them. The password a share carries out of here is sealed.
type RemoteShares struct {
	store      RemoteShareStore
	connectors map[core.RemoteShareProtocol]RemoteConnector
	secrets    SecretBox
}

// NewRemoteShares wires the remote share use cases to their ports; there is
// one connector per protocol.
func NewRemoteShares(store RemoteShareStore, connectors map[core.RemoteShareProtocol]RemoteConnector, secrets SecretBox) *RemoteShares {
	return &RemoteShares{store: store, connectors: connectors, secrets: secrets}
}

// List returns the remote shares, by name.
func (r *RemoteShares) List(ctx context.Context) ([]core.RemoteShare, error) {
	shares, err := r.store.RemoteShares(ctx)
	if err != nil {
		return nil, fmt.Errorf("list remote shares: %w", err)
	}

	return shares, nil
}

// Add declares a remote share.
func (r *RemoteShares) Add(ctx context.Context, settings RemoteShareSettings) (core.RemoteShare, error) {
	share, err := r.build(settings, "")
	if err != nil {
		return core.RemoteShare{}, fmt.Errorf("add remote share: %w", err)
	}
	created, err := r.store.CreateRemoteShare(ctx, share)
	if err != nil {
		return core.RemoteShare{}, fmt.Errorf("add remote share %q: %w", share.Name, err)
	}

	return created, nil
}

// Replace changes the settings of a remote share. Its password stays
// unless another one is stated, and its pinned host key unless the share
// now points to another host.
func (r *RemoteShares) Replace(ctx context.Context, id int64, settings RemoteShareSettings) (core.RemoteShare, error) {
	current, err := r.store.RemoteShare(ctx, id)
	if err != nil {
		return core.RemoteShare{}, fmt.Errorf("replace remote share %d: %w", id, err)
	}
	share, err := r.build(settings, current.Password)
	if err != nil {
		return core.RemoteShare{}, fmt.Errorf("replace remote share %d: %w", id, err)
	}
	share.ID = id
	if share.Protocol == current.Protocol && share.Host == current.Host && share.Port == current.Port {
		share.HostKey = current.HostKey
	}
	if err := r.store.UpdateRemoteShare(ctx, share); err != nil {
		return core.RemoteShare{}, fmt.Errorf("replace remote share %d: %w", id, err)
	}

	return share, nil
}

// Remove forgets a remote share no path mapping points to.
func (r *RemoteShares) Remove(ctx context.Context, id int64) error {
	if err := r.store.DeleteRemoteShare(ctx, id); err != nil {
		return fmt.Errorf("remove remote share %d: %w", id, err)
	}

	return nil
}

// Test connects to a remote share and logs in, which proves its address
// and its credentials. A share that fails the test is an outcome, not an
// error.
func (r *RemoteShares) Test(ctx context.Context, id int64) (RemoteShareTest, error) {
	remote, err := r.Open(ctx, id)
	if err != nil {
		failure := core.RemoteShareFailureOf(err)
		if failure == "" {
			return RemoteShareTest{}, fmt.Errorf("test remote share %d: %w", id, err)
		}

		return RemoteShareTest{Failure: failure, Detail: err.Error()}, nil
	}
	defer func() { _ = remote.Close() }()

	return RemoteShareTest{HostKey: remote.HostKey()}, nil
}

// TestSettings connects to a remote share with settings not saved yet:
// those of the share id, or of one to declare when id is 0. Settings that
// state no password are tried with the stored one, and checked against the
// host key pinned for the same host. Nothing is saved, no host key pinned.
func (r *RemoteShares) TestSettings(ctx context.Context, id int64, settings RemoteShareSettings) (RemoteShareTest, error) {
	var stored core.RemoteShare
	if id != 0 {
		var err error
		if stored, err = r.store.RemoteShare(ctx, id); err != nil {
			return RemoteShareTest{}, fmt.Errorf("test settings of remote share %d: %w", id, err)
		}
	}
	share, err := r.build(settings, stored.Password)
	if err != nil {
		return RemoteShareTest{}, fmt.Errorf("test remote share settings: %w", err)
	}
	share.ID = id
	if id != 0 && share.Protocol == stored.Protocol && share.Host == stored.Host && share.Port == stored.Port {
		share.HostKey = stored.HostKey
	}

	remote, err := r.dial(ctx, share)
	if err != nil {
		failure := core.RemoteShareFailureOf(err)
		if failure == "" {
			return RemoteShareTest{}, fmt.Errorf("test remote share settings: %w", err)
		}

		return RemoteShareTest{Failure: failure, Detail: err.Error()}, nil
	}
	defer func() { _ = remote.Close() }()

	return RemoteShareTest{HostKey: remote.HostKey()}, nil
}

// Open connects to a remote share. The caller closes the connection as
// soon as it is done: nothing stays connected between two imports. The
// first connection of a share that has a host key pins it (ADR 0019).
func (r *RemoteShares) Open(ctx context.Context, id int64) (core.RemoteFS, error) {
	share, err := r.store.RemoteShare(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("open remote share %d: %w", id, err)
	}

	remote, err := r.dial(ctx, share)
	if err != nil {
		return nil, err
	}
	if key := remote.HostKey(); share.HostKey == "" && key != "" {
		if err := r.store.PinRemoteShareHostKey(ctx, id, key); err != nil {
			_ = remote.Close()

			return nil, fmt.Errorf("open remote share %q: %w", share.Name, err)
		}
	}

	return remote, nil
}

// dial connects to a share and logs in with its password opened.
func (r *RemoteShares) dial(ctx context.Context, share core.RemoteShare) (core.RemoteFS, error) {
	connector, found := r.connectors[share.Protocol]
	if !found {
		return nil, fmt.Errorf("open remote share %q: %w: no connector for %s", share.Name, core.ErrInvalid, share.Protocol)
	}
	if share.Password != "" {
		plain, err := r.secrets.Open(share.Password)
		if err != nil {
			// The cause is dropped: it must never quote what it failed to open.
			return nil, core.ErrRemoteSharePasswordUnreadable
		}
		share.Password = plain
	}

	remote, err := connector.Dial(ctx, share)
	if err != nil {
		return nil, fmt.Errorf("open remote share %q: %w", share.Name, err)
	}

	return remote, nil
}

// build validates settings and seals the password they state; without one
// the share keeps sealedPassword.
func (r *RemoteShares) build(settings RemoteShareSettings, sealedPassword string) (core.RemoteShare, error) {
	draft := core.RemoteShareDraft{
		Name: settings.Name, Protocol: settings.Protocol, Host: settings.Host, Port: settings.Port,
		Username: settings.Username, Share: settings.Share,
	}
	if settings.Password != nil {
		draft.Password = *settings.Password
	}
	share, err := core.NewRemoteShare(draft)
	if err != nil {
		return core.RemoteShare{}, err
	}

	switch {
	case settings.Password == nil:
		share.Password = sealedPassword
	case share.Password != "":
		sealed, err := r.secrets.Seal(share.Password)
		if err != nil {
			return core.RemoteShare{}, fmt.Errorf("seal the password: %w", err)
		}
		share.Password = sealed
	}

	return share, nil
}
