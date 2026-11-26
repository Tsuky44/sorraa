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
	detail, err := encodeEventDetail(event)
	if err != nil {
		return err
	}
	var removed core.RemovedMedia
	if event.Removed != nil {
		removed = *event.Removed
	}
	err = q.InsertEvent(ctx, sqlcgen.InsertEventParams{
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
		Detail:             detail,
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
	return s.FindEvents(ctx, core.ActivitySelection{MediaID: mediaID}, beforeID, limit)
}

// UnitEvents returns at most limit events of one film, season or episode
// of a media: for an episode, with the events of its season (ADR 0046).
// unitID 0 means of every unit.
func (s *Store) UnitEvents(ctx context.Context, mediaID, unitID, beforeID int64, limit int) ([]core.Event, error) {
	return s.FindEvents(ctx, core.ActivitySelection{MediaID: mediaID, UnitID: unitID}, beforeID, limit)
}

// FindEvents returns at most limit events the selection keeps, the latest
// first, older than beforeID (0: from the latest). Its criteria are read
// as they are: WithinDays is for core.ActivityCriteria.At to turn into a
// time.
func (s *Store) FindEvents(ctx context.Context, selection core.ActivitySelection, beforeID int64, limit int) ([]core.Event, error) {
	if beforeID <= 0 {
		beforeID = math.MaxInt64
	}
	c := selection.Criteria
	rows, err := s.reader().ListEvents(ctx, sqlcgen.ListEventsParams{
		BeforeID:  beforeID,
		MediaID:   selection.MediaID,
		UnitID:    selection.UnitID,
		Kinds:     joinValues(c.EventKinds),
		MediaKind: string(c.MediaKind),
		Indexers:  joinValues(c.Indexers),
		Clients:   joinValues(c.DownloadClients),
		Since:     unixOrZero(c.Since),
		Until:     unixOrZero(c.Until),
		Search:    searchText(c.Search),
		PageSize:  int64(limit),
	})
	if err != nil {
		return nil, fmt.Errorf("select events: %w", err)
	}

	events := make([]core.Event, 0, len(rows))
	for _, row := range rows {
		event := core.Event{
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
		}
		decodeEventDetail(row.Event.Detail, &event)
		events = append(events, event)
	}

	return events, nil
}

// CountEventKinds returns how many events each kind holds under the
// selection, whatever kinds its criteria ask for; a kind with none is left
// out.
func (s *Store) CountEventKinds(ctx context.Context, selection core.ActivitySelection) (map[core.EventKind]int, error) {
	c := selection.Criteria
	rows, err := s.reader().CountEventKinds(ctx, sqlcgen.CountEventKindsParams{
		MediaID:   selection.MediaID,
		UnitID:    selection.UnitID,
		MediaKind: string(c.MediaKind),
		Indexers:  joinValues(c.Indexers),
		Clients:   joinValues(c.DownloadClients),
		Since:     unixOrZero(c.Since),
		Until:     unixOrZero(c.Until),
		Search:    searchText(c.Search),
	})
	if err != nil {
		return nil, fmt.Errorf("count events: %w", err)
	}
	counts := make(map[core.EventKind]int, len(rows))
	for _, row := range rows {
		counts[core.EventKind(row.Kind)] = int(row.Events)
	}

	return counts, nil
}

// DeleteEvents removes events from the history for good and returns how
// many there were; an unknown one is passed over (ADR 0039).
func (s *Store) DeleteEvents(ctx context.Context, ids []int64) (int, error) {
	deleted := 0
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		deleted = 0
		q := sqlcgen.New(tx)
		for _, id := range ids {
			rows, err := q.DeleteEvent(ctx, id)
			if err != nil {
				return fmt.Errorf("delete event %d: %w", id, err)
			}
			deleted += int(rows)
		}

		return nil
	})

	return deleted, err
}

// maxArrivals bounds the imports read to tell how the files of a media
// came: far more than the units of the largest series.
const maxArrivals = 5000

// UnitArrivals tells, for each unit of a media that was imported, whether
// its latest import replaced a file (core.EventUpgraded) or filled an
// empty place (core.EventImported).
func (s *Store) UnitArrivals(ctx context.Context, mediaID int64) (map[int64]core.EventKind, error) {
	rows, err := s.reader().ListArrivalEvents(ctx, sqlcgen.ListArrivalEventsParams{
		MediaID: sql.NullInt64{Int64: mediaID, Valid: true}, PageSize: maxArrivals,
	})
	if err != nil {
		return nil, fmt.Errorf("select arrivals of media %d: %w", mediaID, err)
	}

	arrivals := map[int64]core.EventKind{}
	for _, row := range rows {
		if _, seen := arrivals[row.UnitID]; !seen {
			arrivals[row.UnitID] = core.EventKind(row.Kind)
		}
	}

	return arrivals, nil
}
