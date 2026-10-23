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

// UnitSearches returns what is remembered of the searches made for the
// units of a media, by unit.
func (s *Store) UnitSearches(ctx context.Context, mediaID int64) (map[int64]core.UnitSearch, error) {
	rows, err := s.reader().ListUnitSearches(ctx, mediaID)
	if err != nil {
		return nil, fmt.Errorf("select searches of media %d: %w", mediaID, err)
	}

	searches := make(map[int64]core.UnitSearch, len(rows))
	for _, row := range rows {
		searches[row.UnitID] = core.UnitSearch{
			UnitID: row.UnitID, Attempts: int(row.Attempts), LastAt: time.Unix(row.LastAt, 0), NextAt: time.Unix(row.NextAt, 0),
		}
	}

	return searches, nil
}

// SaveUnitSearch remembers the search made for a unit.
func (s *Store) SaveUnitSearch(ctx context.Context, search core.UnitSearch) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		err := sqlcgen.New(tx).UpsertUnitSearch(ctx, sqlcgen.UpsertUnitSearchParams{
			UnitID: search.UnitID, Attempts: int64(search.Attempts), LastAt: search.LastAt.Unix(), NextAt: search.NextAt.Unix(),
		})
		if err != nil {
			return fmt.Errorf("upsert search of unit %d: %w", search.UnitID, err)
		}

		return nil
	})
}

// ForgetUnitSearch drops what is remembered of the searches for a unit: it
// is looked for from scratch if it is wanted again.
func (s *Store) ForgetUnitSearch(ctx context.Context, unitID int64) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		if err := sqlcgen.New(tx).DeleteUnitSearch(ctx, unitID); err != nil {
			return fmt.Errorf("delete search of unit %d: %w", unitID, err)
		}

		return nil
	})
}

// ResetUnitSearches makes every unit that waits for its next search wait no
// longer than until at.
func (s *Store) ResetUnitSearches(ctx context.Context, at time.Time) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		if err := sqlcgen.New(tx).ResetUnitSearches(ctx, sqlcgen.ResetUnitSearchesParams{NextAt: at.Unix(), NextAt_2: at.Unix()}); err != nil {
			return fmt.Errorf("reset unit searches: %w", err)
		}

		return nil
	})
}

// FeedCursor returns the publication date of the most recent release seen
// in the feed of an indexer; the zero time when none was.
func (s *Store) FeedCursor(ctx context.Context, indexerID int64) (time.Time, error) {
	newest, err := s.reader().GetFeedCursor(ctx, indexerID)
	if errors.Is(err, sql.ErrNoRows) {
		return time.Time{}, nil
	}
	if err != nil {
		return time.Time{}, fmt.Errorf("select feed cursor of indexer %d: %w", indexerID, err)
	}

	return time.Unix(newest, 0), nil
}

// SaveFeedCursor remembers how far the feed of an indexer was read.
func (s *Store) SaveFeedCursor(ctx context.Context, indexerID int64, newest time.Time) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		if err := sqlcgen.New(tx).UpsertFeedCursor(ctx, sqlcgen.UpsertFeedCursorParams{IndexerID: indexerID, NewestAt: newest.Unix()}); err != nil {
			return fmt.Errorf("upsert feed cursor of indexer %d: %w", indexerID, err)
		}

		return nil
	})
}
