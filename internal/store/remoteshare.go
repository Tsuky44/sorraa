package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/Tsuky44/sorraa/internal/core"
	"github.com/Tsuky44/sorraa/internal/store/sqlcgen"
)

// maxRemoteShares bounds the list of remote shares.
const maxRemoteShares = 100

// CreateRemoteShare stores a remote share. Its password is kept as given:
// the caller seals it (ADR 0014). It returns core.ErrRemoteShareExists for
// a name another share has.
func (s *Store) CreateRemoteShare(ctx context.Context, share core.RemoteShare) (core.RemoteShare, error) {
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		id, err := sqlcgen.New(tx).InsertRemoteShare(ctx, sqlcgen.InsertRemoteShareParams{
			Name: share.Name, Protocol: string(share.Protocol), Host: share.Host, Port: int64(share.Port),
			Username: share.Username, Password: share.Password, Share: share.Share, HostKey: share.HostKey,
		})
		if isUniqueViolation(err) {
			return core.ErrRemoteShareExists
		}
		if err != nil {
			return fmt.Errorf("insert remote share: %w", err)
		}
		share.ID = id

		return nil
	})
	if err != nil {
		return core.RemoteShare{}, err
	}

	return share, nil
}

// UpdateRemoteShare replaces the settings of a remote share.
func (s *Store) UpdateRemoteShare(ctx context.Context, share core.RemoteShare) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		changed, err := sqlcgen.New(tx).UpdateRemoteShare(ctx, sqlcgen.UpdateRemoteShareParams{
			Name: share.Name, Protocol: string(share.Protocol), Host: share.Host, Port: int64(share.Port),
			Username: share.Username, Password: share.Password, Share: share.Share, HostKey: share.HostKey,
			ID: share.ID,
		})
		if isUniqueViolation(err) {
			return core.ErrRemoteShareExists
		}
		if err != nil {
			return fmt.Errorf("update remote share %d: %w", share.ID, err)
		}
		if changed == 0 {
			return core.ErrRemoteShareNotFound
		}

		return nil
	})
}

// PinRemoteShareHostKey stores the host key fingerprint a share showed on
// its first connection.
func (s *Store) PinRemoteShareHostKey(ctx context.Context, id int64, hostKey string) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		changed, err := sqlcgen.New(tx).UpdateRemoteShareHostKey(ctx, sqlcgen.UpdateRemoteShareHostKeyParams{HostKey: hostKey, ID: id})
		if err != nil {
			return fmt.Errorf("pin host key of remote share %d: %w", id, err)
		}
		if changed == 0 {
			return core.ErrRemoteShareNotFound
		}

		return nil
	})
}

// RemoteShare returns one remote share, or core.ErrRemoteShareNotFound.
func (s *Store) RemoteShare(ctx context.Context, id int64) (core.RemoteShare, error) {
	row, err := s.reader().GetRemoteShare(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return core.RemoteShare{}, core.ErrRemoteShareNotFound
	}
	if err != nil {
		return core.RemoteShare{}, fmt.Errorf("select remote share %d: %w", id, err)
	}

	return toRemoteShare(row), nil
}

// RemoteShares returns the remote shares, by name.
func (s *Store) RemoteShares(ctx context.Context) ([]core.RemoteShare, error) {
	rows, err := s.reader().ListRemoteShares(ctx, maxRemoteShares)
	if err != nil {
		return nil, fmt.Errorf("select remote shares: %w", err)
	}

	shares := make([]core.RemoteShare, 0, len(rows))
	for _, row := range rows {
		shares = append(shares, toRemoteShare(row))
	}

	return shares, nil
}

// DeleteRemoteShare forgets a remote share. It returns
// core.ErrRemoteShareInUse while a path mapping points to it.
func (s *Store) DeleteRemoteShare(ctx context.Context, id int64) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		deleted, err := sqlcgen.New(tx).DeleteRemoteShare(ctx, id)
		if isForeignKeyViolation(err) {
			return core.ErrRemoteShareInUse
		}
		if err != nil {
			return fmt.Errorf("delete remote share %d: %w", id, err)
		}
		if deleted == 0 {
			return core.ErrRemoteShareNotFound
		}

		return nil
	})
}

func toRemoteShare(row sqlcgen.RemoteShare) core.RemoteShare {
	return core.RemoteShare{
		ID: row.ID, Name: row.Name, Protocol: core.RemoteShareProtocol(row.Protocol), Host: row.Host, Port: int(row.Port),
		Username: row.Username, Password: row.Password, Share: row.Share, HostKey: row.HostKey,
	}
}
