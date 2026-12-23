package app_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/connector/notify/discord"
	"github.com/Tsuky44/sorraa/internal/connector/notify/webhook"
	"github.com/Tsuky44/sorraa/internal/core"
	"github.com/Tsuky44/sorraa/internal/secret"
)

// fakeService is an HTTP service that records what it is sent and answers
// with status, 204 by default.
type fakeService struct {
	server *httptest.Server
	mu     sync.Mutex
	status int
	answer string
	bodies [][]byte
}

func newFakeService(t *testing.T) *fakeService {
	t.Helper()
	f := &fakeService{status: http.StatusNoContent}
	f.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// A message with files is a multipart form: its JSON is payload_json.
		var body []byte
		if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
			if err := r.ParseMultipartForm(1 << 20); err == nil {
				body = []byte(r.FormValue("payload_json"))
			}
		} else {
			body, _ = io.ReadAll(r.Body)
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		if f.status < 300 {
			f.bodies = append(f.bodies, body)
		}
		w.WriteHeader(f.status)
		_, _ = io.WriteString(w, f.answer)
	}))
	t.Cleanup(f.server.Close)

	return f
}

func (f *fakeService) refuse(status int, answer string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.status, f.answer = status, answer
}

func (f *fakeService) received(t *testing.T) []map[string]any {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	var all []map[string]any
	for _, body := range f.bodies {
		var decoded map[string]any
		if err := json.Unmarshal(body, &decoded); err != nil {
			t.Fatalf("not JSON: %s", body)
		}
		all = append(all, decoded)
	}

	return all
}

// recorderNotifier is a person's service that keeps the messages it is sent.
type recorderNotifier struct {
	messages []core.NotificationMessage
}

func (r *recorderNotifier) Schema() core.NotificationSchema {
	return core.NotificationSchema{
		Provider: "recorder", Name: "Recorder", Category: core.NotificationPush, Events: core.PersonEvents(),
		Fields: []core.NotificationField{{Key: "token", Kind: core.FieldText, Secret: true, Required: true}},
	}
}

func (r *recorderNotifier) Send(_ context.Context, fields map[string]string, message core.NotificationMessage) error {
	if fields["token"] != "t0ken" {
		return fmt.Errorf("%w: the token did not reach the service in clear", core.ErrNotificationDelivery)
	}
	r.messages = append(r.messages, message)

	return nil
}

type notificationFixture struct {
	webhookFixture
	notifications *app.Notifications
	clock         *time.Time
	box           *secret.Box
}

func newNotifications(t *testing.T, notifiers ...app.Notifier) notificationFixture {
	t.Helper()
	f := newWebhooks(t)
	box, err := secret.NewBox(bytes.Repeat([]byte{5}, secret.KeySize))
	if err != nil {
		t.Fatal(err)
	}
	clock := now
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	notifications := app.NewNotifications(f.db, f.webhooks, box, "https://image.tmdb.org/t/p", func() time.Time { return clock }, logger, notifiers...)

	return notificationFixture{webhookFixture: f, notifications: notifications, clock: &clock, box: box}
}

func (f notificationFixture) deliver(ctx context.Context, t *testing.T) {
	t.Helper()
	if err := f.notifications.DeliverJob(ctx, ""); err != nil {
		t.Fatalf("DeliverJob() error = %v", err)
	}
}

