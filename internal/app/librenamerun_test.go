package app_test

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
	"github.com/Tsuky44/sorraa/internal/fileops"
	"github.com/Tsuky44/sorraa/internal/store"
)

// sourceDisk says that only the files it was given exist.
type sourceDisk map[string]bool

func (d sourceDisk) Exists(path string) (bool, error) { return d[path], nil }

// gatedDisk is a sourceDisk that says when it is first asked, and waits
// for release before answering.
type gatedDisk struct {
	sourceDisk
	entered chan string
	release chan struct{}
}

func (d gatedDisk) Exists(path string) (bool, error) {
	select {
	case d.entered <- path:
	default:
	}
	<-d.release

	return d.sourceDisk.Exists(path)
}

// gatedRenamer renames nothing on disk: it says when a rename begins, waits
// for release, and fails the files it is told to. A rename whose context
// is done once released fails as a context would make it.
type gatedRenamer struct {
	entered chan string
	release chan struct{}
	fail    map[string]bool
}

func (g *gatedRenamer) Rename(ctx context.Context, _, from, _ string) error {
	select {
	case g.entered <- from:
	default:
	}
	<-g.release
	if err := ctx.Err(); err != nil {
		return err
	}
	if g.fail[from] {
		return errors.New("disk refused")
	}

	return nil
}

func (g *gatedRenamer) PruneEmptyDirs(context.Context, string, string) error { return nil }

// RenameFolder moves no folder: the files go one by one.
func (g *gatedRenamer) RenameFolder(context.Context, string, string, string) error {
	return errors.New("no folder renamed")
}

// seedRenames adds one film per title under a name the templates change,
// and returns the disk that holds them and their paths, in the order added.
func seedRenames(t *testing.T, db *store.Store, titles []string) (sourceDisk, []string) {
	t.Helper()
	ctx := context.Background()
	rootDir := t.TempDir()
	root, err := db.CreateRootFolder(ctx, core.RootFolder{Path: rootDir, DefaultFor: []core.MediaKind{core.MediaKindMovie}})
	if err != nil {
		t.Fatal(err)
	}
	importer := app.NewImporter(db, db, db, db, db, fileops.New(db, time.Now), time.Now, discardLogger())
	if _, err := importer.SetSettings(ctx, app.ImportSettings{Mode: core.ImportCopy, Naming: core.NamingTemplates{
		MovieFile: "{title} ({year})", SeriesFolder: "{title}", SeasonFolder: "Season {season:00}", SpecialsFolder: "Specials",
		EpisodeFile: "{title} - S{season:00}E{episode:00}",
	}}); err != nil {
		t.Fatal(err)
	}

	disk := sourceDisk{}
	paths := make([]string, 0, len(titles))
	for i, title := range titles {
		media, err := core.NewMedia(core.TitleMetadata{
			Kind: core.MediaKindMovie, TMDBID: int64(1000 + i), Title: title,
			ReleaseDate: time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC),
		}, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		media.Versions[0].RootFolderID = root.ID
		if media, err = db.CreateMedia(ctx, media); err != nil {
			t.Fatal(err)
		}
		old := fmt.Sprintf("old-%03d.mkv", i)
		if _, err := db.SaveMediaFile(ctx, core.MediaFile{
			MediaID: media.ID, UnitID: media.Units[0].ID, VersionID: media.Versions[0].ID,
			RootFolderID: root.ID, Path: old, Size: 100, Quality: core.QualityBluray1080p, ImportedAt: time.Now(),
		}); err != nil {
			t.Fatal(err)
		}
		disk[filepath.Join(rootDir, old)] = true
		paths = append(paths, old)
	}

	return disk, paths
}

func waitRename(t *testing.T, entered <-chan string) string {
	t.Helper()
	select {
	case from := <-entered:
		return from
	case <-time.After(10 * time.Second):
		t.Fatal("no file began to be renamed")

		return ""
	}
}

