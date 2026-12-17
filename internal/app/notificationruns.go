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

// TidyWatch says how far the removal of tidy findings under way has come,
// for the message that follows it (ADR 0076).
type TidyWatch interface {
	// LiveTidy returns false when no removal run went through an item.
	LiveTidy() (core.LibraryTidySummary, bool)
}

// ExistingImportWatch says how far the import of existing folders under way
// has come, for the message that follows it (ADR 0078).
type ExistingImportWatch interface {
	// LiveExistingImport returns false when no import of existing folders
	// is under way.
	LiveExistingImport() (core.ExistingImportSummary, bool)
}

// liveRun is a run over the library that, on the services that can change a
// message, one message follows to its end: a rename (ADR 0075), a removal
// of tidy findings (ADR 0076), an import of existing folders (ADR 0078).
type liveRun struct {
	// kind is the kind of the event that tells its end.
	kind core.EventKind
	// now returns the message of the run under way in a language, and how
	// far it has come; false when none runs that a message follows.
	now func(language string) (core.NotificationMessage, int, bool)
}

// runMessageKey is the message a connection was sent for a kind of run.
type runMessageKey struct {
	notificationID int64
	kind           core.EventKind
}

// runMessage is the message a connection was sent for a run over the
// library: which run, what the service knows it by, how far it said the
// run was, and whether it told its end already.
type runMessage struct {
	key   string
	ref   string
	done  int
	ended bool
}

// WithRenames has a rename of the library told, on the services that can
// change a message, by one message that follows it to its end (ADR 0075).
func (n *Notifications) WithRenames(renames RenameWatch) *Notifications {
	n.runs = append(n.runs, liveRun{kind: core.EventLibraryRenamed, now: func(language string) (core.NotificationMessage, int, bool) {
		summary, ok := renames.LiveRename()
		if !ok {
			return core.NotificationMessage{}, 0, false
		}

		return core.LibraryRenameNotification(summary, language), summary.Done, true
	}})

	return n
}

// WithTidyRemovals has a removal of tidy findings told, on the services
// that can change a message, by one message that follows it to its end (ADR
// 0076).
func (n *Notifications) WithTidyRemovals(tidy TidyWatch) *Notifications {
	n.runs = append(n.runs, liveRun{kind: core.EventLibraryTidied, now: func(language string) (core.NotificationMessage, int, bool) {
		summary, ok := tidy.LiveTidy()
		if !ok {
			return core.NotificationMessage{}, 0, false
		}

		return core.LibraryTidyNotification(summary, language), summary.Done, true
	}})

	return n
}

// WithExistingImports has an import of existing folders told, on the
// services that can change a message, by one message that follows it to its
// end (ADR 0078).
func (n *Notifications) WithExistingImports(imports ExistingImportWatch) *Notifications {
	n.runs = append(n.runs, liveRun{kind: core.EventExistingImported, now: func(language string) (core.NotificationMessage, int, bool) {
		summary, ok := imports.LiveExistingImport()
		if !ok {
			return core.NotificationMessage{}, 0, false
		}

		return core.ExistingImportNotification(summary, language), summary.Files, true
	}})

	return n
}

// runMessageOf returns the message a connection was sent for a run, and
// false when there is none.
func (n *Notifications) runMessageOf(notificationID int64, kind core.EventKind, key string) (runMessage, bool) {
	n.runMu.Lock()
	defer n.runMu.Unlock()
	message, ok := n.runMessages[runMessageKey{notificationID: notificationID, kind: kind}]

	return message, ok && message.key == key
}

func (n *Notifications) keepRunMessage(notificationID int64, kind core.EventKind, message runMessage) {
	n.runMu.Lock()
	defer n.runMu.Unlock()
	if n.runMessages == nil {
		n.runMessages = map[runMessageKey]runMessage{}
	}
	n.runMessages[runMessageKey{notificationID: notificationID, kind: kind}] = message
}

// endsRun reports whether an event tells the end of a run over the library
// with what it came to.
func endsRun(event core.DeliveredEvent) bool {
	return (event.Kind == core.EventLibraryRenamed && event.LibraryRename != nil) ||
		(event.Kind == core.EventLibraryTidied && event.LibraryTidy != nil) ||
		(event.Kind == core.EventExistingImported && event.ExistingImport != nil)
}

// sayRunEnded tells the end of a run over the library: by the message that
// followed it where there is one, else by a message of its own. Either way
// no message follows that run any more.
func (n *Notifications) sayRunEnded(
	ctx context.Context, notifier Notifier, live LiveNotifier, notificationID int64, fields map[string]string, event core.DeliveredEvent,
) error {
	message := core.NotificationOf(event, fields[core.FieldKeyLanguage])
	n.dress(&message, fields, event)
	if !endsRun(event) || live == nil {
		return notifier.Send(ctx, fields, message)
	}
	key := message.LiveKey
	followed, ok := n.runMessageOf(notificationID, event.Kind, key)
	if ok && !followed.ended {
		err := live.Edit(ctx, fields, followed.ref, message)
		if err == nil {
			n.keepRunMessage(notificationID, event.Kind, runMessage{key: key, ref: followed.ref, ended: true})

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
	n.keepRunMessage(notificationID, event.Kind, runMessage{key: key, ref: ref, ended: true})

	return nil
}

// followRuns sends or changes the message of each run over the library
// under way, when the connection is told such runs and the run moved since.
// A message that cannot be sent or changed is tried again at the next pass;
// it never stops the delivery.
func (n *Notifications) followRuns(
	ctx context.Context, live LiveNotifier, notification core.Notification, schema core.NotificationSchema, fields map[string]string,
) {
	if schema.WholeHistory {
		return
	}
	for _, run := range n.runs {
		if notification.Wants(schema, run.kind) {
			n.followRun(ctx, live, notification.ID, run, fields)
		}
	}
}

func (n *Notifications) followRun(ctx context.Context, live LiveNotifier, notificationID int64, run liveRun, fields map[string]string) {
	message, done, ok := run.now(fields[core.FieldKeyLanguage])
	if !ok {
		return
	}
	message.At = n.now()
	n.dress(&message, fields, core.DeliveredEvent{})
	followed, ok := n.runMessageOf(notificationID, run.kind, message.LiveKey)
	if ok && (followed.ended || followed.done == done) {
		return
	}
	if ok {
		err := live.Edit(ctx, fields, followed.ref, message)
		if err == nil {
			n.keepRunMessage(notificationID, run.kind, runMessage{key: message.LiveKey, ref: followed.ref, done: done})

			return
		}
		if !errors.Is(err, core.ErrNotificationMessageGone) {
			n.logger.WarnContext(ctx, "message of a run not changed", "notification_id", notificationID, "run", run.kind, "error", err)

			return
		}
	}
	ref, err := live.SendLive(ctx, fields, message)
	if err != nil {
		n.logger.WarnContext(ctx, "message of a run not sent", "notification_id", notificationID, "run", run.kind, "error", err)

		return
	}
	n.keepRunMessage(notificationID, run.kind, runMessage{key: message.LiveKey, ref: ref, done: done})
}
