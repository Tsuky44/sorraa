package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
)

// Notifications follow the history as webhooks do (EF-42, ADR 0043).
const (
	// JobDeliverNotifications tells every notification what happened since
	// the last event it went through.
	JobDeliverNotifications = "notifications.deliver"
	// NotificationInterval is how often it runs.
	NotificationInterval = 15 * time.Second

	// notificationBatch bounds the events read at once for a notification,
	// and messagesPerPass the messages it is sent in one pass.
	notificationBatch = 50
	messagesPerPass   = 10
	// editsPerPass bounds the messages of a connection changed in one pass
	// as their downloads move (ADR 0053), which keeps under the limits of
	// the services.
	editsPerPass = 4

	// posterSize is the width of the poster a message shows.
	posterSize = "/w342"
)

// NotificationStore is the port to the persisted notifications and to the
// history they follow.
type NotificationStore interface {
	// CreateNotification returns core.ErrNotificationExists for a name
	// another notification has. The new one starts after the last event.
	CreateNotification(ctx context.Context, notification core.Notification) (core.Notification, error)
	Notification(ctx context.Context, id int64) (core.Notification, error)
	// Notifications returns the notifications by name.
	Notifications(ctx context.Context) ([]core.Notification, error)
	UpdateNotification(ctx context.Context, notification core.Notification) error
	DeleteNotification(ctx context.Context, id int64) error
	// AdvanceNotification moves the cursor of a notification and sets or
	// clears the error of its last delivery.
	AdvanceNotification(ctx context.Context, id, cursor int64, lastError string) error
	// EventsAfter returns at most limit events above afterID, oldest first.
	EventsAfter(ctx context.Context, afterID int64, limit int) ([]core.DeliveredEvent, error)

	// Grab returns a grab, or core.ErrGrabNotFound.
	Grab(ctx context.Context, id int64) (core.Grab, error)
	// The messages that follow their downloads (ADR 0053), by connection
	// and grab. A message of a connection that is gone is not saved.
	SaveLiveMessage(ctx context.Context, live core.LiveMessage) error
	LiveMessage(ctx context.Context, notificationID, grabID int64) (core.LiveMessage, bool, error)
	// LiveMessages returns those of a connection, the longest unchanged
	// first.
	LiveMessages(ctx context.Context, notificationID int64) ([]core.LiveMessage, error)
	DeleteLiveMessage(ctx context.Context, notificationID, grabID int64) error
}

// Notifier is the port to one service. fields holds every field of the
// connection, its secrets opened and its defaults filled in.
type Notifier interface {
	Schema() core.NotificationSchema
	Send(ctx context.Context, fields map[string]string, message core.NotificationMessage) error
}

// LiveNotifier is a Notifier that can change a message it sent: a grab is
// then one message that follows its download (ADR 0053).
type LiveNotifier interface {
	Notifier
	// SendLive sends a message and returns what the service knows it by.
	SendLive(ctx context.Context, fields map[string]string, message core.NotificationMessage) (string, error)
	// Edit changes the message ref names. Its error wraps
	// core.ErrNotificationMessageGone when the service no longer has it.
	Edit(ctx context.Context, fields map[string]string, ref string, message core.NotificationMessage) error
}

// fieldChecker is a Notifier that checks what its schema cannot say (an
// e-mail address, headers). Its errors wrap core.ErrInvalid.
type fieldChecker interface {
	Check(fields map[string]string) error
}

// PayloadMaker makes the body a machine receives for an event.
type PayloadMaker interface {
	Payload(ctx context.Context, event core.DeliveredEvent) WebhookPayload
}

// NotificationSettings is what an administrator states of a notification.
// Secrets holds the secrets typed: a value sets one, an empty value clears
// an optional one, a key left out keeps the one there is.
type NotificationSettings struct {
	Name     string
	Provider core.NotificationProvider
	Settings map[string]string
	Secrets  map[string]string
	Events   []core.EventKind
	Enabled  bool
}

// NotificationTest is the outcome of a test message.
type NotificationTest struct {
	OK bool
	// Detail says why the message was not taken.
	Detail string
}

// Notifications is the use cases around notifications (EF-42).
type Notifications struct {
	store      NotificationStore
	notifiers  map[core.NotificationProvider]Notifier
	order      []core.NotificationProvider
	payloads   PayloadMaker
	secrets    SecretBox
	posterBase string
	now        func() time.Time
	logger     *slog.Logger
}

