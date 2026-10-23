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

// maxAPIKeys bounds the list of API keys.
const maxAPIKeys = 100

// CreateAPIKey stores a key, given its hash. It returns core.ErrAPIKeyExists
// for a name another key has.
func (s *Store) CreateAPIKey(ctx context.Context, key core.APIKey, hash string) (core.APIKey, error) {
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		id, err := sqlcgen.New(tx).InsertAPIKey(ctx, sqlcgen.InsertAPIKeyParams{
			Name: key.Name, Prefix: key.Prefix, Hash: hash, CreatedAt: key.CreatedAt.Unix(),
		})
		if isUniqueViolation(err) {
			return core.ErrAPIKeyExists
		}
		if err != nil {
			return fmt.Errorf("insert API key: %w", err)
		}
		key.ID = id

		return nil
	})
	if err != nil {
		return core.APIKey{}, err
	}

	return key, nil
}

// APIKeys returns the keys by name.
func (s *Store) APIKeys(ctx context.Context) ([]core.APIKey, error) {
	rows, err := s.reader().ListAPIKeys(ctx, maxAPIKeys)
	if err != nil {
		return nil, fmt.Errorf("select API keys: %w", err)
	}

	keys := make([]core.APIKey, 0, len(rows))
	for _, row := range rows {
		keys = append(keys, toAPIKey(row.ID, row.Name, row.Prefix, row.CreatedAt, row.LastUsedAt))
	}

	return keys, nil
}

// APIKeyByHash returns the key whose hash is given, and whether there is one.
func (s *Store) APIKeyByHash(ctx context.Context, hash string) (core.APIKey, bool, error) {
	row, err := s.reader().GetAPIKeyByHash(ctx, hash)
	if errors.Is(err, sql.ErrNoRows) {
		return core.APIKey{}, false, nil
	}
	if err != nil {
		return core.APIKey{}, false, fmt.Errorf("select API key: %w", err)
	}

	return toAPIKey(row.ID, row.Name, row.Prefix, row.CreatedAt, row.LastUsedAt), true, nil
}

// TouchAPIKey records when a key was last used.
func (s *Store) TouchAPIKey(ctx context.Context, id int64, at time.Time) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		if err := sqlcgen.New(tx).TouchAPIKey(ctx, sqlcgen.TouchAPIKeyParams{LastUsedAt: at.Unix(), ID: id}); err != nil {
			return fmt.Errorf("touch API key %d: %w", id, err)
		}

		return nil
	})
}

// DeleteAPIKey forgets a key. It returns core.ErrAPIKeyNotFound for an
// unknown key.
func (s *Store) DeleteAPIKey(ctx context.Context, id int64) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		deleted, err := sqlcgen.New(tx).DeleteAPIKey(ctx, id)
		if err != nil {
			return fmt.Errorf("delete API key %d: %w", id, err)
		}
		if deleted == 0 {
			return core.ErrAPIKeyNotFound
		}

		return nil
	})
}

// CountAPIKeys returns how many keys there are.
func (s *Store) CountAPIKeys(ctx context.Context) (int, error) {
	count, err := s.reader().CountAPIKeys(ctx)
	if err != nil {
		return 0, fmt.Errorf("count API keys: %w", err)
	}

	return int(count), nil
}

func toAPIKey(id int64, name, prefix string, createdAt, lastUsedAt int64) core.APIKey {
	key := core.APIKey{ID: id, Name: name, Prefix: prefix, CreatedAt: time.Unix(createdAt, 0).UTC()}
	if lastUsedAt > 0 {
		key.LastUsedAt = time.Unix(lastUsedAt, 0).UTC()
	}

	return key
}
