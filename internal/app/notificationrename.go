package app

import (
	"context"
	"errors"

	"github.com/Tsuky44/sorraa/internal/core"
)

// RenameWatch says how far the rename of the library under way has come,
// for the message that follows it (ADR 0075).
type RenameWatch interface {
	// LiveRename returns false when no rename of the library renames files.
	LiveRename() (core.LibraryRenameSummary, bool)
}

// renameMessage is the message a connection was sent for a rename of the
// library: which rename, what the service knows it by, how far it said the
// rename was, and whether it told its end already.
type renameMessage struct {
	key   string
	ref   string
	done  int
	ended bool
}

// WithRenames has a rename of the library told, on the services that can
// change a message, by one message that follows it to its end (ADR 0075).
func (n *Notifications) WithRenames(renames RenameWatch) *Notifications {
	n.renames = renames

	return n
}

// renameMessageOf returns the message a connection was sent for a rename,
// and false when there is none.
func (n *Notifications) renameMessageOf(notificationID int64, key string) (renameMessage, bool) {
	n.renameMu.Lock()
	defer n.renameMu.Unlock()
	message, ok := n.renameMessages[notificationID]

	return message, ok && message.key == key
}

func (n *Notifications) keepRenameMessage(notificationID int64, message renameMessage) {
	n.renameMu.Lock()
	defer n.renameMu.Unlock()
	if n.renameMessages == nil {
		n.renameMessages = map[int64]renameMessage{}
	}
	n.renameMessages[notificationID] = message
}

// sayRenamed tells the end of a rename of the library: by the message that
// followed it where there is one, else by a message of its own. Either way
// no message follows that rename any more.
func (n *Notifications) sayRenamed(
	ctx context.Context, notifier Notifier, live LiveNotifier, notificationID int64, fields map[string]string, event core.DeliveredEvent,
) error {
	message := core.NotificationOf(event, fields[core.FieldKeyLanguage])
	n.dress(&message, fields, event)
	if event.LibraryRename == nil || live == nil {
		return notifier.Send(ctx, fields, message)
	}
	key := message.LiveKey
	followed, ok := n.renameMessageOf(notificationID, key)
	if ok && !followed.ended {
		err := live.Edit(ctx, fields, followed.ref, message)
		if err == nil {
			n.keepRenameMessage(notificationID, renameMessage{key: key, ref: followed.ref, ended: true})

			return nil
		}
		if !errors.Is(err, core.ErrNotificationMessageGone) {
			return err
		}
	}
	ref, err := live.SendLive(ctx, fields, message)
	if err != nil {
		return err
	}
	n.keepRenameMessage(notificationID, renameMessage{key: key, ref: ref, ended: true})

	return nil
}

// followRename sends or changes the message of the rename of the library
// under way, when the connection is told renames and the rename moved
// since. A message that cannot be sent or changed is tried again at the
// next pass; it never stops the delivery.
func (n *Notifications) followRename(
	ctx context.Context, live LiveNotifier, notification core.Notification, schema core.NotificationSchema, fields map[string]string,
) {
	if n.renames == nil || schema.WholeHistory || !notification.Wants(schema, core.EventLibraryRenamed) {
		return
	}
	summary, ok := n.renames.LiveRename()
	if !ok {
		return
	}
	message := core.LibraryRenameNotification(summary, fields[core.FieldKeyLanguage])
	message.At = n.now()
	n.dress(&message, fields, core.DeliveredEvent{})
	followed, ok := n.renameMessageOf(notification.ID, message.LiveKey)
	if ok && (followed.ended || followed.done == summary.Done) {
		return
	}
	if ok {
		err := live.Edit(ctx, fields, followed.ref, message)
		if err == nil {
			n.keepRenameMessage(notification.ID, renameMessage{key: message.LiveKey, ref: followed.ref, done: summary.Done})

			return
		}
		if !errors.Is(err, core.ErrNotificationMessageGone) {
			n.logger.WarnContext(ctx, "rename message not changed", "notification_id", notification.ID, "error", err)

			return
		}
	}
	ref, err := live.SendLive(ctx, fields, message)
	if err != nil {
		n.logger.WarnContext(ctx, "rename message not sent", "notification_id", notification.ID, "error", err)

		return
	}
	n.keepRenameMessage(notification.ID, renameMessage{key: message.LiveKey, ref: ref, done: summary.Done})
}