// NewNotifications wires the notification use cases to their ports.
// posterBase is the address the posters of the source are under; the
// services are listed in the order of notifiers.
func NewNotifications(
	store NotificationStore, payloads PayloadMaker, secrets SecretBox, posterBase string, now func() time.Time, logger *slog.Logger,
	notifiers ...Notifier,
) *Notifications {
	n := &Notifications{
		store: store, notifiers: map[core.NotificationProvider]Notifier{}, payloads: payloads, secrets: secrets,
		posterBase: posterBase, now: now, logger: logger,
	}
	for _, notifier := range notifiers {
		provider := notifier.Schema().Provider
		n.notifiers[provider] = notifier
		n.order = append(n.order, provider)
	}

	return n
}

// Providers returns what each service takes, in the order they are offered.
func (n *Notifications) Providers() []core.NotificationSchema {
	schemas := make([]core.NotificationSchema, 0, len(n.order))
	for _, provider := range n.order {
		schemas = append(schemas, n.notifiers[provider].Schema())
	}

	return schemas
}

// Samples returns a message of each tone of the legend as a person reads it
// (ADR 0053): made-up events written as real ones are, with the poster and
// the link a connection that shows posters sends.
func (n *Notifications) Samples(language string) []core.NotificationMessage {
	samples := core.NotificationSamples(language, n.now())
	messages := make([]core.NotificationMessage, 0, len(samples))
	for _, sample := range samples {
		message := sample.Message
		n.dress(&message, map[string]string{core.FieldKeyPoster: "true"}, sample.Event)
		messages = append(messages, message)
	}

	return messages
}

// List returns the notifications by name.
func (n *Notifications) List(ctx context.Context) ([]core.Notification, error) {
	notifications, err := n.store.Notifications(ctx)
	if err != nil {
		return nil, fmt.Errorf("list notifications: %w", err)
	}

	return notifications, nil
}

// Add declares a notification. It is told what happens from now on.
func (n *Notifications) Add(ctx context.Context, settings NotificationSettings) (core.Notification, error) {
	notification, err := n.build(settings, nil)
	if err != nil {
		return core.Notification{}, fmt.Errorf("add notification: %w", err)
	}
	created, err := n.store.CreateNotification(ctx, notification.sealed)
	if err != nil {
		return core.Notification{}, fmt.Errorf("add notification %q: %w", notification.sealed.Name, err)
	}

	return created, nil
}

// Replace changes the settings of a notification, which keeps its service,
// its place in the history and the secrets no other value is given for.
func (n *Notifications) Replace(ctx context.Context, id int64, settings NotificationSettings) (core.Notification, error) {
	current, err := n.store.Notification(ctx, id)
	if err != nil {
		return core.Notification{}, fmt.Errorf("replace notification %d: %w", id, err)
	}
	if settings.Provider != current.Provider {
		return core.Notification{}, fmt.Errorf("replace notification %d: %w: a notification keeps its service", id, core.ErrInvalid)
	}
	notification, err := n.build(settings, current.Secrets)
	if err != nil {
		return core.Notification{}, fmt.Errorf("replace notification %d: %w", id, err)
	}
	updated := notification.sealed
	updated.ID, updated.Cursor, updated.LastError = id, current.Cursor, current.LastError
	if err := n.store.UpdateNotification(ctx, updated); err != nil {
		return core.Notification{}, fmt.Errorf("replace notification %d: %w", id, err)
	}

	return updated, nil
}

// Remove forgets a notification.
func (n *Notifications) Remove(ctx context.Context, id int64) error {
	if err := n.store.DeleteNotification(ctx, id); err != nil {
		return fmt.Errorf("remove notification %d: %w", id, err)
	}

	return nil
}

// Test sends a test message to a notification. A service that refuses it is
// an outcome, not an error.
func (n *Notifications) Test(ctx context.Context, id int64) (NotificationTest, error) {
	notification, err := n.store.Notification(ctx, id)
	if err != nil {
		return NotificationTest{}, fmt.Errorf("test notification %d: %w", id, err)
	}
	notifier, ok := n.notifiers[notification.Provider]
	if !ok {
		return NotificationTest{Detail: fmt.Sprintf("the service %q is not known to this version of sorraa", notification.Provider)}, nil
	}
	fields, err := n.fields(notifier.Schema(), notification, allKeys(notification.Secrets))
	if err != nil {
		return outcome(err)
	}

	return outcome(n.sendTest(ctx, notifier, notification.Name, fields))
}

