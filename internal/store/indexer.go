package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
	"github.com/Tsuky44/sorraa/internal/store/sqlcgen"
)

// maxIndexers bounds the list of indexers.
const maxIndexers = 200

// CreateIndexer stores an indexer. Its API key is kept as given: the caller
// seals it (ADR 0014).
func (s *Store) CreateIndexer(ctx context.Context, indexer core.Indexer) (core.Indexer, error) {
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		id, err := sqlcgen.New(tx).InsertIndexer(ctx, sqlcgen.InsertIndexerParams{
			Name:               indexer.Name,
			Protocol:           string(indexer.Protocol),
			Url:                indexer.URL,
			ApiKey:             indexer.APIKey,
			Enabled:            boolToInt(indexer.Enabled),
			Priority:           int64(indexer.Priority),
			DailyLimit:         int64(indexer.DailyLimit),
			MinIntervalSeconds: int64(indexer.MinInterval / time.Second),
			MultiLanguages:     strings.Join(indexer.MultiLanguages, ","),
		})
		if isUniqueViolation(err) {
			return core.ErrIndexerExists
		}
		if err != nil {
			return fmt.Errorf("insert indexer: %w", err)
		}
		indexer.ID = id

		return nil
	})
	if err != nil {
		return core.Indexer{}, err
	}
	indexer.Usage = core.IndexerUsage{}

	return indexer, nil
}

// UpdateIndexer replaces the settings of an indexer; what its call limits
// are checked against stays.
func (s *Store) UpdateIndexer(ctx context.Context, indexer core.Indexer) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		changed, err := sqlcgen.New(tx).UpdateIndexer(ctx, sqlcgen.UpdateIndexerParams{
			Name:               indexer.Name,
			Protocol:           string(indexer.Protocol),
			Url:                indexer.URL,
			ApiKey:             indexer.APIKey,
			Enabled:            boolToInt(indexer.Enabled),
			Priority:           int64(indexer.Priority),
			DailyLimit:         int64(indexer.DailyLimit),
			MinIntervalSeconds: int64(indexer.MinInterval / time.Second),
			MultiLanguages:     strings.Join(indexer.MultiLanguages, ","),
			ID:                 indexer.ID,
		})
		if isUniqueViolation(err) {
			return core.ErrIndexerExists
		}
		if err != nil {
			return fmt.Errorf("update indexer %d: %w", indexer.ID, err)
		}
		if changed == 0 {
			return core.ErrIndexerNotFound
		}

		return nil
	})
}

// SetIndexerUsage records what the call limits of an indexer are checked
// against.
func (s *Store) SetIndexerUsage(ctx context.Context, id int64, usage core.IndexerUsage) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		changed, err := sqlcgen.New(tx).SetIndexerUsage(ctx, sqlcgen.SetIndexerUsageParams{
			WindowStartedAt: unixOrZero(usage.WindowStart),
			WindowCalls:     int64(usage.Calls),
			LastCallAt:      unixOrZero(usage.LastCall),
			BlockedUntil:    unixOrZero(usage.BlockedUntil),
			ID:              id,
		})
		if err != nil {
			return fmt.Errorf("update usage of indexer %d: %w", id, err)
		}
		if changed == 0 {
			return core.ErrIndexerNotFound
		}

		return nil
	})
}

// Indexer returns one indexer, or core.ErrIndexerNotFound.
func (s *Store) Indexer(ctx context.Context, id int64) (core.Indexer, error) {
	row, err := s.reader().GetIndexer(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return core.Indexer{}, core.ErrIndexerNotFound
	}
	if err != nil {
		return core.Indexer{}, fmt.Errorf("select indexer %d: %w", id, err)
	}

	return toIndexer(row), nil
}

// Indexers returns the indexers, the one to ask first first.
func (s *Store) Indexers(ctx context.Context) ([]core.Indexer, error) {
	rows, err := s.reader().ListIndexers(ctx, maxIndexers)
	if err != nil {
		return nil, fmt.Errorf("select indexers: %w", err)
	}

	indexers := make([]core.Indexer, 0, len(rows))
	for _, row := range rows {
		indexers = append(indexers, toIndexer(row))
	}

	return indexers, nil
}

// DeleteIndexer forgets an indexer.
func (s *Store) DeleteIndexer(ctx context.Context, id int64) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		deleted, err := sqlcgen.New(tx).DeleteIndexer(ctx, id)
		if err != nil {
			return fmt.Errorf("delete indexer %d: %w", id, err)
		}
		if deleted == 0 {
			return core.ErrIndexerNotFound
		}

		return nil
	})
}

func toIndexer(row sqlcgen.Indexer) core.Indexer {
	return core.Indexer{
		ID:          row.ID,
		Name:        row.Name,
		Protocol:    core.IndexerProtocol(row.Protocol),
		URL:         row.Url,
		APIKey:      row.ApiKey,
		Enabled:     row.Enabled != 0,
		Priority:    int(row.Priority),
		DailyLimit:  int(row.DailyLimit),
		MinInterval: time.Duration(row.MinIntervalSeconds) * time.Second,
		// Never nil, as core.NewIndexer makes it.
		MultiLanguages: append([]string{}, splitList(row.MultiLanguages)...),
		Usage: core.IndexerUsage{
			WindowStart:  timeOrZero(row.WindowStartedAt),
			Calls:        int(row.WindowCalls),
			LastCall:     timeOrZero(row.LastCallAt),
			BlockedUntil: timeOrZero(row.BlockedUntil),
		},
	}
}

// unixOrZero stores "never" as 0.
func unixOrZero(at time.Time) int64 {
	if at.IsZero() {
		return 0
	}

	return at.Unix()
}

// timeOrZero reads 0 as "never".
func timeOrZero(unix int64) time.Time {
	if unix == 0 {
		return time.Time{}
	}

	return time.Unix(unix, 0).UTC()
}
