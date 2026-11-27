package app_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
	"github.com/Tsuky44/sorraa/internal/secret"
	"github.com/Tsuky44/sorraa/internal/store"
)

// delivery is what the fake receiver was handed.
type delivery struct {
	address string
	headers map[string]string
	body    []byte
}

// fakeReceiver records the deliveries and refuses them while failing is set.
type fakeReceiver struct {
	failing    bool
	deliveries []delivery
}

func (f *fakeReceiver) Send(_ context.Context, address string, headers map[string]string, body []byte) error {
	if f.failing {
		return fmt.Errorf("%w: the receiver answered HTTP 500", core.ErrWebhookDelivery)
	}
	f.deliveries = append(f.deliveries, delivery{address, headers, body})

	return nil
}

type webhookFixture struct {
	webhooks *app.Webhooks
	requests *app.Requests
	db       *store.Store
	receiver *fakeReceiver
}

func newWebhooks(t *testing.T) webhookFixture {
	t.Helper()

	f := newRequests(t)
	box, err := secret.NewBox(bytes.Repeat([]byte{3}, secret.KeySize))
	if err != nil {
		t.Fatal(err)
	}
	receiver := &fakeReceiver{}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	return webhookFixture{
		webhooks: app.NewWebhooks(f.db, receiver, f.requests, box, func() time.Time { return now }, logger),
		requests: f.requests,
		db:       f.db,
		receiver: receiver,
	}
}

func secretOf(s string) *string { return &s }

// add declares the webhook named onyx, signed with s3cret.
func (f webhookFixture) add(t *testing.T, events ...core.EventKind) core.Webhook {
	t.Helper()

	hook, err := f.webhooks.Add(context.Background(), app.WebhookSettings{
		Name: "onyx", URL: "https://onyx.example/hook/onyx", Secret: secretOf("s3cret"), Events: events, Enabled: true,
	})
	if err != nil {
		t.Fatalf("Add() error = %v", err)
	}

	return hook
}

func (f webhookFixture) record(t *testing.T, event core.Event) {
	t.Helper()

	event.At = now
	if err := f.db.RecordEvent(context.Background(), event); err != nil {
		t.Fatal(err)
	}
}