func TestDiscordIsToldFromTheTestToTheHistory(t *testing.T) {
	t.Parallel()
	service := newFakeService(t)
	f := newNotifications(t, discord.New(service.server.Client()))
	ctx := context.Background()
	address := service.server.URL + "/api/webhooks/1/s3cr3t-token"

	created, err := f.notifications.Add(ctx, app.NotificationSettings{
		Name: "Salon #films", Provider: discord.Provider, Enabled: true,
		Settings: map[string]string{"username": "sorraa", "poster": "true"},
		Secrets:  map[string]string{discord.KeyWebhookURL: address},
		Events:   []core.EventKind{core.EventImported, core.EventDeleted},
	})
	if err != nil {
		t.Fatalf("Add() error = %v", err)
	}
	if sealed := created.Secrets[discord.KeyWebhookURL]; sealed == "" || strings.Contains(sealed, "s3cr3t") {
		t.Fatalf("the address of the webhook is kept as %q, want it sealed", sealed)
	}

	t.Run("the test reaches the channel", func(t *testing.T) {
		outcome, err := f.notifications.Test(ctx, created.ID)
		if err != nil || !outcome.OK {
			t.Fatalf("Test() = %+v, %v", outcome, err)
		}
		got := service.received(t)
		if len(got) != 1 || got[0]["username"] != "sorraa" {
			t.Fatalf("received = %v", got)
		}
		if embed := got[0]["embeds"].([]any)[0].(map[string]any); embed["title"] != "Test de sorraa" ||
			!strings.Contains(embed["description"].(string), "Salon #films") {
			t.Errorf("test embed = %v", embed)
		}
	})

	view, _, err := f.requests.Create(ctx, app.NewRequest{Kind: core.MediaKindMovie, TMDBID: 603, RequesterName: "Ana"})
	if err != nil {
		t.Fatal(err)
	}
	media, err := f.db.Media(ctx, view.MediaID)
	if err != nil {
		t.Fatal(err)
	}
	unit := media.Units[0].ID

	t.Run("the events it wants are told, in order", func(t *testing.T) {
		f.note(ctx, t, core.Event{MediaID: media.ID, UnitID: unit, Kind: core.EventGrabbed, ReleaseName: "The.Matrix.1999.1080p"})
		f.note(ctx, t, core.Event{
			MediaID: media.ID, UnitID: unit, Kind: core.EventImported, ReleaseName: "The.Matrix.1999.1080p",
			Quality: core.QualityBluray1080p, Indexer: "ALPHA", DownloadClient: "qBittorrent", Message: "The Matrix (1999).mkv",
		})
		f.deliver(ctx, t)

		got := service.received(t)
		if len(got) != 2 {
			t.Fatalf("received %d messages, want the test and the import only", len(got))
		}
		embed := got[1]["embeds"].([]any)[0].(map[string]any)
		if embed["author"].(map[string]any)["name"] != "Importé" || embed["title"] != media.Title+" ("+itoa(media.Year)+")" ||
			embed["description"] != "`The.Matrix.1999.1080p`" || embed["url"] != "https://www.themoviedb.org/movie/603" {
			t.Errorf("import embed = %v", embed)
		}
		if media.PosterPath != "" {
			if thumbnail := embed["thumbnail"].(map[string]any)["url"]; thumbnail != "https://image.tmdb.org/t/p/w342"+media.PosterPath {
				t.Errorf("poster = %v", thumbnail)
			}
		}
	})

	t.Run("a refusal keeps the place and says why, without the address", func(t *testing.T) {
		service.refuse(http.StatusUnauthorized, `{"message": "Invalid Webhook Token", "code": 50027}`)
		f.note(ctx, t, core.Event{MediaID: media.ID, UnitID: unit, Kind: core.EventImported, ReleaseName: "again"})
		f.deliver(ctx, t)

		listed, err := f.notifications.List(ctx)
		if err != nil || len(listed) != 1 {
			t.Fatalf("List() = %v, %v", listed, err)
		}
		if lastError := listed[0].LastError; !strings.Contains(lastError, "Invalid Webhook Token") || strings.Contains(lastError, "s3cr3t") {
			t.Fatalf("last error = %q", lastError)
		}

		service.refuse(http.StatusNoContent, "")
		f.deliver(ctx, t)
		listed, _ = f.notifications.List(ctx)
		if got := service.received(t); len(got) != 3 || listed[0].LastError != "" {
			t.Fatalf("after the service came back: %d messages, last error %q", len(got), listed[0].LastError)
		}
	})

	t.Run("a removed title is told with what it was", func(t *testing.T) {
		removal := app.NewLibraryRemoval(f.db, nil).WithEvents(f.db, func() time.Time { return *f.clock })
		if err := removal.RemoveMedia(ctx, media.ID, false); err != nil {
			t.Fatal(err)
		}
		f.deliver(ctx, t)

		got := service.received(t)
		embed := got[len(got)-1]["embeds"].([]any)[0].(map[string]any)
		if embed["author"].(map[string]any)["name"] != "Supprimé" || embed["title"] != media.Title+" ("+itoa(media.Year)+")" ||
			embed["color"].(float64) != 0x9DA1AA {
			t.Errorf("removal embed = %v", embed)
		}
	})
}

// note writes an event in the history, now.
func (f notificationFixture) note(ctx context.Context, t *testing.T, event core.Event) {
	t.Helper()
	event.At = *f.clock
	if err := f.db.RecordEvent(ctx, event); err != nil {
		t.Fatal(err)
	}
}

func itoa(n int) string {
	b, _ := json.Marshal(n)

	return string(b)
}

func TestNotificationsTellPeopleOfNowAtTheirPace(t *testing.T) {
	t.Parallel()
	recorder := &recorderNotifier{}
	f := newNotifications(t, recorder)
	ctx := context.Background()

	if _, err := f.notifications.Add(ctx, app.NotificationSettings{
		Name: "phone", Provider: "recorder", Enabled: true, Secrets: map[string]string{"token": "t0ken"},
	}); err != nil {
		t.Fatal(err)
	}
	old := core.Event{Kind: core.EventHealthDegraded, Message: "long ago", At: now.Add(-7 * time.Hour)}
	if err := f.db.RecordEvent(ctx, old); err != nil {
		t.Fatal(err)
	}
	for range 12 {
		f.note(ctx, t, core.Event{Kind: core.EventHealthDegraded, Message: "now"})
	}
	f.note(ctx, t, core.Event{Kind: core.EventSearched, Message: "not for a person"})

	f.deliver(ctx, t)
	if len(recorder.messages) != 10 {
		t.Fatalf("first pass sent %d messages, want 10", len(recorder.messages))
	}
	for _, message := range recorder.messages {
		if message.Body == "long ago" {
			t.Fatal("an event older than six hours was told")
		}
	}
	f.deliver(ctx, t)
	if len(recorder.messages) != 12 {
		t.Fatalf("after the second pass %d messages, want 12", len(recorder.messages))
	}
	f.deliver(ctx, t)
	if len(recorder.messages) != 12 {
		t.Fatalf("a third pass sent %d messages again", len(recorder.messages)-12)
	}
}

