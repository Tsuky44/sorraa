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

// maxWebhooks bounds the list of webhooks.
const maxWebhooks = 100

// CreateWebhook stores a webhook whose cursor is the last event of the
// history: a new webhook is told what happens from now on, not what
// happened. Its secret is kept as given: the caller seals it (ADR 0014).
func (s *Store) CreateWebhook(ctx context.Context, webhook core.Webhook) (core.Webhook, error) {
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		q := sqlcgen.New(tx)
		last, err := q.LastEventID(ctx)
		if err != nil {
			return fmt.Errorf("select the last event: %w", err)
		}
		id, err := q.InsertWebhook(ctx, sqlcgen.InsertWebhookParams{
			Name:    webhook.Name,
			Url:     webhook.URL,
			Secret:  webhook.Secret,
			Events:  joinEvents(webhook.Events),
			Enabled: boolToInt(webhook.Enabled),
			Cursor:  last,
		})
		if isUniqueViolation(err) {
			return core.ErrWebhookExists
		}
		if err != nil {
			return fmt.Errorf("insert webhook: %w", err)
		}
		webhook.ID, webhook.Cursor = id, last

		return nil
	})
	if err != nil {
		return core.Webhook{}, err
	}

	return webhook, nil
}

// UpdateWebhook replaces the settings of a webhook, leaving its cursor.
func (s *Store) UpdateWebhook(ctx context.Context, webhook core.Webhook) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		changed, err := sqlcgen.New(tx).UpdateWebhook(ctx, sqlcgen.UpdateWebhookParams{
			Name:    webhook.Name,
			Url:     webhook.URL,
			Secret:  webhook.Secret,
			Events:  joinEvents(webhook.Events),
			Enabled: boolToInt(webhook.Enabled),
			ID:      webhook.ID,
		})
		if isUniqueViolation(err) {
			return core.ErrWebhookExists
		}
		if err != nil {
			return fmt.Errorf("update webhook %d: %w", webhook.ID, err)
		}
		if changed == 0 {
			return core.ErrWebhookNotFound
		}

		return nil
	})
}

// Webhook returns one webhook, or core.ErrWebhookNotFound.
func (s *Store) Webhook(ctx context.Context, id int64) (core.Webhook, error) {
	row, err := s.reader().GetWebhook(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return core.Webhook{}, core.ErrWebhookNotFound
	}
	if err != nil {
		return core.Webhook{}, fmt.Errorf("select webhook %d: %w", id, err)
	}

	return toWebhook(row), nil
}

// Webhooks returns the webhooks by name.
func (s *Store) Webhooks(ctx context.Context) ([]core.Webhook, error) {
	rows, err := s.reader().ListWebhooks(ctx, maxWebhooks)
	if err != nil {
		return nil, fmt.Errorf("select webhooks: %w", err)
	}

	webhooks := make([]core.Webhook, 0, len(rows))
	for _, row := range rows {
		webhooks = append(webhooks, toWebhook(row))
	}

	return webhooks, nil
}

// DeleteWebhook forgets a webhook.
func (s *Store) DeleteWebhook(ctx context.Context, id int64) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		deleted, err := sqlcgen.New(tx).DeleteWebhook(ctx, id)
		if err != nil {
			return fmt.Errorf("delete webhook %d: %w", id, err)
		}
		if deleted == 0 {
			return core.ErrWebhookNotFound
		}

		return nil
	})
}

// AdvanceWebhook moves the cursor of a webhook to an event and records why
// its last delivery failed, or clears it with an empty lastError. A webhook
// that is gone is left alone.
func (s *Store) AdvanceWebhook(ctx context.Context, id, cursor int64, lastError string) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		if _, err := sqlcgen.New(tx).AdvanceWebhook(ctx, sqlcgen.AdvanceWebhookParams{Cursor: cursor, LastError: lastError, ID: id}); err != nil {
			return fmt.Errorf("advance webhook %d: %w", id, err)
		}

		return nil
	})
}

// EventsAfter returns at most limit events whose id is above afterID,
// oldest first, with what a receiver needs to know about each.
func (s *Store) EventsAfter(ctx context.Context, afterID int64, limit int) ([]core.DeliveredEvent, error) {
	rows, err := s.reader().ListEventsAfter(ctx, sqlcgen.ListEventsAfterParams{AfterID: afterID, PageSize: int64(limit)})
	if err != nil {
		return nil, fmt.Errorf("select events after %d: %w", afterID, err)
	}

	events := make([]core.DeliveredEvent, 0, len(rows))
	for _, row := range rows {
		event := core.DeliveredEvent{
			Event: core.Event{
				ID:             row.Event.ID,
				MediaID:        row.Event.MediaID.Int64,
				MediaTitle:     row.MediaTitle.String,
				UnitID:         row.Event.UnitID.Int64,
				Kind:           core.EventKind(row.Event.Kind),
				ReleaseName:    row.Event.ReleaseName,
				Quality:        core.Quality(row.Event.Quality),
				Indexer:        row.Event.IndexerName,
				DownloadClient: row.Event.DownloadClientName,
				Message:        row.Event.Message,
				At:             time.Unix(row.Event.At, 0).UTC(),
				RequestID:      row.Event.RequestID.Int64,
			},
			MediaKind:     core.MediaKind(row.MediaKind.String),
			TMDBID:        row.MediaTmdbID.Int64,
			TVDBID:        row.MediaTvdbID.Int64,
			IMDBID:        row.MediaImdbID.String,
			UnitTitle:     row.UnitTitle.String,
			UnitKind:      core.UnitKind(row.UnitKind.String),
			Season:        int(row.SeasonNumber.Int64),
			Episode:       int(row.EpisodeNumber.Int64),
			Year:          int(row.MediaYear.Int64),
			PosterPath:    row.MediaPosterPath.String,
			RequesterName: row.RequesterName.String,
		}
		decodeEventDetail(row.Event.Detail, &event.Event)
		if row.Event.RemovedMediaID != 0 && !row.Event.MediaID.Valid {
			// The media is gone: the event says what it was.
			event.Removed = &core.RemovedMedia{
				ID: row.Event.RemovedMediaID, Kind: core.MediaKind(row.Event.RemovedKind), Title: row.Event.RemovedTitle, Year: int(row.Event.RemovedYear),
				TMDBID: row.Event.RemovedTmdbID, TVDBID: row.Event.RemovedTvdbID, IMDBID: row.Event.RemovedImdbID,
			}
			event.MediaTitle, event.MediaKind, event.Year = row.Event.RemovedTitle, core.MediaKind(row.Event.RemovedKind), int(row.Event.RemovedYear)
			event.TMDBID, event.TVDBID, event.IMDBID = row.Event.RemovedTmdbID, row.Event.RemovedTvdbID, row.Event.RemovedImdbID
		}
		events = append(events, event)
	}

	return events, nil
}

func toWebhook(row sqlcgen.Webhook) core.Webhook {
	webhook := core.Webhook{
		ID:        row.ID,
		Name:      row.Name,
		URL:       row.Url,
		Secret:    row.Secret,
		Enabled:   row.Enabled != 0,
		Cursor:    row.Cursor,
		LastError: row.LastError,
	}
	if row.Events != "" {
		for _, kind := range strings.Split(row.Events, ",") {
			webhook.Events = append(webhook.Events, core.EventKind(kind))
		}
	}

	return webhook
}

func joinEvents(kinds []core.EventKind) string {
	names := make([]string, 0, len(kinds))
	for _, kind := range kinds {
		names = append(names, string(kind))
	}

	return strings.Join(names, ",")
}