func TestRenameRunShowsTheFileBeingRenamedAndThoseDone(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	db := openAppTestDB(t)
	disk, paths := seedRenames(t, db, []string{"Alpha", "Beta"})
	start := time.Date(2026, 12, 16, 20, 0, 0, 0, time.UTC)
	gate := &gatedRenamer{entered: make(chan string, 1), release: make(chan struct{})}
	renamer := app.NewLibraryRenamer(db, disk, gate, nil, discardLogger()).WithLifetime(ctx, func() time.Time { return start })

	if _, ok := renamer.LatestRun(); ok {
		t.Fatal("LatestRun before any run = found, want none")
	}
	if _, err := renamer.StartRun(ctx, app.RenameRequest{Kind: "anime"}); !errors.Is(err, core.ErrInvalid) {
		t.Errorf("StartRun(unknown kind) error = %v, want invalid", err)
	}
	if _, err := renamer.StartRun(ctx, app.RenameRequest{MediaID: 999}); !errors.Is(err, core.ErrMediaNotFound) {
		t.Errorf("StartRun(unknown media) error = %v, want media not found", err)
	}

	started, err := renamer.StartRun(ctx, app.RenameRequest{Apply: true})
	if err != nil {
		t.Fatal(err)
	}
	if started.Status != app.RenameRunRunning || started.ID != 1 || !started.Apply {
		t.Fatalf("started run = %+v, want run 1, running, applying", started)
	}

	first := waitRename(t, gate.entered)
	running, _ := renamer.LatestRun()
	if running.Step != app.RenameStepRename || running.Total != 2 || running.Done != 0 {
		t.Errorf("run while renaming = step %s %d/%d, want rename 0/2", running.Step, running.Done, running.Total)
	}
	if running.Current == nil || running.Current.From != first || running.Current.To == "" {
		t.Errorf("current = %+v, want the file being renamed, %q", running.Current, first)
	}
	if _, err := renamer.StartRun(ctx, app.RenameRequest{}); !errors.Is(err, core.ErrRenameRunning) {
		t.Errorf("StartRun while one runs error = %v, want rename running", err)
	}

	close(gate.release)
	renamer.Wait()
	done, _ := renamer.LatestRun()
	if done.Status != app.RenameRunDone || done.Done != 2 || done.Renamed != 2 || done.Failed != 0 || done.Current != nil {
		t.Fatalf("ended run = %+v, want done, 2 renamed, none current", done)
	}
	if done.EndedAt.IsZero() || done.Report == nil || done.Report.Renamed != 2 {
		t.Errorf("ended run = %+v, want an end and a report of 2 renamed", done)
	}
	if len(done.Recent) != 2 || done.Recent[0].From == first || done.Recent[1].From != first || done.Recent[0].Status != app.RenameRenamed {
		t.Errorf("recent = %+v, want both files renamed, the latest first", done.Recent)
	}
	for _, path := range paths {
		if !slicesHasFrom(done.Recent, path) {
			t.Errorf("recent lacks %q", path)
		}
	}

	preview, err := renamer.StartRun(ctx, app.RenameRequest{})
	if err != nil {
		t.Fatal(err)
	}
	renamer.Wait()
	checked, _ := renamer.LatestRun()
	if preview.ID != 2 || checked.Status != app.RenameRunDone || checked.Step != app.RenameStepCheck || checked.Report.Applied {
		t.Errorf("preview run = %+v, want run 2 done after the check, nothing applied", checked)
	}
	if checked.Report.Unchanged != 2 || checked.Report.Ready != 0 {
		t.Errorf("preview after renaming = %d unchanged, %d ready, want 2 and 0", checked.Report.Unchanged, checked.Report.Ready)
	}
}

