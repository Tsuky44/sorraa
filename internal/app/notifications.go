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

// Notifications follow the history as webhooks do (EF-42, ADR 0041).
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
}

// Notifier is the port to one service. fields holds every field of the
// connection, its secrets opened and its defaults filled in.
type Notifier interface {
	Schema() core.NotificationSchema
	Send(ctx context.Context, fields map[string]string, message core.NotificationMessage) error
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

	cursor, sent := notification.Cursor, 0
	now := n.now()
pass:
	for {
		events, err := n.store.EventsAfter(ctx, cursor, notificationBatch)
		if err != nil {
			return err
		}
		for _, event := range events {
			if !notification.Wants(schema, event.Kind) || (!schema.WholeHistory && now.Sub(event.At) > core.NotificationBacklog) {
				cursor = event.ID

				continue
			}
			if sent == messagesPerPass {
				break pass
			}
			if err := notifier.Send(ctx, fields, n.message(ctx, schema, fields, event)); err != nil {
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

	if cursor != notification.Cursor || notification.LastError != "" {
		return n.store.AdvanceNotification(context.WithoutCancel(ctx), notification.ID, cursor, "")
	}

	return nil
}

// message makes the message of an event for a connection: its words in the
// language of the connection, the poster when it asks for it, and the body a
// machine reads for a service that is one.
func (n *Notifications) message(ctx context.Context, schema core.NotificationSchema, fields map[string]string, event core.DeliveredEvent) core.NotificationMessage {
	message := core.NotificationOf(event, fields[core.FieldKeyLanguage])
	if fields[core.FieldKeyPoster] == "true" && event.PosterPath != "" && n.posterBase != "" {
		message.PosterURL = n.posterBase + posterSize + event.PosterPath
	}
	if schema.WholeHistory {
		payload, err := json.Marshal(n.payloads.Payload(ctx, event))
		if err != nil {
			n.logger.WarnContext(ctx, "delivery not encoded", "event_id", event.ID, "error", err)
		}
		message.Payload = payload
	}

	return message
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
