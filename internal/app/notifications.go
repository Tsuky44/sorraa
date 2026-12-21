package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"sync"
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

	// Media returns a media, for the order a series is numbered in.
	Media(ctx context.Context, id int64) (core.Media, error)
	// Grab returns a grab, or core.ErrGrabNotFound.
	Grab(ctx context.Context, id int64) (core.Grab, error)
	// ListRequests returns up to limit requests whose id is above afterID,
	// by id; RequestServedBefore whether an event before another said one
	// was served.
	ListRequests(ctx context.Context, filter core.RequestFilter, afterID int64, limit int) ([]core.Request, error)
	RequestServedBefore(ctx context.Context, request core.Request, eventID int64) (bool, error)
	// The messages that follow their downloads (ADR 0053), by connection
	// and grab. A message of a connection that is gone is not saved.
	SaveLiveMessage(ctx context.Context, live core.LiveMessage) error
	LiveMessage(ctx context.Context, notificationID, grabID int64) (core.LiveMessage, bool, error)
	// LiveMessages returns those of a connection, the longest unchanged
	// first.
	LiveMessages(ctx context.Context, notificationID int64) ([]core.LiveMessage, error)
	DeleteLiveMessage(ctx context.Context, notificationID, grabID int64) error
	// The messages that told a health problem (ADR 0071), by connection and
	// event, the oldest first. One of a connection that is gone is not saved.
	SaveHealthMessage(ctx context.Context, message core.HealthMessage) error
	HealthMessages(ctx context.Context, notificationID int64) ([]core.HealthMessage, error)
	DeleteHealthMessage(ctx context.Context, notificationID, eventID int64) error
	// HealthOutageBefore returns the outage a return to health ended.
	HealthOutageBefore(ctx context.Context, restoredID int64) (core.HealthOutage, error)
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
	imports    ImportWatch
	now        func() time.Time
	logger     *slog.Logger

	// runs are the runs over the library a message follows (ADR 0075,
	// 0076); runMessages holds, per connection and kind of run, the
	// message of the last one it was told.
	runs        []liveRun
	runMu       sync.Mutex
	runMessages map[runMessageKey]runMessage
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