func TestRenameRunKeepsTheLastHundredFilesAndTheirFailures(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	db := openAppTestDB(t)
	titles := make([]string, 101)
	for i := range titles {
		titles[i] = fmt.Sprintf("Film %03d", i)
	}
	disk, paths := seedRenames(t, db, titles)
	gate := &gatedRenamer{entered: make(chan string, 1), release: make(chan struct{}), fail: map[string]bool{paths[100]: true}}
	close(gate.release)
	renamer := app.NewLibraryRenamer(db, disk, gate, nil, discardLogger()).WithLifetime(ctx, time.Now)

	if _, err := renamer.StartRun(ctx, app.RenameRequest{Apply: true}); err != nil {
		t.Fatal(err)
	}
	renamer.Wait()
	run, _ := renamer.LatestRun()
	if run.Status != app.RenameRunDone || run.Done != 101 || run.Total != 101 || run.Renamed != 100 || run.Failed != 1 {
		t.Fatalf("run = %s %d/%d, %d renamed, %d failed; want done 101/101, 100 renamed, 1 failed",
			run.Status, run.Done, run.Total, run.Renamed, run.Failed)
	}
	if len(run.Recent) != 100 {
		t.Fatalf("recent = %d files, want the last 100", len(run.Recent))
	}
	last := run.Recent[0]
	if last.From != paths[100] || last.Status != app.RenameFailed || last.Reason == "" {
		t.Errorf("latest = %+v, want the last file, failed with its reason", last)
	}
	if slicesHasFrom(run.Recent, paths[0]) {
		t.Errorf("recent still holds the first file renamed, %q", paths[0])
	}
}

func slicesHasFrom(items []app.RenameItem, from string) bool {
	for _, item := range items {
		if item.From == from {
			return true
		}
	}

	return false
}

