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

// CreateRequest stores a request with its seasons and returns it with its
// identifier, and writes in the history that it was made (ADR 0053). It
// returns core.ErrMediaNotFound for a media that is not in the library.
func (s *Store) CreateRequest(ctx context.Context, request core.Request) (core.Request, error) {
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		q := sqlcgen.New(tx)
		id, err := q.InsertRequest(ctx, sqlcgen.InsertRequestParams{
			MediaID:       request.MediaID,
			RequesterName: request.RequesterName,
			RequesterRef:  request.RequesterRef,
			CreatedAt:     request.CreatedAt.Unix(),
		})
		if isForeignKeyViolation(err) {
			return core.ErrMediaNotFound
		}
		if err != nil {
			return fmt.Errorf("insert request: %w", err)
		}
		for _, season := range request.Seasons {
			if err := q.InsertRequestSeason(ctx, sqlcgen.InsertRequestSeasonParams{RequestID: id, SeasonNumber: int64(season)}); err != nil {
				return fmt.Errorf("insert season %d of request %d: %w", season, id, err)
			}
		}
		request.ID = id

		return insertEvent(ctx, q, core.Event{
			MediaID: request.MediaID, Kind: core.EventRequested, Message: core.RequestMadeMessage(id), At: request.CreatedAt, RequestID: id,
		})
	})
	if err != nil {
		return core.Request{}, err
	}

	return s.Request(ctx, request.ID)
}

// Request returns one request, or core.ErrRequestNotFound.
func (s *Store) Request(ctx context.Context, id int64) (core.Request, error) {
	q := s.reader()

	row, err := q.GetRequest(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return core.Request{}, core.ErrRequestNotFound
	}
	if err != nil {
		return core.Request{}, fmt.Errorf("select request %d: %w", id, err)
	}

	return requestOf(ctx, q, row.ID, row.MediaID, row.Kind, row.TmdbID, row.RequesterName, row.RequesterRef, row.CreatedAt, row.StateDigest)
}

// ListRequests returns up to limit requests whose id is above afterID, by
// id. A zero filter field keeps every request.
func (s *Store) ListRequests(ctx context.Context, filter core.RequestFilter, afterID int64, limit int) ([]core.Request, error) {
	q := s.reader()

	rows, err := q.ListRequests(ctx, sqlcgen.ListRequestsParams{
		AfterID:      afterID,
		Kind:         string(filter.Kind),
		TmdbID:       filter.TMDBID,
		RequesterRef: filter.RequesterRef,
		PageSize:     int64(limit),
	})
	if err != nil {
		return nil, fmt.Errorf("select requests after %d: %w", afterID, err)
	}

	requests := make([]core.Request, 0, len(rows))
	for _, row := range rows {
		request, err := requestOf(ctx, q, row.ID, row.MediaID, row.Kind, row.TmdbID, row.RequesterName, row.RequesterRef, row.CreatedAt, row.StateDigest)
		if err != nil {
			return nil, err
		}
		requests = append(requests, request)
	}

	return requests, nil
}

// DeleteRequest removes a request, leaving its media in the library. It
// returns core.ErrRequestNotFound for an unknown request.
func (s *Store) DeleteRequest(ctx context.Context, id int64) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		deleted, err := sqlcgen.New(tx).DeleteRequest(ctx, id)
		if err != nil {
			return fmt.Errorf("delete request %d: %w", id, err)
		}
		if deleted == 0 {
			return core.ErrRequestNotFound
		}

		return nil
	})
}

func requestOf(
	ctx context.Context, q *sqlcgen.Queries, id, mediaID int64, kind string, tmdbID int64, name, ref string, createdAt int64, digest string,
) (core.Request, error) {
	seasons, err := q.ListRequestSeasons(ctx, id)
	if err != nil {
		return core.Request{}, fmt.Errorf("select seasons of request %d: %w", id, err)
	}
	request := core.Request{
		ID:            id,
		MediaID:       mediaID,
		Kind:          core.MediaKind(kind),
		TMDBID:        tmdbID,
		RequesterName: name,
		RequesterRef:  ref,
		CreatedAt:     time.Unix(createdAt, 0).UTC(),
		StateDigest:   digest,
	}
	for _, season := range seasons {
		request.Seasons = append(request.Seasons, int(season))
	}

	return request, nil
}

// SetRequestDigest records the digest of the state a request was last told
// in. A request that is gone is left alone.
func (s *Store) SetRequestDigest(ctx context.Context, id int64, digest string) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		if err := sqlcgen.New(tx).SetRequestDigest(ctx, sqlcgen.SetRequestDigestParams{StateDigest: digest, ID: id}); err != nil {
			return fmt.Errorf("set digest of request %d: %w", id, err)
		}

		return nil
	})
}

// RecordRequestChange records, in one transaction, that a request changed
// state: the event for the history and the digest it is now known by.
func (s *Store) RecordRequestChange(ctx context.Context, id int64, digest string, event core.Event) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		q := sqlcgen.New(tx)
		if err := q.SetRequestDigest(ctx, sqlcgen.SetRequestDigestParams{StateDigest: digest, ID: id}); err != nil {
			return fmt.Errorf("set digest of request %d: %w", id, err)
		}

		return insertEvent(ctx, q, event)
	})
}

// RequestServedBefore reports whether an event of the history before another
// said that a request was served.
func (s *Store) RequestServedBefore(ctx context.Context, request core.Request, eventID int64) (bool, error) {
	count, err := s.reader().CountRequestEventsBefore(ctx, sqlcgen.CountRequestEventsBeforeParams{
		MediaID:   sql.NullInt64{Int64: request.MediaID, Valid: true},
		BeforeID:  eventID,
		RequestID: sql.NullInt64{Int64: request.ID, Valid: true},
		Kind:      string(core.EventRequestChanged),
		Message:   core.RequestChangeMessage(request.ID, core.RequestAvailable),
	})
	if err != nil {
		return false, fmt.Errorf("select when request %d was served: %w", request.ID, err)
	}

	return count > 0, nil
}