// TestDraft sends a test message with settings not saved yet. With a
// notification id, the secrets the draft leaves out are those of that
// notification.
func (n *Notifications) TestDraft(ctx context.Context, settings NotificationSettings, id int64) (NotificationTest, error) {
	var kept map[string]string
	if id != 0 {
		current, err := n.store.Notification(ctx, id)
		if err != nil {
			return NotificationTest{}, fmt.Errorf("test notification %d: %w", id, err)
		}
		if current.Provider == settings.Provider {
			kept = current.Secrets
		}
	}
	notification, err := n.build(settings, kept)
	if err != nil {
		if errors.Is(err, core.ErrNotificationSecretUnreadable) {
			return outcome(err)
		}

		return NotificationTest{}, fmt.Errorf("test notification: %w", err)
	}

	return outcome(n.sendTest(ctx, notification.notifier, notification.sealed.Name, notification.fields))
}

// outcome turns the failure of a message into the outcome of a test.
func outcome(err error) (NotificationTest, error) {
	switch {
	case err == nil:
		return NotificationTest{OK: true}, nil
	case errors.Is(err, core.ErrNotificationDelivery), errors.Is(err, core.ErrNotificationSecretUnreadable), errors.Is(err, core.ErrInvalid):
		return NotificationTest{Detail: err.Error()}, nil
	default:
		return NotificationTest{}, err
	}
}

func (n *Notifications) sendTest(ctx context.Context, notifier Notifier, name string, fields map[string]string) error {
	at := n.now().UTC()
	message := core.NotificationTest(name, fields[core.FieldKeyLanguage], at)
	message.Link = core.TitleLink(fields[core.FieldKeyAddress], core.DeliveredEvent{})
	if notifier.Schema().WholeHistory {
		payload, err := json.Marshal(WebhookPayload{Event: core.EventTest, At: at, Message: "a test delivery from sorraa"})
		if err != nil {
			return fmt.Errorf("encode the test: %w", err)
		}
		message.Payload = payload
	}

	return notifier.Send(ctx, fields, message)
}

// DeliverJob is the handler of JobDeliverNotifications. A notification that
// fails is tried again from the same event at the next pass; it does not
// fail the job, which has other notifications to serve.
func (n *Notifications) DeliverJob(ctx context.Context, _ string) error {
	notifications, err := n.store.Notifications(ctx)
	if err != nil {
		return fmt.Errorf("deliver notifications: %w", err)
	}
	for _, notification := range notifications {
		if !notification.Enabled {
			continue
		}
		if err := n.deliver(ctx, notification); err != nil && ctx.Err() == nil {
			n.logger.WarnContext(ctx, "notification not delivered", "notification_id", notification.ID, "error", err)
		}
	}

	return nil
}

// deliver sends a notification the events it wants and has not gone
// through, in order, at most messagesPerPass of them, stopping at the first
// it cannot deliver. A person's service passes over what is too old.
func (n *Notifications) deliver(ctx context.Context, notification core.Notification) error {
	notifier, ok := n.notifiers[notification.Provider]
	if !ok {
		return fmt.Errorf("%w: unknown service %q", core.ErrInvalid, notification.Provider)
	}
	schema := notifier.Schema()
	fields, err := n.fields(schema, notification, allKeys(notification.Secrets))
	if err != nil {
		if notification.LastError != err.Error() {
			return n.store.AdvanceNotification(context.WithoutCancel(ctx), notification.ID, notification.Cursor, err.Error())
		}

		return err
	}

	live, follows := notifier.(LiveNotifier)
	follows = follows && fields[core.FieldKeyLive] == "true"
	cursor, sent, caughtUp := notification.Cursor, 0, true
	now := n.now()
pass:
	for {
		events, err := n.store.EventsAfter(ctx, cursor, notificationBatch)
		if err != nil {
			return err
		}
		for _, event := range events {
			if follows {
				folded, err := n.fold(ctx, notification.ID, event)
				if err != nil {
					return err
				}
				if folded {
					cursor = event.ID

					continue
				}
			}
			if !notification.Wants(schema, event.Kind) || !schema.Tells(event) ||
				(!schema.WholeHistory && now.Sub(event.At) > core.NotificationBacklog) {
				cursor = event.ID

				continue
			}
			if sent == messagesPerPass {
				caughtUp = false

				break pass
			}
			var err error
			if follows && event.Kind == core.EventGrabbed && event.GrabID != 0 {
				err = n.sendLive(ctx, live, schema, notification.ID, fields, event)
			} else {
				err = notifier.Send(ctx, fields, n.message(ctx, schema, fields, event))
			}
			if err != nil {
				// The place is kept, with the reason.
				if advanceErr := n.store.AdvanceNotification(context.WithoutCancel(ctx), notification.ID, cursor, err.Error()); advanceErr != nil {
					return advanceErr
				}

				return err
			}
			sent++
			cursor = event.ID
		}
		if len(events) < notificationBatch {
			break
		}
	}
	if follows {
		n.follow(ctx, live, notification.ID, fields, caughtUp)
	}

	if cursor != notification.Cursor || notification.LastError != "" {
		return n.store.AdvanceNotification(context.WithoutCancel(ctx), notification.ID, cursor, "")
	}

	return nil
}