func TestRenameRunStopsAfterTheFileBeingRenamed(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	db := openAppTestDB(t)
	disk, paths := seedRenames(t, db, []string{"Alpha", "Beta", "Gamma"})
	gate := &gatedRenamer{entered: make(chan string, 1), release: make(chan struct{})}
	renamer := app.NewLibraryRenamer(db, disk, gate, nil, discardLogger()).WithLifetime(ctx, time.Now)

	started, err := renamer.StartRun(ctx, app.RenameRequest{Apply: true})
	if err != nil {
		t.Fatal(err)
	}
	first := waitRename(t, gate.entered)
	if _, err := renamer.StopRun(started.ID + 1); !errors.Is(err, core.ErrRenameRunNotFound) {
		t.Errorf("StopRun(another run) error = %v, want rename run not found", err)
	}
	stopping, err := renamer.StopRun(started.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stopping.Status != app.RenameRunRunning || !stopping.Stopping {
		t.Errorf("run asked to stop = %s, stopping %v; want running and stopping", stopping.Status, stopping.Stopping)
	}

	close(gate.release)
	renamer.Wait()
	stopped, _ := renamer.LatestRun()
	if stopped.Status != app.RenameRunStopped || stopped.Stopping || stopped.Renamed != 1 || stopped.Done != 1 || stopped.Total != 3 {
		t.Fatalf("stopped run = %s, stopping %v, %d/%d, %d renamed; want stopped, 1/3, the file begun renamed",
			stopped.Status, stopped.Stopping, stopped.Done, stopped.Total, stopped.Renamed)
	}
	if stopped.Report == nil || stopped.Report.Renamed != 1 {
		t.Fatalf("report = %+v, want one file renamed", stopped.Report)
	}
	statuses := map[string]app.RenameStatus{}
	for _, item := range stopped.Report.Items {
		statuses[item.From] = item.Status
	}
	for _, path := range paths {
		want := app.RenameReady
		if path == first {
			want = app.RenameRenamed
		}
		if statuses[path] != want {
			t.Errorf("status of %q = %q, want %q", path, statuses[path], want)
		}
	}
	// The file begun was recorded in the library as on the disk.
	media, err := db.ListMedia(ctx, core.MediaKindMovie, "", 0, 10)
	if err != nil {
		t.Fatal(err)
	}
	moved := 0
	for _, m := range media {
		for _, file := range m.Files {
			if !slices.Contains(paths, file.Path) {
				moved++
			}
		}
	}
	if moved != 1 {
		t.Errorf("files moved in the library = %d, want the one renamed", moved)
	}

	again, err := renamer.StopRun(started.ID)
	if err != nil || again.Status != app.RenameRunStopped {
		t.Errorf("StopRun of a stopped run = %s, %v; want it as it is", again.Status, err)
	}
}

func TestRenameRunStoppedWhileReadingHasNoReport(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	db := openAppTestDB(t)
	disk, _ := seedRenames(t, db, []string{"Alpha", "Beta"})
	gate := gatedDisk{sourceDisk: disk, entered: make(chan string, 1), release: make(chan struct{})}
	renamer := app.NewLibraryRenamer(db, gate, &gatedRenamer{release: make(chan struct{})}, nil, discardLogger()).
		WithLifetime(ctx, time.Now)

	started, err := renamer.StartRun(ctx, app.RenameRequest{Apply: true})
	if err != nil {
		t.Fatal(err)
	}
	waitRename(t, gate.entered)
	if _, err := renamer.StopRun(started.ID); err != nil {
		t.Fatal(err)
	}
	close(gate.release)
	renamer.Wait()
	run, _ := renamer.LatestRun()
	if run.Status != app.RenameRunStopped || run.Step != app.RenameStepLibrary || run.Report != nil || run.Renamed != 0 || run.Error != "" {
		t.Errorf("run stopped while reading = %s at %s, report %v, %d renamed, error %q; want stopped at library, no report, nothing renamed",
			run.Status, run.Step, run.Report, run.Renamed, run.Error)
	}
}

func TestARenameOfTheLibraryIsToldByItsSummary(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	db := openAppTestDB(t)
	disk, paths := seedRenames(t, db, []string{"Alpha", "Beta", "Gamma"})
	start := time.Date(2026, 12, 16, 20, 0, 0, 0, time.UTC)
	clock := func() time.Time { return start }
	gate := &gatedRenamer{entered: make(chan string, 1), release: make(chan struct{}), fail: map[string]bool{paths[2]: true}}
	renamer := app.NewLibraryRenamer(db, disk, gate, nil, discardLogger()).WithEvents(db, clock).WithLifetime(ctx, clock)

	if _, err := renamer.StartRun(ctx, app.RenameRequest{Apply: true}); err != nil {
		t.Fatal(err)
	}
	waitRename(t, gate.entered)
	if _, ok := renamer.LiveRename(); ok {
		t.Error("LiveRename before a file is done = found, want none: there is nothing to tell yet")
	}
	close(gate.release)
	renamer.Wait()

	events, err := db.EventsAfter(ctx, 0, 10)
	if err != nil {
		t.Fatal(err)
	}
	var bulk int
	var summary *core.LibraryRenameSummary
	for _, event := range events {
		switch event.Kind {
		case core.EventRenamed:
			if !event.Bulk {
				t.Errorf("renamed event = %+v, want it marked as part of the rename of the library", event.Event)
			}
			bulk++
		case core.EventLibraryRenamed:
			summary = event.LibraryRename
		}
	}
	if bulk != 2 || summary == nil {
		t.Fatalf("events = %+v, want 2 titles renamed and the summary", events)
	}
	if summary.Renamed != 2 || summary.Failed != 1 || summary.Movies != 2 || summary.Series != 0 || summary.Total != 3 ||
		len(summary.Failures) != 1 || summary.Stopped || !summary.StartedAt.Equal(start) {
		t.Errorf("summary = %+v, want 2 films renamed, 1 failed, of 3", summary)
	}
	if _, ok := renamer.LiveRename(); ok {
		t.Error("LiveRename once over = found, want none")
	}
}