func TestWebhookDeliversSignedEventsInOrder(t *testing.T) {
	t.Parallel()
	f := newWebhooks(t)
	ctx := context.Background()

	view, _, err := f.requests.Create(ctx, app.NewRequest{Kind: core.MediaKindMovie, TMDBID: 603, RequesterName: "Ana", RequesterRef: "7"})
	if err != nil {
		t.Fatal(err)
	}
	media, err := f.db.Media(ctx, view.MediaID)
	if err != nil {
		t.Fatal(err)
	}
	f.record(t, core.Event{MediaID: media.ID, Kind: core.EventSearched, Message: "before the webhook"})
	hook := f.add(t, core.EventGrabbed, core.EventImported)
	unit := media.Units[0].ID
	f.record(t, core.Event{MediaID: media.ID, UnitID: unit, Kind: core.EventGrabbed, ReleaseName: "The.Matrix.1999.1080p"})
	f.record(t, core.Event{MediaID: media.ID, Kind: core.EventSearched, Message: "not subscribed"})
	f.record(t, core.Event{MediaID: media.ID, UnitID: unit, Kind: core.EventImported, Quality: core.QualityBluray1080p, Message: "The Matrix (1999).mkv"})

	if err := f.webhooks.DeliverJob(ctx, ""); err != nil {
		t.Fatalf("DeliverJob() error = %v", err)
	}

	if len(f.receiver.deliveries) != 2 {
		t.Fatalf("deliveries = %d, want the two events the webhook subscribed to", len(f.receiver.deliveries))
	}
	first, second := f.receiver.deliveries[0], f.receiver.deliveries[1]
	if first.headers["X-Sorraa-Event"] != "grabbed" || second.headers["X-Sorraa-Event"] != "imported" {
		t.Errorf("events delivered = %q then %q, want grabbed then imported", first.headers["X-Sorraa-Event"], second.headers["X-Sorraa-Event"])
	}
	if first.address != "https://onyx.example/hook/onyx" {
		t.Errorf("address = %q", first.address)
	}

	at, _ := strconv.ParseInt(second.headers["X-Sorraa-Timestamp"], 10, 64)
	if want := core.SignWebhook("s3cret", at, second.body); second.headers["X-Sorraa-Signature"] != want {
		t.Errorf("signature = %q, want %q", second.headers["X-Sorraa-Signature"], want)
	}

	var payload app.WebhookPayload
	if err := json.Unmarshal(second.body, &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Event != core.EventImported || payload.Media == nil || payload.Media.TMDBID != 603 || payload.Media.Kind != core.MediaKindMovie ||
		payload.Unit == nil || payload.Unit.Kind != core.UnitKindMovie || payload.Quality != string(core.QualityBluray1080p) {
		t.Errorf("payload = %+v, want an imported film of TMDb 603", payload)
	}
	if len(payload.Requests) != 1 || payload.Requests[0].ID != view.ID || payload.Requests[0].Requester != "Ana" {
		t.Errorf("requests = %+v, want Ana's request carried along", payload.Requests)
	}

	t.Run("nothing is delivered twice", func(t *testing.T) {
		if err := f.webhooks.DeliverJob(ctx, ""); err != nil {
			t.Fatal(err)
		}
		if len(f.receiver.deliveries) != 2 {
			t.Errorf("deliveries = %d after a second pass, want still 2", len(f.receiver.deliveries))
		}
		// The request made, the search before the webhook, then the three
		// events after it.
		if got, _ := f.db.Webhook(ctx, hook.ID); got.Cursor != 5 || got.LastError != "" {
			t.Errorf("webhook = %+v, want its cursor after the last event and no error", got)
		}
	})
}

func TestWebhookResumesFromTheEventThatFailed(t *testing.T) {
	t.Parallel()
	f := newWebhooks(t)
	ctx := context.Background()

	view, _, err := f.requests.Create(ctx, app.NewRequest{Kind: core.MediaKindMovie, TMDBID: 603, RequesterName: "Ana"})
	if err != nil {
		t.Fatal(err)
	}
	hook := f.add(t)
	f.record(t, core.Event{MediaID: view.MediaID, Kind: core.EventGrabbed, ReleaseName: "one"})
	f.record(t, core.Event{MediaID: view.MediaID, Kind: core.EventImported, ReleaseName: "two"})

	f.receiver.failing = true
	if err := f.webhooks.DeliverJob(ctx, ""); err != nil {
		t.Fatalf("DeliverJob() error = %v, want a failing receiver not to fail the job", err)
	}
	got, _ := f.db.Webhook(ctx, hook.ID)
	if got.Cursor != hook.Cursor || !strings.Contains(got.LastError, "HTTP 500") {
		t.Fatalf("webhook = %+v, want its place kept and the reason recorded", got)
	}

	f.receiver.failing = false
	if err := f.webhooks.DeliverJob(ctx, ""); err != nil {
		t.Fatal(err)
	}
	if len(f.receiver.deliveries) != 2 || f.receiver.deliveries[0].headers["X-Sorraa-Event"] != "grabbed" {
		t.Fatalf("deliveries = %d, want both events, the first first", len(f.receiver.deliveries))
	}
	if got, _ := f.db.Webhook(ctx, hook.ID); got.LastError != "" || got.Cursor != hook.Cursor+2 {
		t.Errorf("webhook = %+v, want the error cleared and the cursor moved by two", got)
	}
}

func TestWebhookNeverShowsItsSecret(t *testing.T) {
	t.Parallel()
	f := newWebhooks(t)
	ctx := context.Background()

	hook := f.add(t)
	if strings.Contains(hook.Secret, "s3cret") || hook.Secret == "" {
		t.Errorf("stored secret = %q, want it sealed", hook.Secret)
	}

	if _, err := f.webhooks.Add(ctx, app.WebhookSettings{Name: "unsigned", URL: "https://a.example", Enabled: true}); !errors.Is(err, core.ErrInvalid) {
		t.Errorf("Add() without a secret error = %v, want %v", err, core.ErrInvalid)
	}

	replaced, err := f.webhooks.Replace(ctx, hook.ID, app.WebhookSettings{Name: "renamed", URL: "https://b.example/hook", Enabled: true})
	if err != nil || replaced.Secret != hook.Secret || replaced.Name != "renamed" || replaced.Cursor != hook.Cursor {
		t.Errorf("Replace() without a secret = %+v, %v, want the secret and the place kept", replaced, err)
	}
	if _, err := f.webhooks.Replace(ctx, hook.ID, app.WebhookSettings{Name: "x", URL: "https://b.example", Secret: secretOf(""), Enabled: true}); !errors.Is(err, core.ErrInvalid) {
		t.Errorf("Replace() with an empty secret error = %v, want %v", err, core.ErrInvalid)
	}
}

func TestWebhookTestSaysWhetherTheReceiverAnswers(t *testing.T) {
	t.Parallel()
	f := newWebhooks(t)
	ctx := context.Background()
	hook := f.add(t)

	outcome, err := f.webhooks.Test(ctx, hook.ID)
	if err != nil || !outcome.OK {
		t.Fatalf("Test() = %+v, %v, want a delivery", outcome, err)
	}
	if len(f.receiver.deliveries) != 1 || f.receiver.deliveries[0].headers["X-Sorraa-Event"] != "test" {
		t.Errorf("deliveries = %+v, want one test event", f.receiver.deliveries)
	}

	f.receiver.failing = true
	outcome, err = f.webhooks.Test(ctx, hook.ID)
	if err != nil || outcome.OK || !strings.Contains(outcome.Detail, "HTTP 500") {
		t.Errorf("Test() of a refusing receiver = %+v, %v, want a failure with its reason", outcome, err)
	}
	if _, err := f.webhooks.Test(ctx, 4242); !errors.Is(err, core.ErrWebhookNotFound) {
		t.Errorf("Test() of an unknown webhook error = %v, want %v", err, core.ErrWebhookNotFound)
	}
}

func TestWebhookTestSettingsTriesWhatIsTypedAndSavesNothing(t *testing.T) {
	t.Parallel()
	f := newWebhooks(t)
	ctx := context.Background()
	hook := f.add(t)

	// A new webhook is signed with the secret it states.
	fresh := app.WebhookSettings{Name: "new", URL: "https://new.example/hook", Secret: secretOf("n3w"), Enabled: true}
	if outcome, err := f.webhooks.TestSettings(ctx, 0, fresh); err != nil || !outcome.OK {
		t.Fatalf("TestSettings() of a new webhook = %+v, %v, want a delivery", outcome, err)
	}
	first := f.receiver.deliveries[0]
	at, _ := strconv.ParseInt(first.headers["X-Sorraa-Timestamp"], 10, 64)
	if first.address != fresh.URL || first.headers["X-Sorraa-Signature"] != core.SignWebhook("n3w", at, first.body) {
		t.Errorf("delivery = %+v, want one to %s signed with the secret typed", first, fresh.URL)
	}

	// One being changed keeps its own secret when none is typed.
	changed := app.WebhookSettings{Name: "onyx", URL: "https://moved.example/hook", Enabled: true}
	if outcome, err := f.webhooks.TestSettings(ctx, hook.ID, changed); err != nil || !outcome.OK {
		t.Fatalf("TestSettings() of a changed webhook = %+v, %v, want a delivery", outcome, err)
	}
	second := f.receiver.deliveries[1]
	at, _ = strconv.ParseInt(second.headers["X-Sorraa-Timestamp"], 10, 64)
	if second.address != changed.URL || second.headers["X-Sorraa-Signature"] != core.SignWebhook("s3cret", at, second.body) {
		t.Errorf("delivery = %+v, want one to %s signed with the stored secret", second, changed.URL)
	}

	if hooks, err := f.webhooks.List(ctx); err != nil || len(hooks) != 1 || hooks[0].URL != hook.URL {
		t.Errorf("List() = %+v, %v, want the one webhook as it was saved", hooks, err)
	}

	f.receiver.failing = true
	if outcome, err := f.webhooks.TestSettings(ctx, 0, fresh); err != nil || outcome.OK || !strings.Contains(outcome.Detail, "HTTP 500") {
		t.Errorf("TestSettings() of a refusing receiver = %+v, %v, want a failure with its reason", outcome, err)
	}

	for name, tt := range map[string]struct {
		id       int64
		settings app.WebhookSettings
		want     error
	}{
		"a new webhook without a secret": {0, app.WebhookSettings{Name: "n", URL: "https://n.example", Enabled: true}, core.ErrInvalid},
		"an empty secret":                {hook.ID, app.WebhookSettings{Name: "n", URL: "https://n.example", Secret: secretOf(""), Enabled: true}, core.ErrInvalid},
		"credentials in the address":     {0, app.WebhookSettings{Name: "n", URL: "https://u:p@n.example", Secret: secretOf("x"), Enabled: true}, core.ErrInvalid},
		"an unknown webhook":             {4242, changed, core.ErrWebhookNotFound},
	} {
		if _, err := f.webhooks.TestSettings(ctx, tt.id, tt.settings); !errors.Is(err, tt.want) {
			t.Errorf("TestSettings() of %s error = %v, want %v", name, err, tt.want)
		}
	}
}

func TestDisabledWebhooksAreLeftAlone(t *testing.T) {
	t.Parallel()
	f := newWebhooks(t)
	ctx := context.Background()

	view, _, err := f.requests.Create(ctx, app.NewRequest{Kind: core.MediaKindMovie, TMDBID: 603, RequesterName: "Ana"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.webhooks.Add(ctx, app.WebhookSettings{Name: "off", URL: "https://a.example", Secret: secretOf("x"), Enabled: false}); err != nil {
		t.Fatal(err)
	}
	f.record(t, core.Event{MediaID: view.MediaID, Kind: core.EventGrabbed})

	if err := f.webhooks.DeliverJob(ctx, ""); err != nil || len(f.receiver.deliveries) != 0 {
		t.Errorf("DeliverJob() = %v with %d deliveries, want none for a disabled webhook", err, len(f.receiver.deliveries))
	}
}