// message makes the message of an event for a connection: its words in the
// language of the connection, the poster when it asks for it, the link to
// the title, and the body a machine reads for a service that is one.
func (n *Notifications) message(ctx context.Context, schema core.NotificationSchema, fields map[string]string, event core.DeliveredEvent) core.NotificationMessage {
	message := core.NotificationOf(event, fields[core.FieldKeyLanguage])
	n.dress(&message, fields, event)
	if schema.WholeHistory {
		payload, err := json.Marshal(n.payloads.Payload(ctx, event))
		if err != nil {
			n.logger.WarnContext(ctx, "delivery not encoded", "event_id", event.ID, "error", err)
		}
		message.Payload = payload
	}

	return message
}

// dress gives a message the poster of its title, when the connection asks
// for it, and the link to the title.
func (n *Notifications) dress(message *core.NotificationMessage, fields map[string]string, event core.DeliveredEvent) {
	if fields[core.FieldKeyPoster] == "true" && event.PosterPath != "" && n.posterBase != "" {
		message.PosterURL = n.posterBase + posterSize + event.PosterPath
	}
	message.Link = core.TitleLink(fields[core.FieldKeyAddress], event)
}

// liveMessage is the message of a grab followed, at the state its download
// is in.
func (n *Notifications) liveMessage(fields map[string]string, grabbed core.DeliveredEvent, live core.LiveMessage, state core.GrabProgress) core.NotificationMessage {
	message := core.LiveNotification(grabbed, live, state, fields[core.FieldKeyLanguage])
	n.dress(&message, fields, grabbed)

	return message
}

// fold adds an import or a failure of a grab a connection follows to its
// message, instead of telling it apart. It reports whether it did.
func (n *Notifications) fold(ctx context.Context, notificationID int64, event core.DeliveredEvent) (bool, error) {
	switch event.Kind {
	case core.EventImported, core.EventUpgraded, core.EventDownloadFailed, core.EventImportFailed:
	default:
		return false, nil
	}
	if event.GrabID == 0 {
		return false, nil
	}
	live, ok, err := n.store.LiveMessage(ctx, notificationID, event.GrabID)
	if err != nil || !ok {
		return false, err
	}
	live.Fold(event)

	return true, n.store.SaveLiveMessage(ctx, live)
}

// sendLive tells a grab as a message that follows its download, at the
// state the download is in now. A grab that is gone is told once.
func (n *Notifications) sendLive(
	ctx context.Context, notifier LiveNotifier, schema core.NotificationSchema, notificationID int64, fields map[string]string, event core.DeliveredEvent,
) error {
	grab, err := n.store.Grab(ctx, event.GrabID)
	if errors.Is(err, core.ErrGrabNotFound) {
		return notifier.Send(ctx, fields, n.message(ctx, schema, fields, event))
	}
	if err != nil {
		return err
	}
	now := n.now()
	state := core.GrabProgressOf(grab)
	live := core.LiveMessage{NotificationID: notificationID, GrabID: event.GrabID, EventID: event.ID, Since: now, UpdatedAt: now}
	ref, err := notifier.SendLive(ctx, fields, n.liveMessage(fields, event, live, state))
	if err != nil {
		return err
	}
	live.Ref, live.Stage, live.Progress = ref, state.Stage(), state.Progress

	// The message was sent: failing to remember it only stops it following
	// the download.
	if err := n.store.SaveLiveMessage(context.WithoutCancel(ctx), live); err != nil {
		n.logger.WarnContext(ctx, "message not followed", "notification_id", notificationID, "grab_id", event.GrabID, "error", err)
	}

	return nil
}

// follow changes the messages of a connection whose downloads moved, at most
// editsPerPass of them, the longest unchanged first. A message whose grab is
// over gets its last change once the pass told every event, so that its
// imports were folded into it. A message that cannot be changed is tried
// again at the next pass; it never stops the delivery.
func (n *Notifications) follow(ctx context.Context, notifier LiveNotifier, notificationID int64, fields map[string]string, caughtUp bool) {
	messages, err := n.store.LiveMessages(ctx, notificationID)
	if err != nil {
		n.logger.WarnContext(ctx, "followed messages not read", "notification_id", notificationID, "error", err)

		return
	}
	edits := 0
	for _, live := range messages {
		if edits == editsPerPass || ctx.Err() != nil {
			return
		}
		edited, err := n.followOne(ctx, notifier, fields, live, caughtUp)
		if edited {
			edits++
		}
		if err != nil {
			n.logger.WarnContext(ctx, "followed message not changed", "notification_id", notificationID, "grab_id", live.GrabID, "error", err)
		}
	}
}

