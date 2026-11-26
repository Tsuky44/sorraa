package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/Tsuky44/sorraa/internal/core"
	"github.com/Tsuky44/sorraa/internal/store/sqlcgen"
)

// maxNotifications bounds the list of notifications.
const maxNotifications = 100

// CreateNotification stores a notification whose cursor is the last event of
// the history: it is told what happens from now on (ADR 0043). Its secrets
// are kept as given: the caller seals them (ADR 0014).
func (s *Store) CreateNotification(ctx context.Context, notification core.Notification) (core.Notification, error) {
	settings, secrets, err := encodeNotificationFields(notification)
	if err != nil {
		return core.Notification{}, err
	}
	err = s.inTx(ctx, func(tx *sql.Tx) error {
		q := sqlcgen.New(tx)
		last, err := q.LastEventID(ctx)
		if err != nil {
			return fmt.Errorf("select the last event: %w", err)
		}
		id, err := q.InsertNotification(ctx, sqlcgen.InsertNotificationParams{
			Name:     notification.Name,
			Provider: string(notification.Provider),
			Settings: settings,
			Secrets:  secrets,
			Events:   joinEvents(notification.Events),
			Enabled:  boolToInt(notification.Enabled),
			Cursor:   last,
		})
		if isUniqueViolation(err) {
			return core.ErrNotificationExists
		}
		if err != nil {
			return fmt.Errorf("insert notification: %w", err)
		}
		notification.ID, notification.Cursor = id, last

		return nil
	})
	if err != nil {
		return core.Notification{}, err
	}

	return notification, nil
}

// UpdateNotification replaces the settings of a notification, leaving its
// cursor and its last error.
func (s *Store) UpdateNotification(ctx context.Context, notification core.Notification) error {
	settings, secrets, err := encodeNotificationFields(notification)
	if err != nil {
		return err
	}

	return s.inTx(ctx, func(tx *sql.Tx) error {
		changed, err := sqlcgen.New(tx).UpdateNotification(ctx, sqlcgen.UpdateNotificationParams{
			Name:     notification.Name,
			Provider: string(notification.Provider),
			Settings: settings,
			Secrets:  secrets,
			Events:   joinEvents(notification.Events),
			Enabled:  boolToInt(notification.Enabled),
			ID:       notification.ID,
		})
		if isUniqueViolation(err) {
			return core.ErrNotificationExists
		}
		if err != nil {
			return fmt.Errorf("update notification %d: %w", notification.ID, err)
		}
		if changed == 0 {
			return core.ErrNotificationNotFound
		}

		return nil
	})
}

// Notification returns one notification, or core.ErrNotificationNotFound.
func (s *Store) Notification(ctx context.Context, id int64) (core.Notification, error) {
	row, err := s.reader().GetNotification(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return core.Notification{}, core.ErrNotificationNotFound
	}
	if err != nil {
		return core.Notification{}, fmt.Errorf("select notification %d: %w", id, err)
	}

	return toNotification(row)
}

// Notifications returns the notifications by name.
func (s *Store) Notifications(ctx context.Context) ([]core.Notification, error) {
	rows, err := s.reader().ListNotifications(ctx, maxNotifications)
	if err != nil {
		return nil, fmt.Errorf("select notifications: %w", err)
	}

	notifications := make([]core.Notification, 0, len(rows))
	for _, row := range rows {
		notification, err := toNotification(row)
		if err != nil {
			return nil, err
		}
		notifications = append(notifications, notification)
	}

	return notifications, nil
}

// DeleteNotification forgets a notification.
func (s *Store) DeleteNotification(ctx context.Context, id int64) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		deleted, err := sqlcgen.New(tx).DeleteNotification(ctx, id)
		if err != nil {
			return fmt.Errorf("delete notification %d: %w", id, err)
		}
		if deleted == 0 {
			return core.ErrNotificationNotFound
		}

		return nil
	})
}

// AdvanceNotification moves the cursor of a notification and records why its
// last delivery failed, or clears it with an empty lastError. A notification
// that is gone is left alone.
func (s *Store) AdvanceNotification(ctx context.Context, id, cursor int64, lastError string) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		if _, err := sqlcgen.New(tx).AdvanceNotification(ctx, sqlcgen.AdvanceNotificationParams{Cursor: cursor, LastError: lastError, ID: id}); err != nil {
			return fmt.Errorf("advance notification %d: %w", id, err)
		}

		return nil
	})
}

func encodeNotificationFields(notification core.Notification) (settings, secrets string, err error) {
	encodedSettings, err := json.Marshal(nonNil(notification.Settings))
	if err != nil {
		return "", "", fmt.Errorf("encode the settings of notification %q: %w", notification.Name, err)
	}
	encodedSecrets, err := json.Marshal(nonNil(notification.Secrets))
	if err != nil {
		// The cause names no value: a map of strings always encodes.
		return "", "", fmt.Errorf("encode the secrets of notification %q", notification.Name)
	}

	return string(encodedSettings), string(encodedSecrets), nil
}

func nonNil(fields map[string]string) map[string]string {
	if fields == nil {
		return map[string]string{}
	}

	return fields
}

func toNotification(row sqlcgen.Notification) (core.Notification, error) {
	notification := core.Notification{
		ID:        row.ID,
		Name:      row.Name,
		Provider:  core.NotificationProvider(row.Provider),
		Enabled:   row.Enabled != 0,
		Cursor:    row.Cursor,
		LastError: row.LastError,
	}
	if err := json.Unmarshal([]byte(row.Settings), &notification.Settings); err != nil {
		return core.Notification{}, fmt.Errorf("read the settings of notification %d: %w", row.ID, err)
	}
	if err := json.Unmarshal([]byte(row.Secrets), &notification.Secrets); err != nil {
		// The cause may quote what it read: it is dropped.
		return core.Notification{}, fmt.Errorf("read the secrets of notification %d", row.ID)
	}
	if row.Events != "" {
		for _, kind := range strings.Split(row.Events, ",") {
			notification.Events = append(notification.Events, core.EventKind(kind))
		}
	}

	return notification, nil
}
