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

// tidyWatch is a removal of tidy findings as far as a test has it.
type tidyWatch struct {
	summary core.LibraryTidySummary
	running bool
}

func (w *tidyWatch) LiveTidy() (core.LibraryTidySummary, bool) {
	return w.summary, w.running
}

func TestARemovalOfTidyFindingsIsOneMessageThatFollowsItToItsEnd(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	service := &channel{shown: map[string]core.NotificationMessage{}}
	push := &recorderNotifier{}
	f := newNotifications(t, service, push)
	renames, removals := &renameWatch{}, &tidyWatch{}
	f.notifications.WithRenames(renames).WithTidyRemovals(removals)
	for _, settings := range []app.NotificationSettings{
		{Name: "salon", Provider: "live", Enabled: true},
		{Name: "phone", Provider: "recorder", Enabled: true, Secrets: map[string]string{"token": "t0ken"}},
	} {
		if _, err := f.notifications.Add(ctx, settings); err != nil {
			t.Fatal(err)
		}
	}
	film := heldFilm(t, f.db, 603, core.MediaFile{RootFolderID: 1, Path: "The Matrix (1999)/The Matrix.mkv", Size: 1})

	// A rename and a removal at once are two messages, each followed.
	started := *f.clock
	removals.summary = core.LibraryTidySummary{StartedAt: started, Running: true, Done: 2, Total: 21, Deleted: 2, Replaced: 2, BytesFreed: 3 << 30}
	removals.running = true
	renames.summary = core.LibraryRenameSummary{StartedAt: started, Running: true, Done: 1, Total: 4, Renamed: 1, Movies: 1}
	renames.running = true
	f.deliver(ctx, t)
	if len(service.shown) != 2 {
		t.Fatalf("shown = %+v, want the rename and the removal", service.shown)
	}
	renames.running = false
	removals.summary.Done, removals.summary.Deleted = 10, 10
	*f.clock = f.clock.Add(15 * time.Second)
	f.deliver(ctx, t)
	removal := ""
	for ref, message := range service.shown {
		if message.Event == core.EventLibraryTidied {
			removal = ref
		}
	}
	if len(service.shown) != 2 || service.shown[removal].Headline != "Ménage de la bibliothèque · 47 %" {
		t.Fatalf("shown = %+v, want the removal at 47 %%", service.shown)
	}

	// The files it replaces are not told a person, its end is: by the
	// message that followed it.
	f.note(ctx, t, core.Event{MediaID: film.ID, Kind: core.EventImported, Message: "The Matrix (1999)/The Matrix.mkv", Bulk: true})
	f.note(ctx, t, core.Event{MediaID: film.ID, Kind: core.EventRenamed, Message: "The Matrix (1999)/The Matrix.mkv", Bulk: true})
	removals.running = false
	*f.clock = f.clock.Add(time.Minute)
	f.note(ctx, t, core.Event{Kind: core.EventLibraryTidied, Message: "21 items", LibraryTidy: &core.LibraryTidySummary{
		StartedAt: started, Done: 21, Total: 21, Deleted: 21, Replaced: 21, BytesFreed: 30 << 30, Elapsed: 11 * time.Minute,
		Titles: []string{"Game of Thrones"},
	}})
	f.deliver(ctx, t)
	end := service.shown[removal]
	if len(service.shown) != 2 || end.Headline != "Ménage terminé" || end.Body != "21 éléments supprimés, 30 Go libérés" ||
		!containsField(end.Fields, "Remplacés", "21 (Game of Thrones)") || !containsField(end.Fields, "Temps mis", "11 min 00 s") {
		t.Fatalf("shown = %+v, want the summary in the message of the removal", service.shown)
	}
	if len(push.messages) != 1 || push.messages[0].Headline != "Ménage terminé" {
		t.Fatalf("pushed = %+v, want the summary only", push.messages)
	}
}

func TestTheFilesOfARemovalOfTidyFindingsStillReachAMachine(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newNotifications(t, &recorderNotifier{})
	film := heldFilm(t, f.db, 603, core.MediaFile{RootFolderID: 1, Path: "The Matrix (1999)/The Matrix.mkv", Size: 1})
	hook := f.add(t)
	f.note(ctx, t, core.Event{MediaID: film.ID, Kind: core.EventImported, Message: "The Matrix (1999)/The Matrix.mkv", Bulk: true})
	f.note(ctx, t, core.Event{Kind: core.EventLibraryTidied, Message: "1 items", LibraryTidy: &core.LibraryTidySummary{Deleted: 1, Done: 1, Total: 1}})
	if err := f.webhooks.DeliverJob(ctx, ""); err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, delivered := range f.receiver.deliveries {
		got = append(got, delivered.headers["X-Sorraa-Event"])
	}
	if !slices.Equal(got, []string{"imported"}) {
		t.Fatalf("webhook %d was given %v, want the file imported only", hook.ID, got)
	}
}

// existingWatch is an import of existing folders as far as a test has it.
type existingWatch struct {
	summary core.ExistingImportSummary
	running bool
}

func (w *existingWatch) LiveExistingImport() (core.ExistingImportSummary, bool) {
	return w.summary, w.running
}

func TestAnImportOfExistingFoldersIsOneMessageThatFollowsItToItsEnd(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	service := &channel{shown: map[string]core.NotificationMessage{}}
	push := &recorderNotifier{}
	f := newNotifications(t, service, push)
	imports := &existingWatch{}
	f.notifications.WithExistingImports(imports)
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
	imports.summary = core.ExistingImportSummary{StartedAt: started, Running: true, Titles: 1, Files: 30}
	imports.running = true
	f.deliver(ctx, t)
	imports.summary.Titles, imports.summary.Files = 2, 88
	*f.clock = f.clock.Add(15 * time.Second)
	f.deliver(ctx, t)
	if len(service.shown) != 1 {
		t.Fatalf("shown = %+v, want one message for the import", service.shown)
	}
	ref := ""
	for key := range service.shown {
		ref = key
	}
	if service.shown[ref].Progress != "2 titres · 88 fichiers jusqu’ici" {
		t.Fatalf("shown = %+v, want the message changed as folders follow", service.shown[ref])
	}

	// Its files are not told a person, its end is: by the message that
	// followed it.
	f.note(ctx, t, core.Event{MediaID: film.ID, Kind: core.EventImported, Message: "The Matrix (1999)/The Matrix.mkv", Bulk: true})
	imports.running = false
	f.note(ctx, t, core.Event{Kind: core.EventExistingImported, Message: "88 files", ExistingImport: &core.ExistingImportSummary{
		StartedAt: started, Titles: 2, Files: 88, Elapsed: 2 * time.Minute, Named: []core.NamedCount{{Name: "L'Attaque des Titans", Count: 88}},
	}})
	f.deliver(ctx, t)
	end := service.shown[ref]
	if len(service.shown) != 1 || end.Headline != "Import de l’existant terminé" || end.Body != "88 fichiers ajoutés à 2 titres" ||
		!containsField(end.Fields, "Titres", "2 (L'Attaque des Titans : 88, +1)") {
		t.Fatalf("shown = %+v, want the summary in the message of the import", service.shown)
	}
	if len(push.messages) != 1 || push.messages[0].Headline != "Import de l’existant terminé" {
		t.Fatalf("pushed = %+v, want the summary only", push.messages)
	}
}
