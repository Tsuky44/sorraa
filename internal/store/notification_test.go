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

func TestNotificationsKeepTheirFieldsAndTheirPlace(t *testing.T) {
	t.Parallel()
	s := open(t, filepath.Join(t.TempDir(), "sorraa.db"))
	ctx := context.Background()

	show, err := s.CreateMedia(ctx, series(t))
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 11, 26, 19, 0, 0, 0, time.UTC)
	if err := s.RecordEvent(ctx, core.Event{MediaID: show.ID, Kind: core.EventGrabbed, ReleaseName: "Breaking.Bad.S01E01", At: at}); err != nil {
		t.Fatal(err)
	}

	created, err := s.CreateNotification(ctx, core.Notification{
		Name: "Salon", Provider: "discord", Enabled: true,
		Settings: map[string]string{"username": "sorraa", "language": "fr"},
		Secrets:  map[string]string{"webhookUrl": "sealed"},
		Events:   []core.EventKind{core.EventGrabbed, core.EventImported},
	})
	if err != nil {
		t.Fatalf("CreateNotification() error = %v", err)
	}
	if created.Cursor != 1 {
		t.Errorf("Cursor = %d, want 1: the history so far is not delivered", created.Cursor)
	}
	got, err := s.Notification(ctx, created.ID)
	if err != nil || !reflect.DeepEqual(got, created) {
		t.Fatalf("Notification() = %+v, %v, want %+v", got, err, created)
	}

	if _, err := s.CreateNotification(ctx, core.Notification{Name: "salon", Provider: "ntfy"}); !errors.Is(err, core.ErrNotificationExists) {
		t.Errorf("same name, other case: error = %v, want ErrNotificationExists", err)
	}

	created.Settings = map[string]string{"language": "en"}
	created.Secrets = nil
	created.Enabled = false
	if err := s.UpdateNotification(ctx, created); err != nil {
		t.Fatal(err)
	}
	if err := s.AdvanceNotification(ctx, created.ID, 9, "HTTP 401"); err != nil {
		t.Fatal(err)
	}
	listed, err := s.Notifications(ctx)
	if err != nil || len(listed) != 1 {
		t.Fatalf("Notifications() = %v, %v", listed, err)
	}
	want := created
	want.Secrets, want.Cursor, want.LastError = map[string]string{}, 9, "HTTP 401"
	if !reflect.DeepEqual(listed[0], want) {
		t.Errorf("after the update = %+v, want %+v", listed[0], want)
	}

	if err := s.UpdateNotification(ctx, core.Notification{ID: 404, Name: "x", Provider: "ntfy"}); !errors.Is(err, core.ErrNotificationNotFound) {
		t.Errorf("update of an unknown one: %v", err)
	}
	if err := s.DeleteNotification(ctx, created.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Notification(ctx, created.ID); !errors.Is(err, core.ErrNotificationNotFound) {
		t.Errorf("after delete: %v", err)
	}
}

func TestTheRemovalOfAMediaOutlivesItInTheHistory(t *testing.T) {
	t.Parallel()
	s := open(t, filepath.Join(t.TempDir(), "sorraa.db"))
	ctx := context.Background()

	show, err := s.CreateMedia(ctx, series(t))
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 11, 26, 19, 0, 0, 0, time.UTC)
	for range 3 {
		if err := s.RecordEvent(ctx, core.Event{MediaID: show.ID, Kind: core.EventGrabbed, At: at}); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.DeleteMedia(ctx, show.ID); err != nil {
		t.Fatal(err)
	}
	removed := &core.RemovedMedia{ID: show.ID, Kind: show.Kind, Title: show.Title, Year: 2008, TMDBID: show.TMDBID, TVDBID: 81189, IMDBID: "tt0903747"}
	if err := s.RecordEvent(ctx, core.Event{Kind: core.EventDeleted, Message: core.DeletedWithFiles, At: at, Removed: removed}); err != nil {
		t.Fatal(err)
	}

	events, err := s.EventsAfter(ctx, 0, 10)
	if err != nil || len(events) != 1 {
		t.Fatalf("EventsAfter() = %v, %v, want the removal", events, err)
	}
	got := events[0]
	if got.ID != 4 {
		t.Errorf("the removal is event %d, want 4: the numbers of the events removed with the media are not given again", got.ID)
	}
	if got.MediaID != 0 || got.Year != 2008 || !reflect.DeepEqual(got.Removed, removed) || got.MediaTitle != show.Title || got.TMDBID != show.TMDBID ||
		got.TVDBID != 81189 || got.MediaKind != show.Kind {
		t.Errorf("removal = %+v, want it to name the media it was", got)
	}
}
