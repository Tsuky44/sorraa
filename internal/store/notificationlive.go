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

// maxLiveMessages bounds the messages of a connection read at once: far
// more than the downloads under way at a time.
const maxLiveMessages = 500

// SaveLiveMessage writes a message that follows its download (ADR 0053),
// whole. A message of a connection that is gone is dropped.
func (s *Store) SaveLiveMessage(ctx context.Context, live core.LiveMessage) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		err := sqlcgen.New(tx).UpsertLiveMessage(ctx, sqlcgen.UpsertLiveMessageParams{
			NotificationID: live.NotificationID,
			GrabID:         live.GrabID,
			EventID:        live.EventID,
			Ref:            live.Ref,
			Stage:          string(live.Stage),
			Progress:       live.Progress,
			Files:          int64(live.Files),
			Upgraded:       boolToInt(live.Upgraded),
			File:           live.File,
			Reason:         live.Reason,
			Since:          live.Since.Unix(),
			UpdatedAt:      live.UpdatedAt.Unix(),
			Phase:          string(live.Phase),
			RequestEventID: live.RequestEventID,
		})
		if isForeignKeyViolation(err) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("save the message of grab %d for notification %d: %w", live.GrabID, live.NotificationID, err)
		}

		return nil
	})
}

// LiveMessage returns the message a connection follows a grab with, and
// whether there is one.
func (s *Store) LiveMessage(ctx context.Context, notificationID, grabID int64) (core.LiveMessage, bool, error) {
	row, err := s.reader().GetLiveMessage(ctx, sqlcgen.GetLiveMessageParams{NotificationID: notificationID, GrabID: grabID})
	if errors.Is(err, sql.ErrNoRows) {
		return core.LiveMessage{}, false, nil
	}
	if err != nil {
		return core.LiveMessage{}, false, fmt.Errorf("select the message of grab %d for notification %d: %w", grabID, notificationID, err)
	}

	return toLiveMessage(row), true, nil
}

// LiveMessages returns the messages a connection follows downloads with,
// the longest unchanged first.
func (s *Store) LiveMessages(ctx context.Context, notificationID int64) ([]core.LiveMessage, error) {
	rows, err := s.reader().ListLiveMessages(ctx, sqlcgen.ListLiveMessagesParams{NotificationID: notificationID, PageSize: maxLiveMessages})
	if err != nil {
		return nil, fmt.Errorf("list the messages of notification %d: %w", notificationID, err)
	}
	messages := make([]core.LiveMessage, 0, len(rows))
	for _, row := range rows {
		messages = append(messages, toLiveMessage(row))
	}

	return messages, nil
}

// DeleteLiveMessage stops following a grab for a connection.
func (s *Store) DeleteLiveMessage(ctx context.Context, notificationID, grabID int64) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		if err := sqlcgen.New(tx).DeleteLiveMessage(ctx, sqlcgen.DeleteLiveMessageParams{NotificationID: notificationID, GrabID: grabID}); err != nil {
			return fmt.Errorf("delete the message of grab %d for notification %d: %w", grabID, notificationID, err)
		}

		return nil
	})
}

func toLiveMessage(row sqlcgen.NotificationLive) core.LiveMessage {
	return core.LiveMessage{
		NotificationID: row.NotificationID,
		GrabID:         row.GrabID,
		EventID:        row.EventID,
		Ref:            row.Ref,
		Stage:          core.DownloadStage(row.Stage),
		Progress:       row.Progress,
		Files:          int(row.Files),
		Upgraded:       row.Upgraded != 0,
		File:           row.File,
		Reason:         row.Reason,
		Since:          time.Unix(row.Since, 0).UTC(),
		UpdatedAt:      time.Unix(row.UpdatedAt, 0).UTC(),
		Phase:          core.LivePhase(row.Phase),
		RequestEventID: row.RequestEventID,
	}
}