// WithImports makes the messages that follow an import say how far it is
// (ADR 0062).
func (n *Notifications) WithImports(imports ImportWatch) *Notifications {
	n.imports = imports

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
	if !follows {
		live = nil
	}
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
			tells := notification.Wants(schema, event.Kind) && schema.Tells(event)
			if event.Kind == core.EventImportStarted {
				tells = follows && (notification.Wants(schema, core.EventImported) || notification.Wants(schema, core.EventUpgraded))
			}
			if !tells || (!schema.WholeHistory && now.Sub(event.At) > core.NotificationBacklog) {
				cursor = event.ID

				continue
			}
			if follows && event.Kind == core.EventRequestChanged {
				said, err := n.saidWithItsImport(ctx, live, notification.ID, fields, event)
				if err != nil {
					return err
				}
				if said {
					cursor = event.ID

					continue
				}
			}
			if sent == messagesPerPass {
				caughtUp = false

				break pass
			}
			var err error
			left := false
			switch {
			case event.Kind == core.EventImportStarted:
				err = n.startImport(ctx, live, notification.ID, fields, event)
			case follows && event.Kind == core.EventGrabbed && event.GrabID != 0:
				err = n.sendLive(ctx, live, schema, notification.ID, fields, event)
			case follows && event.Kind == core.EventHealthDegraded && notification.Wants(schema, core.EventHealthRestored):
				err = n.sendProblem(ctx, live, notification.ID, fields, event)
			case event.Kind == core.EventHealthRestored && !schema.WholeHistory:
				left, err = n.sayRestored(ctx, notifier, live, notification.ID, fields, event)
			case event.Kind == core.EventLibraryRenamed || event.Kind == core.EventLibraryTidied || event.Kind == core.EventExistingImported:
				err = n.sayRunEnded(ctx, notifier, live, notification.ID, fields, event)
			default:
				err = notifier.Send(ctx, fields, n.message(ctx, schema, fields, event))
			}
			if err != nil {
				// The place is kept, with the reason.
				if advanceErr := n.store.AdvanceNotification(context.WithoutCancel(ctx), notification.ID, cursor, err.Error()); advanceErr != nil {
					return advanceErr
				}

				return err
			}
			if left {
				// The rest of its messages are changed at the next pass.
				caughtUp = false

				break pass
			}
			sent++
			cursor = event.ID
		}
		if len(events) < notificationBatch {
			break
		}
	}
	if follows {
		n.follow(ctx, live, notification.ID, fields, cursor, caughtUp)
		n.followRuns(ctx, live, notification, schema, fields)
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
	message := core.NotificationOf(n.inOrder(ctx, event), fields[core.FieldKeyLanguage])
	n.dress(&message, fields, event)
	if schema.WholeHistory {
		// The payload numbers the event in that order itself.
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

// inOrder returns an event about a season or an episode of a series as its
// message names it: in the order the series follows, as its releases and
// its files are numbered (ADR 0069). A media that cannot be read keeps the
// aired numbers of the history.
func (n *Notifications) inOrder(ctx context.Context, event core.DeliveredEvent) core.DeliveredEvent {
	if event.MediaKind != core.MediaKindSeries || event.MediaID == 0 ||
		(event.UnitKind != core.UnitKindEpisode && event.UnitKind != core.UnitKindSeason) {
		return event
	}
	media, err := n.store.Media(ctx, event.MediaID)
	if err != nil {
		n.logger.WarnContext(ctx, "media of a message not read, its aired numbers are kept", "event_id", event.ID, "error", err)

		return event
	}
	event.Season, event.Episode = numbersInOrder(media, event.UnitKind, event.Season, event.Episode)

	return event
}

// liveMessage is the message of a grab followed, at the state its download
// is in.
func (n *Notifications) liveMessage(
	ctx context.Context, fields map[string]string, grabbed core.DeliveredEvent, live core.LiveMessage, state core.GrabProgress,
) core.NotificationMessage {
	message := core.LiveNotification(n.inOrder(ctx, grabbed), live, state, fields[core.FieldKeyLanguage])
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
	if live.Phase == core.LiveAvailable {
		// Its title was said available: the import was told already, by the
		// message that ended it.
		imported := event.Kind == core.EventImported || event.Kind == core.EventUpgraded

		return imported, nil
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
	live := core.LiveMessage{
		NotificationID: notificationID, GrabID: event.GrabID, Phase: core.LiveGrab, EventID: event.ID, Since: now, UpdatedAt: now,
	}

	return n.sendFollowed(ctx, notifier, fields, event, live, n.stateOf(grab))
}

// sendFollowed sends a message at the state of its grab, and remembers it to
// be changed as the grab moves.
func (n *Notifications) sendFollowed(
	ctx context.Context, notifier LiveNotifier, fields map[string]string, event core.DeliveredEvent, live core.LiveMessage, state core.GrabProgress,
) error {
	ref, err := notifier.SendLive(ctx, fields, n.liveMessage(ctx, fields, event, live, state))
	if err != nil {
		return err
	}
	live.Ref, live.Stage, live.Progress = ref, state.StageIn(live.Phase), state.ProgressIn(live.Phase)
	if live.Stage.Over() {
		// What the grab ended with is folded later in the pass: the message
		// is changed once it is.
		live.Stage = ""
	}

	// The message was sent: failing to remember it only stops it following
	// the grab.
	if err := n.store.SaveLiveMessage(context.WithoutCancel(ctx), live); err != nil {
		n.logger.WarnContext(ctx, "message not followed", "notification_id", live.NotificationID, "grab_id", live.GrabID, "error", err)
	}

	return nil
}

// stateOf is where a grab stands, with how far its import is while it runs.
func (n *Notifications) stateOf(grab core.Grab) core.GrabProgress {
	if n.imports != nil {
		if run, running := n.imports.ImportRun(grab.ID); running {
			return core.GrabProgressOf(grab, &run)
		}
	}

	return core.GrabProgressOf(grab, nil)
}

// startImport tells that the import of a grab began, as a message of its own
// that follows it (ADR 0062); the message of the grab is left at
// "downloaded". An import that resumes after a restart goes on in the message
// it has; one relaunched after a failure has a new one.
func (n *Notifications) startImport(
	ctx context.Context, notifier LiveNotifier, notificationID int64, fields map[string]string, event core.DeliveredEvent,
) error {
	grab, err := n.store.Grab(ctx, event.GrabID)
	if errors.Is(err, core.ErrGrabNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	state := n.stateOf(grab)
	before, followed, err := n.store.LiveMessage(ctx, notificationID, event.GrabID)
	if err != nil {
		return err
	}
	if followed && before.Phase == core.LiveImport && before.Stage != core.StageImportFailed {
		return nil
	}
	now := n.now()
	live := core.LiveMessage{
		NotificationID: notificationID, GrabID: event.GrabID, Phase: core.LiveImport, EventID: event.ID, Since: now, UpdatedAt: now,
	}
	if err := n.sendFollowed(ctx, notifier, fields, event, live, state); err != nil {
		return err
	}
	if followed && before.Phase == core.LiveGrab {
		n.leaveDownloaded(ctx, notifier, fields, before, state)
	}

	return nil
}

// leaveDownloaded leaves the message of a grab at "downloaded". Failing to
// do so leaves it as it was: what follows is said by the next message.
func (n *Notifications) leaveDownloaded(
	ctx context.Context, notifier LiveNotifier, fields map[string]string, live core.LiveMessage, state core.GrabProgress,
) {
	grabbed, found, err := n.eventOf(ctx, live.EventID)
	if err == nil && found {
		message := core.DownloadedNotification(n.inOrder(ctx, grabbed), state, fields[core.FieldKeyLanguage])
		n.dress(&message, fields, grabbed)
		err = notifier.Edit(ctx, fields, live.Ref, message)
	}
	if err != nil && !errors.Is(err, core.ErrNotificationMessageGone) {
		n.logger.WarnContext(ctx, "followed message not changed", "notification_id", live.NotificationID, "grab_id", live.GrabID, "error", err)
	}
}

// eventOf returns an event of the history, and whether it is still there.
func (n *Notifications) eventOf(ctx context.Context, id int64) (core.DeliveredEvent, bool, error) {
	events, err := n.store.EventsAfter(ctx, id-1, 1)
	if err != nil || len(events) == 0 || events[0].ID != id {
		return core.DeliveredEvent{}, false, err
	}

	return events[0], true, nil
}

// saidWithItsImport has a request served said by the message that tells its
// title is available (ADR 0062), rather than by one more: it is kept for that
// message while the import runs, and added to it once it was sent. It reports
// whether the request is said that way.
func (n *Notifications) saidWithItsImport(
	ctx context.Context, notifier LiveNotifier, notificationID int64, fields map[string]string, event core.DeliveredEvent,
) (bool, error) {
	messages, err := n.store.LiveMessages(ctx, notificationID)
	if err != nil {
		return false, err
	}
	// The one changed last is the one that served it.
	for _, live := range slices.Backward(messages) {
		if live.Phase == core.LiveGrab || live.RequestEventID != 0 || live.Stage == core.StageImportFailed {
			continue
		}
		started, found, err := n.eventOf(ctx, live.EventID)
		if err != nil {
			return false, err
		}
		if !found || started.MediaID != event.MediaID || event.MediaID == 0 {
			continue
		}
		live.RequestEventID = event.ID
		if live.Phase == core.LiveAvailable {
			if n.now().Sub(live.UpdatedAt) > core.LiveAvailableFor {
				continue
			}
			if err := notifier.Edit(ctx, fields, live.Ref, n.availableMessage(ctx, fields, started, live, &event, live.UpdatedAt)); err != nil {
				// It is told on its own.
				n.logger.WarnContext(ctx, "followed message not changed", "notification_id", notificationID, "grab_id", live.GrabID, "error", err)

				return false, nil
			}
		}

		return true, n.store.SaveLiveMessage(context.WithoutCancel(ctx), live)
	}

	return false, nil
}

// availableMessage is the message that says a grab imported is available,
// and how long it took: since it was asked for, or since its release was
// taken for an upgrade and for what nobody was waiting for. It is not said of
// a grab that cannot be read.
func (n *Notifications) availableMessage(
	ctx context.Context, fields map[string]string, started core.DeliveredEvent, live core.LiveMessage, request *core.DeliveredEvent, at time.Time,
) core.NotificationMessage {
	var named int64
	if request != nil {
		named = request.RequestID
	}
	var since time.Time
	if grab, err := n.store.Grab(ctx, live.GrabID); err == nil {
		since = grab.GrabbedAt
		if !live.Upgraded {
			asked, err := n.askedAt(ctx, grab, started, named, at)
			if err != nil {
				n.logger.WarnContext(ctx, "requests of an available message not read, its time is that of its release", "grab_id", live.GrabID, "error", err)
			} else if !asked.IsZero() {
				since = asked
			}
		}
	} else if !errors.Is(err, core.ErrGrabNotFound) {
		n.logger.WarnContext(ctx, "grab of an available message not read, its time is left out", "grab_id", live.GrabID, "error", err)
	}
	if request != nil {
		numbered := n.inOrder(ctx, *request)
		request = &numbered
	}
	message := core.AvailableNotification(n.inOrder(ctx, started), live, request, since, at, fields[core.FieldKeyLanguage])
	n.dress(&message, fields, started)

	return message
}

// askedAt returns when what a grab brought to the library at a time was asked
// for, by a request nothing had served before its import began; named is the
// one its message says, 0 for none. It is zero when nobody was waiting for it.
func (n *Notifications) askedAt(ctx context.Context, grab core.Grab, started core.DeliveredEvent, named int64, at time.Time) (time.Time, error) {
	media, err := n.store.Media(ctx, grab.MediaID)
	if err != nil {
		return time.Time{}, err
	}
	requests, err := n.store.ListRequests(ctx, core.RequestFilter{Kind: media.Kind, TMDBID: media.TMDBID}, 0, MaxPageSize)
	if err != nil {
		return time.Time{}, err
	}
	waiting := make([]core.Request, 0, len(requests))
	for _, request := range requests {
		if request.MediaID != media.ID || request.CreatedAt.After(at) {
			continue
		}
		served, err := n.store.RequestServedBefore(ctx, request, started.ID)
		if err != nil {
			return time.Time{}, err
		}
		if !served {
			waiting = append(waiting, request)
		}
	}

	return core.AskedAt(media, grab.UnitID, waiting, named), nil
}

// requestOf returns the event of the request a followed message is to say;
// nil for none.
func (n *Notifications) requestOf(ctx context.Context, live core.LiveMessage) (*core.DeliveredEvent, error) {
	if live.RequestEventID == 0 {
		return nil, nil //nolint:nilnil // no request is no event
	}
	event, found, err := n.eventOf(ctx, live.RequestEventID)
	if err != nil || !found {
		return nil, err
	}

	return &event, nil
}

// sayAvailable tells, as a new message, that a grab imported is available,
// and keeps that message a while for the request it may serve.
func (n *Notifications) sayAvailable(
	ctx context.Context, notifier LiveNotifier, fields map[string]string, started core.DeliveredEvent, live core.LiveMessage,
) error {
	request, err := n.requestOf(ctx, live)
	if err != nil {
		return err
	}
	now := n.now()
	ref, err := notifier.SendLive(ctx, fields, n.availableMessage(ctx, fields, started, live, request, now))
	if err != nil {
		return err
	}
	live.Phase, live.Ref, live.UpdatedAt = core.LiveAvailable, ref, now

	return n.store.SaveLiveMessage(context.WithoutCancel(ctx), live)
}

// follow changes the messages of a connection whose downloads moved, at most
// editsPerPass of them, the longest unchanged first. A message whose grab is
// over gets its last change once the pass told every event up to cursor and
// none came after it, so that its imports were folded into it. A message that
// cannot be changed is tried again at the next pass; it never stops the
// delivery.
func (n *Notifications) follow(
	ctx context.Context, notifier LiveNotifier, notificationID int64, fields map[string]string, cursor int64, caughtUp bool,
) {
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
		edited, err := n.followOne(ctx, notifier, fields, live, cursor, caughtUp)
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
func (n *Notifications) followOne(
	ctx context.Context, notifier LiveNotifier, fields map[string]string, live core.LiveMessage, cursor int64, caughtUp bool,
) (bool, error) {
	stop := func() error {
		return n.store.DeleteLiveMessage(context.WithoutCancel(ctx), live.NotificationID, live.GrabID)
	}
	now := n.now()
	if now.Sub(live.Since) > core.LiveFor || (live.Phase == core.LiveAvailable && now.Sub(live.UpdatedAt) > core.LiveAvailableFor) {
		return false, stop()
	}
	if live.Phase == core.LiveAvailable {
		return false, nil
	}
	grab, err := n.store.Grab(ctx, live.GrabID)
	if errors.Is(err, core.ErrGrabNotFound) {
		return false, stop()
	}
	if err != nil {
		return false, err
	}
	started, found, err := n.eventOf(ctx, live.EventID)
	if err != nil {
		return false, err
	}
	if !found {
		return false, stop()
	}

	state := n.stateOf(grab)
	stage, progress := state.StageIn(live.Phase), state.ProgressIn(live.Phase)
	if stage.Over() && caughtUp {
		// An import records its files before it ends its grab: one that
		// ended since the pass read the history has events it did not tell.
		if caughtUp, err = n.toldAll(ctx, cursor); err != nil {
			return false, err
		}
	}
	switch {
	case stage.Over() && !caughtUp:
		return false, nil
	case !stage.Over() && !live.Due(stage, progress, now):
		return false, nil
	case live.Phase == core.LiveImport && live.Stage == core.StageImportFailed && !stage.Over():
		// Relaunched, it has a message of its own once it places files.
		return false, nil
	}
	if live.Stage != stage || !stage.Over() {
		err = notifier.Edit(ctx, fields, live.Ref, n.liveMessage(ctx, fields, started, live, state))
	}
	gone := errors.Is(err, core.ErrNotificationMessageGone)
	imported := live.Phase == core.LiveImport && stage == core.StageImported
	switch {
	case err != nil && !gone:
		return true, err
	case (gone || stage.Over()) && !imported:
		return true, stop()
	}
	live.Stage, live.Progress, live.UpdatedAt = stage, progress, now
	if err := n.store.SaveLiveMessage(context.WithoutCancel(ctx), live); err != nil {
		return true, err
	}
	switch {
	case imported:
		return true, n.sayAvailable(ctx, notifier, fields, started, live)
	case stage == core.StageImportFailed && live.RequestEventID != 0:
		return true, n.sayRequest(ctx, notifier, fields, live)
	}

	return true, nil
}

// toldAll reports whether no event came after cursor.
func (n *Notifications) toldAll(ctx context.Context, cursor int64) (bool, error) {
	events, err := n.store.EventsAfter(ctx, cursor, 1)

	return len(events) == 0, err
}

// sayRequest tells on its own a request that was kept for a message the
// failure of its import leaves unsent.
func (n *Notifications) sayRequest(ctx context.Context, notifier LiveNotifier, fields map[string]string, live core.LiveMessage) error {
	request, err := n.requestOf(ctx, live)
	if err != nil {
		return err
	}
	if request != nil {
		message := core.NotificationOf(n.inOrder(ctx, *request), fields[core.FieldKeyLanguage])
		n.dress(&message, fields, *request)
		if err := notifier.Send(ctx, fields, message); err != nil {
			return err
		}
	}
	live.RequestEventID = 0

	return n.store.SaveLiveMessage(context.WithoutCancel(ctx), live)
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
