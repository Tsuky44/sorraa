package app

import (
	"context"
	"errors"

	"github.com/Tsuky44/sorraa/internal/core"
)

// sendProblem tells a health problem as a message the return to health will
// change (ADR 0071).
func (n *Notifications) sendProblem(
	ctx context.Context, notifier LiveNotifier, notificationID int64, fields map[string]string, problem core.DeliveredEvent,
) error {
	message := core.HealthProblemNotification(problem, fields[core.FieldKeyLanguage])
	n.dress(&message, fields, problem)
	ref, err := notifier.SendLive(ctx, fields, message)
	if err != nil {
		return err
	}
	// The message was sent: failing to remember it only has the return to
	// health told by another.
	kept := core.HealthMessage{NotificationID: notificationID, EventID: problem.ID, Ref: ref}
	if err := n.store.SaveHealthMessage(context.WithoutCancel(ctx), kept); err != nil {
		n.logger.WarnContext(ctx, "health message not kept", "notification_id", notificationID, "event_id", problem.ID, "error", err)
	}

	return nil
}

// sayRestored tells a return to health: by the messages of the problems it
// ends where they can be changed, else by a message of its own. live is nil
// for a connection that does not follow. It reports whether messages are
// left to change at the next pass.
func (n *Notifications) sayRestored(
	ctx context.Context, notifier Notifier, live LiveNotifier, notificationID int64, fields map[string]string, restored core.DeliveredEvent,
) (bool, error) {
	outage, err := n.store.HealthOutageBefore(ctx, restored.ID)
	if err != nil {
		return false, err
	}
	if live != nil {
		changed, left, err := n.changeProblems(ctx, live, notificationID, fields, restored, outage)
		if err != nil || changed {
			return left, err
		}
	}
	message := core.HealthRestoredNotification(restored, "", outage.Began, fields[core.FieldKeyLanguage])
	n.dress(&message, fields, restored)

	return false, notifier.Send(ctx, fields, message)
}

// changeProblems changes the messages of the problems an outage had, at most
// editsPerPass of them, and forgets them. It reports whether it changed one,
// and whether some are left. Those of an earlier outage are only forgotten.
func (n *Notifications) changeProblems(
	ctx context.Context, live LiveNotifier, notificationID int64, fields map[string]string, restored core.DeliveredEvent, outage core.HealthOutage,
) (changed, left bool, err error) {
	messages, err := n.store.HealthMessages(ctx, notificationID)
	if err != nil {
		return false, false, err
	}
	edits := 0
	for _, kept := range messages {
		if outage.Holds(kept.EventID) {
			if edits == editsPerPass {
				return true, true, nil
			}
			problem, found, err := n.eventOf(ctx, kept.EventID)
			if err != nil {
				return changed, false, err
			}
			if found {
				edits++
				message := core.HealthRestoredNotification(restored, problem.Message, problem.At, fields[core.FieldKeyLanguage])
				n.dress(&message, fields, restored)
				err := live.Edit(ctx, fields, kept.Ref, message)
				if err != nil && !errors.Is(err, core.ErrNotificationMessageGone) {
					return changed, false, err
				}
				changed = changed || err == nil
			}
		}
		if err := n.store.DeleteHealthMessage(context.WithoutCancel(ctx), notificationID, kept.EventID); err != nil {
			return changed, false, err
		}
	}

	return changed, false, nil
}
