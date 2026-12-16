package app_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
)

// renameWatch is a rename of the library as far as a test has it.
type renameWatch struct {
	summary core.LibraryRenameSummary
	running bool
}

func (w *renameWatch) LiveRename() (core.LibraryRenameSummary, bool) {
	return w.summary, w.running
}

func TestARenameOfTheLibraryIsOneMessageThatFollowsItToItsEnd(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	service := &channel{shown: map[string]core.NotificationMessage{}}
	push := &recorderNotifier{}
	f := newNotifications(t, service, push)
	watch := &renameWatch{}
	f.notifications.WithRenames(watch)
	for _, settings := range []app.NotificationSettings{
		{Name: "salon", Provider: "live", Enabled: true},
		{Name: "phone", Provider: "recorder", Enabled: true, Secrets: map[string]string{"token": "t0ken"}},
	} {
		if _, err := f.notifications.Add(ctx, settings); err != nil {
			t.Fatal(err)
		}
	}
	film := heldFilm(t, f.db, 603, core.MediaFile{RootFolderID: 1, Path: "The Matrix (1999)/The Matrix.mkv", Size: 1})

	started := *f.clock
	watch.summary = core.LibraryRenameSummary{StartedAt: started, Running: true, Done: 40, Total: 100, Renamed: 40, Movies: 30, Series: 2, Episodes: 10}
	watch.running = true
	f.deliver(ctx, t)
	if len(service.shown) != 1 || service.shown["1"].Headline != "Renommage de la bibliothèque · 40 %" ||
		!containsField(service.shown["1"].Fields, "Films", "30") || !containsField(service.shown["1"].Fields, "Épisodes", "10") {
		t.Fatalf("shown = %+v, want the rename at 40 %%", service.shown)
	}

	// Unmoved, the message is left; moved, it is changed, not sent again.
	*f.clock = f.clock.Add(15 * time.Second)
	f.deliver(ctx, t)
	watch.summary.Done, watch.summary.Renamed, watch.summary.Failed = 90, 89, 1
	f.deliver(ctx, t)
	if len(service.shown) != 1 || service.shown["1"].Headline != "Renommage de la bibliothèque · 90 %" {
		t.Fatalf("shown = %+v, want the rename at 90 %%", service.shown)
	}

	// The files of each title are not told a person, the end of the rename
	// is: by the message that followed it.
	f.note(ctx, t, core.Event{MediaID: film.ID, Kind: core.EventRenamed, Message: "2 files", Bulk: true})
	watch.running = false
	*f.clock = f.clock.Add(time.Minute)
	f.note(ctx, t, core.Event{Kind: core.EventLibraryRenamed, Message: "99 files", LibraryRename: &core.LibraryRenameSummary{
		StartedAt: started, Done: 100, Total: 100, Renamed: 99, Failed: 1, Movies: 70, Series: 4, Episodes: 29,
		Elapsed: 75 * time.Second, Failures: []string{"The Matrix"},
	}})
	f.deliver(ctx, t)
	end := service.shown["1"]
	if len(service.shown) != 1 || end.Headline != "Bibliothèque renommée" || end.Body != "99 fichiers renommés, 1 échecs" ||
		!containsField(end.Fields, "Séries", "4") || !containsField(end.Fields, "Échecs", "1 (The Matrix)") ||
		!containsField(end.Fields, "Temps mis", "1 min 15 s") {
		t.Fatalf("shown = %+v, want the summary in the message of the rename", service.shown)
	}
	if len(push.messages) != 1 || push.messages[0].Headline != "Bibliothèque renommée" {
		t.Fatalf("pushed = %+v, want the summary only", push.messages)
	}

	// Over, the rename is not followed any more.
	watch.running = true
	f.deliver(ctx, t)
	if len(service.shown) != 1 || service.shown["1"].Headline != "Bibliothèque renommée" {
		t.Fatalf("shown = %+v, want the summary left as it is", service.shown)
	}
}

func TestTheFilesOfARenameOfTheLibraryStillReachAMachine(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newNotifications(t, &recorderNotifier{})
	film := heldFilm(t, f.db, 603, core.MediaFile{RootFolderID: 1, Path: "The Matrix (1999)/The Matrix.mkv", Size: 1})
	hook := f.add(t)
	f.note(ctx, t, core.Event{MediaID: film.ID, Kind: core.EventRenamed, Message: "2 files", Bulk: true})
	f.note(ctx, t, core.Event{Kind: core.EventLibraryRenamed, Message: "2 files", LibraryRename: &core.LibraryRenameSummary{Renamed: 2, Done: 2, Total: 2}})
	if err := f.webhooks.DeliverJob(ctx, ""); err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, delivered := range f.receiver.deliveries {
		got = append(got, delivered.headers["X-Sorraa-Event"])
	}
	if !slices.Equal(got, []string{"renamed"}) {
		t.Fatalf("webhook %d was given %v, want the files renamed only", hook.ID, got)
	}
}
