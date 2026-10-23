package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
	"github.com/Tsuky44/sorraa/internal/store/sqlcgen"
)

// CountAccounts returns how many accounts there are.
func (s *Store) CountAccounts(ctx context.Context) (int, error) {
	count, err := s.reader().CountAccounts(ctx)
	if err != nil {
		return 0, fmt.Errorf("count accounts: %w", err)
	}

	return int(count), nil
}

// CreateFirstAccount stores the first account and, in the same transaction,
// sets the setting named by settingKey to settingValue. It returns
// core.ErrAccountExists when there is an account already.
func (s *Store) CreateFirstAccount(ctx context.Context, account core.Account, hash, settingKey, settingValue string) (core.Account, error) {
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		queries := sqlcgen.New(tx)
		count, err := queries.CountAccounts(ctx)
		if err != nil {
			return fmt.Errorf("count accounts: %w", err)
		}
		if count > 0 {
			return core.ErrAccountExists
		}
		id, err := queries.InsertAccount(ctx, sqlcgen.InsertAccountParams{
			Username: account.Username, PasswordHash: hash, CreatedAt: account.CreatedAt.Unix(),
		})
		if err != nil {
			return fmt.Errorf("insert account: %w", err)
		}
		account.ID = id
		if err := queries.UpsertSetting(ctx, sqlcgen.UpsertSettingParams{Key: settingKey, Value: settingValue}); err != nil {
			return fmt.Errorf("write setting %q: %w", settingKey, err)
		}

		return nil
	})
	if err != nil {
		return core.Account{}, err
	}

	return account, nil
}

// AccountByUsername returns an account with its password hash, and whether
// there is one of that name.
func (s *Store) AccountByUsername(ctx context.Context, username string) (core.Account, string, bool, error) {
	row, err := s.reader().GetAccountByUsername(ctx, username)
	if errors.Is(err, sql.ErrNoRows) {
		return core.Account{}, "", false, nil
	}
	if err != nil {
		return core.Account{}, "", false, fmt.Errorf("select account: %w", err)
	}

	return core.Account{ID: row.ID, Username: row.Username, CreatedAt: time.Unix(row.CreatedAt, 0).UTC()}, row.PasswordHash, true, nil
}

// CreateSession stores a session, given the hash of its token, and forgets
// the sessions that ran out.
func (s *Store) CreateSession(ctx context.Context, accountID int64, tokenHash string, createdAt, expiresAt time.Time) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		queries := sqlcgen.New(tx)
		if err := queries.DeleteExpiredSessions(ctx, createdAt.Unix()); err != nil {
			return fmt.Errorf("delete expired sessions: %w", err)
		}
		if err := queries.InsertSession(ctx, sqlcgen.InsertSessionParams{
			AccountID: accountID, TokenHash: tokenHash, CreatedAt: createdAt.Unix(), ExpiresAt: expiresAt.Unix(),
		}); err != nil {
			return fmt.Errorf("insert session: %w", err)
		}

		return nil
	})
}

// SessionLive reports whether a session of this token hash exists and has
// not run out at the given time.
func (s *Store) SessionLive(ctx context.Context, tokenHash string, at time.Time) (bool, error) {
	count, err := s.reader().CountLiveSessionsByHash(ctx, sqlcgen.CountLiveSessionsByHashParams{TokenHash: tokenHash, ExpiresAt: at.Unix()})
	if err != nil {
		return false, fmt.Errorf("select session: %w", err)
	}

	return count > 0, nil
}

// DeleteSession forgets a session; one that does not exist is no error.
func (s *Store) DeleteSession(ctx context.Context, tokenHash string) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		if err := sqlcgen.New(tx).DeleteSessionByHash(ctx, tokenHash); err != nil {
			return fmt.Errorf("delete session: %w", err)
		}

		return nil
	})
}
