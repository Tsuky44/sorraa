package store

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
	"github.com/Tsuky44/sorraa/internal/store/sqlcgen"
)

// The settings the link to OnyxHub is kept in. An empty address is no link.
const (
	hubURLKey    = "hub.url"
	hubKeyKey    = "hub.key"
	hubCursorKey = "hub.cursor"
	hubErrorKey  = "hub.error"
)

// maxHubDownloads bounds the downloads one push reports.
const maxHubDownloads = 500

// HubLink returns the link to OnyxHub, and whether there is one.
func (s *Store) HubLink(ctx context.Context) (core.HubLink, bool, error) {
	address, ok, err := s.Setting(ctx, hubURLKey)
	if err != nil || !ok || address == "" {
		return core.HubLink{}, false, err
	}
	link := core.HubLink{URL: address}
	if link.Key, _, err = s.Setting(ctx, hubKeyKey); err != nil {
		return core.HubLink{}, false, err
	}
	cursor, _, err := s.Setting(ctx, hubCursorKey)
	if err != nil {
		return core.HubLink{}, false, err
	}
	link.Cursor, _ = strconv.ParseInt(cursor, 10, 64)
	if link.LastError, _, err = s.Setting(ctx, hubErrorKey); err != nil {
		return core.HubLink{}, false, err
	}

	return link, true, nil
}

// SaveHubLink keeps the link. A link that starts, or that changes address,
// is told what happens from now on: its cursor is the last event of the
// history. The key is kept as given: the caller seals it (ADR 0014).
func (s *Store) SaveHubLink(ctx context.Context, link core.HubLink) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		q := sqlcgen.New(tx)
		last, err := q.LastEventID(ctx)
		if err != nil {
			return fmt.Errorf("select the last event: %w", err)
		}
		for key, value := range map[string]string{
			hubURLKey:    link.URL,
			hubKeyKey:    link.Key,
			hubCursorKey: strconv.FormatInt(last, 10),
			hubErrorKey:  "",
		} {
			if err := q.UpsertSetting(ctx, sqlcgen.UpsertSettingParams{Key: key, Value: value}); err != nil {
				return fmt.Errorf("upsert setting %s: %w", key, err)
			}
		}

		return nil
	})
}

// ClearHubLink forgets the link to OnyxHub.
func (s *Store) ClearHubLink(ctx context.Context) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		q := sqlcgen.New(tx)
		for _, key := range []string{hubURLKey, hubKeyKey, hubCursorKey, hubErrorKey} {
			if err := q.UpsertSetting(ctx, sqlcgen.UpsertSettingParams{Key: key, Value: ""}); err != nil {
				return fmt.Errorf("clear setting %s: %w", key, err)
			}
		}

		return nil
	})
}

// AdvanceHubLink moves the cursor of the link and records why the last push
// failed, or clears it with an empty lastError.
func (s *Store) AdvanceHubLink(ctx context.Context, cursor int64, lastError string) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		q := sqlcgen.New(tx)
		if err := q.UpsertSetting(ctx, sqlcgen.UpsertSettingParams{Key: hubCursorKey, Value: strconv.FormatInt(cursor, 10)}); err != nil {
			return fmt.Errorf("upsert setting %s: %w", hubCursorKey, err)
		}
		if err := q.UpsertSetting(ctx, sqlcgen.UpsertSettingParams{Key: hubErrorKey, Value: lastError}); err != nil {
			return fmt.Errorf("upsert setting %s: %w", hubErrorKey, err)
		}

		return nil
	})
}

// ActiveDownloads returns the downloads still followed in their download
// client, oldest first.
func (s *Store) ActiveDownloads(ctx context.Context) ([]core.HubDownload, error) {
	rows, err := s.reader().ListActiveDownloads(ctx, maxHubDownloads)
	if err != nil {
		return nil, fmt.Errorf("select active downloads: %w", err)
	}

	downloads := make([]core.HubDownload, 0, len(rows))
	for _, row := range rows {
		downloads = append(downloads, core.HubDownload{
			GrabID:    row.Grab.ID,
			MediaID:   row.Grab.MediaID,
			MediaKind: core.MediaKind(row.MediaKind),
			TMDBID:    row.MediaTmdbID,
			Title:     row.MediaTitle,
			Season:    int(row.SeasonNumber),
			Release:   row.Grab.ReleaseName,
			Status:    core.GrabStatus(row.Grab.Status),
			Progress:  row.Grab.Progress,
			Size:      row.Grab.Size,
			Left:      row.Grab.LeftBytes,
			Speed:     row.Grab.Speed,
			ETA:       time.Duration(row.Grab.EtaSeconds) * time.Second,
			Message:   row.Grab.Message,
		})
	}

	return downloads, nil
}