func TestNotificationSecretsAreKeptReplacedAndTested(t *testing.T) {
	t.Parallel()
	recorder := &recorderNotifier{}
	f := newNotifications(t, recorder)
	ctx := context.Background()

	created, err := f.notifications.Add(ctx, app.NotificationSettings{
		Name: "phone", Provider: "recorder", Enabled: true, Secrets: map[string]string{"token": "t0ken"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.notifications.Add(ctx, app.NotificationSettings{Name: "other", Provider: "recorder"}); !errors.Is(err, core.ErrInvalid) {
		t.Errorf("a connection without its required secret: %v", err)
	}
	if _, err := f.notifications.Add(ctx, app.NotificationSettings{Name: "x", Provider: "fax"}); !errors.Is(err, core.ErrInvalid) {
		t.Errorf("an unknown service: %v", err)
	}

	replaced, err := f.notifications.Replace(ctx, created.ID, app.NotificationSettings{Name: "phone 2", Provider: "recorder", Enabled: true})
	if err != nil {
		t.Fatalf("Replace() without the secret: %v", err)
	}
	if replaced.Secrets["token"] != created.Secrets["token"] || replaced.Cursor != created.Cursor {
		t.Errorf("replace lost the secret or the place: %+v", replaced)
	}
	if outcome, err := f.notifications.Test(ctx, created.ID); err != nil || !outcome.OK {
		t.Errorf("Test() after replace = %+v, %v", outcome, err)
	}
	if _, err := f.notifications.Replace(ctx, created.ID, app.NotificationSettings{Name: "phone", Provider: "other"}); !errors.Is(err, core.ErrInvalid) {
		t.Errorf("a change of service: %v", err)
	}

	t.Run("a draft is tested with the secrets it keeps", func(t *testing.T) {
		outcome, err := f.notifications.TestDraft(ctx, app.NotificationSettings{Name: "draft", Provider: "recorder"}, created.ID)
		if err != nil || !outcome.OK {
			t.Fatalf("TestDraft() = %+v, %v", outcome, err)
		}
		outcome, err = f.notifications.TestDraft(ctx, app.NotificationSettings{
			Name: "draft", Provider: "recorder", Secrets: map[string]string{"token": "wrong"},
		}, 0)
		if err != nil || outcome.OK || outcome.Detail == "" {
			t.Fatalf("TestDraft() with a wrong token = %+v, %v", outcome, err)
		}
	})

	t.Run("a secret sealed with another key is to be entered again", func(t *testing.T) {
		other, err := secret.NewBox(bytes.Repeat([]byte{9}, secret.KeySize))
		if err != nil {
			t.Fatal(err)
		}
		logger := slog.New(slog.NewTextHandler(io.Discard, nil))
		elsewhere := app.NewNotifications(f.db, f.webhooks, other, "", time.Now, logger, recorder)
		outcome, err := elsewhere.Test(ctx, created.ID)
		if err != nil || outcome.OK || !strings.Contains(outcome.Detail, "enter it again") {
			t.Fatalf("Test() = %+v, %v", outcome, err)
		}
	})
}

func TestTheGenericWebhookReceivesTheDeliveryBody(t *testing.T) {
	t.Parallel()
	service := newFakeService(t)
	f := newNotifications(t, webhook.NewNotifier(service.server.Client(), time.Now))
	ctx := context.Background()

	if _, err := f.notifications.Add(ctx, app.NotificationSettings{
		Name: "Home Assistant", Provider: webhook.Provider, Enabled: true,
		Settings: map[string]string{webhook.KeyURL: service.server.URL + "/api/webhook/sorraa"},
	}); err != nil {
		t.Fatal(err)
	}
	if outcome, err := f.notifications.Test(ctx, 1); err != nil || !outcome.OK {
		t.Fatalf("Test() = %+v, %v", outcome, err)
	}
	view, _, err := f.requests.Create(ctx, app.NewRequest{Kind: core.MediaKindMovie, TMDBID: 603, RequesterName: "Ana"})
	if err != nil {
		t.Fatal(err)
	}
	old := core.Event{MediaID: view.MediaID, Kind: core.EventSearched, Message: "a machine is told of the past too", At: now.Add(-48 * time.Hour)}
	if err := f.db.RecordEvent(ctx, old); err != nil {
		t.Fatal(err)
	}
	f.deliver(ctx, t)

	got := service.received(t)
	if len(got) != 3 || got[0]["event"] != "test" {
		t.Fatalf("received = %v", got)
	}
	if got[1]["event"] != "requested" || got[1]["requestId"].(float64) != float64(view.ID) {
		t.Errorf("the request made is delivered with its number: %v", got[1])
	}
	media := got[2]["media"].(map[string]any)
	if got[2]["event"] != "searched" || media["tmdbId"].(float64) != 603 || len(got[2]["requests"].([]any)) != 1 {
		t.Errorf("delivery = %v", got[2])
	}
}
