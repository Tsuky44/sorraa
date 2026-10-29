package store_test

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
)

func TestWebhooksStartAfterTheHistoryAndKeepTheirPlace(t *testing.T) {
	t.Parallel()
	s := open(t, filepath.Join(t.TempDir(), "sorraa.db"))
	ctx := context.Background()

	show, err := s.CreateMedia(ctx, series(t))
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 10, 23, 9, 0, 0, 0, time.UTC)
	var episode core.Unit
	for _, unit := range show.Units {
		if unit.Kind == core.UnitKindEpisode && unit.SeasonNumber == 1 && unit.EpisodeNumber == 1 {
			episode = unit
		}
	}
	for _, event := range []core.Event{
		{MediaID: show.ID, UnitID: episode.ID, Kind: core.EventGrabbed, ReleaseName: "Breaking.Bad.S01E01", At: at},
		{MediaID: show.ID, Kind: core.EventSearched, Message: "nothing", At: at.Add(time.Minute)},
	} {
		if err := s.RecordEvent(ctx, event); err != nil {
			t.Fatal(err)
		}
	}

	hook, err := s.CreateWebhook(ctx, core.Webhook{
		Name: "MediaHub", URL: "https://onyx.example/hook", Secret: "sealed", Events: []core.EventKind{core.EventGrabbed, core.EventImported}, Enabled: true,
	})
	if err != nil {
		t.Fatalf("CreateWebhook() error = %v", err)
	}
	if hook.Cursor != 2 {
		t.Errorf("Cursor = %d, want 2: the history so far is not delivered", hook.Cursor)
	}
	got, err := s.Webhook(ctx, hook.ID)
	if err != nil || !reflect.DeepEqual(got, hook) {
		t.Fatalf("Webhook() = %+v, %v, want %+v", got, err, hook)
	}

	t.Run("events after the cursor carry what they are about", func(t *testing.T) {
		imported := core.Event{MediaID: show.ID, UnitID: episode.ID, Kind: core.EventImported, Message: "path", At: at.Add(time.Hour)}
		if err := s.RecordEvent(ctx, imported); err != nil {
			t.Fatal(err)
		}
		events, err := s.EventsAfter(ctx, hook.Cursor, 10)
		if err != nil || len(events) != 1 {
			t.Fatalf("EventsAfter() = %v, %v, want the imported event", events, err)
		}
		e := events[0]
		if e.Kind != core.EventImported || e.MediaKind != core.MediaKindSeries || e.TMDBID != 1396 || e.UnitKind != core.UnitKindEpisode ||
			e.Season != 1 || e.Episode != 1 || e.MediaTitle != "Breaking Bad" {
			t.Errorf("event = %+v, want an imported episode 1x1 of Breaking Bad (TMDb 1396)", e)
		}
		whole, err := s.EventsAfter(ctx, 1, 1)
		if err != nil || len(whole) != 1 || whole[0].Kind != core.EventSearched || whole[0].UnitKind != "" {
			t.Errorf("EventsAfter(1) = %v, %v, want the search of the whole media, with no unit", whole, err)
		}
	})

	t.Run("the cursor advances, and the error is kept or cleared", func(t *testing.T) {
		if err := s.AdvanceWebhook(ctx, hook.ID, 3, "answered HTTP 500"); err != nil {
			t.Fatal(err)
		}
		if got, _ := s.Webhook(ctx, hook.ID); got.Cursor != 3 || got.LastError != "answered HTTP 500" {
			t.Errorf("after a failure = %+v, want cursor 3 and the error", got)
		}
		if err := s.AdvanceWebhook(ctx, hook.ID, 3, ""); err != nil {
			t.Fatal(err)
		}
		if got, _ := s.Webhook(ctx, hook.ID); got.LastError != "" {
			t.Errorf("LastError = %q, want it cleared", got.LastError)
		}
	})

	t.Run("an update leaves the cursor", func(t *testing.T) {
		hook.Name, hook.Enabled = "Onyx", false
		if err := s.UpdateWebhook(ctx, hook); err != nil {
			t.Fatal(err)
		}
		if got, _ := s.Webhook(ctx, hook.ID); got.Name != "Onyx" || got.Enabled || got.Cursor != 3 {
			t.Errorf("after update = %+v, want the new name, disabled, cursor 3", got)
		}
	})

	t.Run("names are unique and a webhook is forgotten once", func(t *testing.T) {
		if _, err := s.CreateWebhook(ctx, core.Webhook{Name: "ONYX", URL: "http://a.example", Secret: "x"}); !errors.Is(err, core.ErrWebhookExists) {
			t.Errorf("CreateWebhook(same name) error = %v, want %v", err, core.ErrWebhookExists)
		}
		if err := s.DeleteWebhook(ctx, hook.ID); err != nil {
			t.Fatal(err)
		}
		if err := s.DeleteWebhook(ctx, hook.ID); !errors.Is(err, core.ErrWebhookNotFound) {
			t.Errorf("DeleteWebhook() twice error = %v, want %v", err, core.ErrWebhookNotFound)
		}
	})
}
