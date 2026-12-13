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

// SaveHealthMessage keeps a message that told a health problem (ADR 0071).
// A message of a connection that is gone is dropped.
func (s *Store) SaveHealthMessage(ctx context.Context, message core.HealthMessage) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		err := sqlcgen.New(tx).UpsertHealthMessage(ctx, sqlcgen.UpsertHealthMessageParams{
			NotificationID: message.NotificationID, EventID: message.EventID, Ref: message.Ref,
		})
		if isForeignKeyViolation(err) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("save the message of event %d for notification %d: %w", message.EventID, message.NotificationID, err)
		}

		return nil
	})
}

// HealthMessages returns the messages that told a connection its health
// problems, the oldest first.
func (s *Store) HealthMessages(ctx context.Context, notificationID int64) ([]core.HealthMessage, error) {
	rows, err := s.reader().ListHealthMessages(ctx, sqlcgen.ListHealthMessagesParams{NotificationID: notificationID, PageSize: maxLiveMessages})
	if err != nil {
		return nil, fmt.Errorf("list the health messages of notification %d: %w", notificationID, err)
	}
	messages := make([]core.HealthMessage, 0, len(rows))
	for _, row := range rows {
		messages = append(messages, core.HealthMessage{NotificationID: row.NotificationID, EventID: row.EventID, Ref: row.Ref})
	}

	return messages, nil
}

// DeleteHealthMessage forgets a message that told a health problem.
func (s *Store) DeleteHealthMessage(ctx context.Context, notificationID, eventID int64) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		if err := sqlcgen.New(tx).DeleteHealthMessage(ctx, sqlcgen.DeleteHealthMessageParams{NotificationID: notificationID, EventID: eventID}); err != nil {
			return fmt.Errorf("delete the message of event %d for notification %d: %w", eventID, notificationID, err)
		}

		return nil
	})
}

// HealthOutageBefore returns the outage a return to health ended: it began
// with the first problem since the return to health before that one.
func (s *Store) HealthOutageBefore(ctx context.Context, restoredID int64) (core.HealthOutage, error) {
	row, err := s.reader().GetOutageStart(ctx, restoredID)
	if errors.Is(err, sql.ErrNoRows) {
		return core.HealthOutage{}, nil
	}
	if err != nil {
		return core.HealthOutage{}, fmt.Errorf("select the outage before event %d: %w", restoredID, err)
	}

	return core.HealthOutage{EventID: row.ID, Began: time.Unix(row.At, 0).UTC()}, nil
}
