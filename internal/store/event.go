package store

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
	"github.com/Tsuky44/sorraa/internal/store/sqlcgen"
)

// RecordEvent adds an event to the history of its media, or to the general
// history for MediaID 0 (health changes, the removal of a media). An event about a media that is
// gone is dropped: it has no history any more.
func (s *Store) RecordEvent(ctx context.Context, event core.Event) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		return insertEvent(ctx, sqlcgen.New(tx), event)
	})
}

// insertEvent writes an event; one about a media that is gone is dropped.
func insertEvent(ctx context.Context, q *sqlcgen.Queries, event core.Event) error {
	var removed core.RemovedMedia
	if event.Removed != nil {
		removed = *event.Removed
	}
	err := q.InsertEvent(ctx, sqlcgen.InsertEventParams{
		MediaID:            sql.NullInt64{Int64: event.MediaID, Valid: event.MediaID != 0},
		UnitID:             sql.NullInt64{Int64: event.UnitID, Valid: event.UnitID != 0},
		Kind:               string(event.Kind),
		ReleaseName:        event.ReleaseName,
		Quality:            string(event.Quality),
		IndexerName:        event.Indexer,
		DownloadClientName: event.DownloadClient,
		Message:            event.Message,
		At:                 event.At.Unix(),
		RequestID:          sql.NullInt64{Int64: event.RequestID, Valid: event.RequestID != 0},
		RemovedMediaID:     removed.ID,
		RemovedKind:        string(removed.Kind),
		RemovedTitle:       removed.Title,
		RemovedYear:        int64(removed.Year),
		RemovedTmdbID:      removed.TMDBID,
		RemovedTvdbID:      removed.TVDBID,
		RemovedImdbID:      removed.IMDBID,
	})
	if isForeignKeyViolation(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("insert event: %w", err)
	}

	return nil
}

// Events returns at most limit events, the latest first, older than
// beforeID (0: from the latest); mediaID 0 means of every media.
func (s *Store) Events(ctx context.Context, mediaID, beforeID int64, limit int) ([]core.Event, error) {
	if beforeID <= 0 {
		beforeID = math.MaxInt64
	}
	rows, err := s.reader().ListEvents(ctx, sqlcgen.ListEventsParams{BeforeID: beforeID, MediaID: mediaID, PageSize: int64(limit)})
	if err != nil {
		return nil, fmt.Errorf("select events: %w", err)
	}

	events := make([]core.Event, 0, len(rows))
	for _, row := range rows {
		events = append(events, core.Event{
			ID:             row.Event.ID,
			MediaID:        row.Event.MediaID.Int64,
			MediaTitle:     row.MediaTitle,
			UnitID:         row.Event.UnitID.Int64,
			Kind:           core.EventKind(row.Event.Kind),
			ReleaseName:    row.Event.ReleaseName,
			Quality:        core.Quality(row.Event.Quality),
			Indexer:        row.Event.IndexerName,
			DownloadClient: row.Event.DownloadClientName,
			Message:        row.Event.Message,
			At:             time.Unix(row.Event.At, 0).UTC(),
		})
	}

	return events, nil
}