// followOne changes one message when its download moved, and stops
// following it once its grab is over or gone, after core.LiveFor, or when
// the service no longer has it. It reports whether it called the service.
func (n *Notifications) followOne(ctx context.Context, notifier LiveNotifier, fields map[string]string, live core.LiveMessage, caughtUp bool) (bool, error) {
	stop := func() error {
		return n.store.DeleteLiveMessage(context.WithoutCancel(ctx), live.NotificationID, live.GrabID)
	}
	now := n.now()
	if now.Sub(live.Since) > core.LiveFor {
		return false, stop()
	}
	grab, err := n.store.Grab(ctx, live.GrabID)
	if errors.Is(err, core.ErrGrabNotFound) {
		return false, stop()
	}
	if err != nil {
		return false, err
	}
	events, err := n.store.EventsAfter(ctx, live.EventID-1, 1)
	if err != nil {
		return false, err
	}
	if len(events) == 0 || events[0].ID != live.EventID {
		return false, stop()
	}

	state := core.GrabProgressOf(grab)
	stage := state.Stage()
	switch {
	case stage.Over() && !caughtUp:
		return false, nil
	case !stage.Over() && !live.Due(stage, state.Progress, now):
		return false, nil
	}
	err = notifier.Edit(ctx, fields, live.Ref, n.liveMessage(fields, events[0], live, state))
	switch {
	case errors.Is(err, core.ErrNotificationMessageGone):
		return true, stop()
	case err != nil:
		return true, err
	case stage.Over():
		return true, stop()
	}
	live.Stage, live.Progress, live.UpdatedAt = stage, state.Progress, now

	return true, n.store.SaveLiveMessage(context.WithoutCancel(ctx), live)
}

// built is a notification checked against its service: as stored, its new
// secrets sealed, and its fields in clear for a message.
type built struct {
	sealed   core.Notification
	fields   map[string]string
	notifier Notifier
}

// build checks settings against the schema of their service and seals the
// secrets they state; the others are kept from kept, sealed.
func (n *Notifications) build(settings NotificationSettings, kept map[string]string) (built, error) {
	notifier, ok := n.notifiers[settings.Provider]
	if !ok {
		return built{}, fmt.Errorf("%w: unknown service %q", core.ErrInvalid, settings.Provider)
	}
	schema := notifier.Schema()
	notification, sealedKeys, err := core.NewNotification(core.NotificationDraft{
		Name: settings.Name, Provider: settings.Provider, Settings: settings.Settings, Secrets: settings.Secrets,
		Events: settings.Events, Enabled: settings.Enabled,
	}, schema, kept)
	if err != nil {
		return built{}, err
	}
	fields, err := n.fields(schema, notification, sealedKeys)
	if err != nil {
		return built{}, err
	}
	if checker, ok := notifier.(fieldChecker); ok {
		if err := checker.Check(fields); err != nil {
			return built{}, err
		}
	}

	for key, value := range notification.Secrets {
		if slices.Contains(sealedKeys, key) {
			continue
		}
		sealed, err := n.secrets.Seal(value)
		if err != nil {
			return built{}, fmt.Errorf("seal a secret: %w", err)
		}
		notification.Secrets[key] = sealed
	}

	return built{sealed: notification, fields: fields, notifier: notifier}, nil
}

// fields gives every field of a connection a value: its setting, its secret
// (opened when its key is in sealedKeys), or its default.
func (n *Notifications) fields(schema core.NotificationSchema, notification core.Notification, sealedKeys []string) (map[string]string, error) {
	fields := map[string]string{}
	for _, field := range schema.Fields {
		value := notification.Settings[field.Key]
		if field.Secret {
			value = notification.Secrets[field.Key]
			if value != "" && slices.Contains(sealedKeys, field.Key) {
				opened, err := n.secrets.Open(value)
				if err != nil {
					// The cause is dropped: it must never quote what it failed to open.
					return nil, core.ErrNotificationSecretUnreadable
				}
				value = opened
			}
		}
		if value == "" {
			value = field.Default
		}
		fields[field.Key] = value
	}

	return fields, nil
}

func allKeys(fields map[string]string) []string {
	keys := make([]string, 0, len(fields))
	for key := range fields {
		keys = append(keys, key)
	}

	return keys
}
