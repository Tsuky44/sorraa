package app_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
	"github.com/Tsuky44/sorraa/internal/fileops"
)

// gatedTrash puts nothing in the trash: it says when an item begins, waits
// for release, and fails the paths it is told to.
type gatedTrash struct {
	entered chan string
	release chan struct{}
	fail    map[string]bool
}

func (g *gatedTrash) Trash(_ context.Context, _, relative string) (string, error) {
	select {
	case g.entered <- relative:
	default:
	}
	<-g.release
	if g.fail[relative] {
		return "", errors.New("disk refused")
	}

	return relative, nil
}

func (g *gatedTrash) Delete(ctx context.Context, root, relative string) error {
	_, err := g.Trash(ctx, root, relative)

	return err
}

func (g *gatedTrash) DeleteDir(ctx context.Context, root, relative string) error {
	return g.Delete(ctx, root, relative)
}

func (g *gatedTrash) PruneEmptyDirs(context.Context, string, string) error { return nil }

func TestARemovalRunShowsItsItemsAndStopsAfterTheOneBegun(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	db := openAppTestDB(t)
	root, err := db.CreateRootFolder(ctx, core.RootFolder{Path: t.TempDir(), DefaultFor: []core.MediaKind{core.MediaKindMovie}})
	if err != nil {
		t.Fatal(err)
	}
	gate := &gatedTrash{entered: make(chan string, 1), release: make(chan struct{}), fail: map[string]bool{"b.mkv": true}}
	start := time.Date(2026, 12, 16, 20, 0, 0, 0, time.UTC)
	tidy := app.NewLibraryTidy(db, db, fileops.Dirs{}, gate, func() time.Time { return start }, nil).WithLifetime(ctx)
	items := []app.TidyDeleteItem{{RootFolderID: root.ID, Path: "a.mkv"}, {RootFolderID: root.ID, Path: "b.mkv"}, {RootFolderID: root.ID, Path: "c.mkv"}}

	if _, ok := tidy.LatestDeletion(); ok {
		t.Fatal("LatestDeletion before any run = found, want none")
	}
	started, err := tidy.StartDeletion(ctx, app.TidyDeleteRequest{Items: items})
	if err != nil {
		t.Fatal(err)
	}
	if started.ID != 1 || started.Status != app.TidyDeletionRunning || started.Total != 3 {
		t.Fatalf("started = %+v, want run 1 running over 3 items", started)
	}
	if first := waitRename(t, gate.entered); first != "a.mkv" {
		t.Fatalf("first item = %q, want a.mkv", first)
	}
	running, _ := tidy.LatestDeletion()
	if running.Current == nil || running.Current.Path != "a.mkv" || running.Done != 0 {
		t.Errorf("running = %+v, want a.mkv being removed", running)
	}
	if _, ok := tidy.LiveTidy(); ok {
		t.Error("LiveTidy before an item is done = found, want none: there is nothing to tell yet")
	}
	if _, err := tidy.StartDeletion(ctx, app.TidyDeleteRequest{Items: items}); !errors.Is(err, core.ErrTidyDeletionRunning) {
		t.Errorf("StartDeletion while one runs error = %v, want deletion running", err)
	}
	if _, err := tidy.StopDeletion(9); !errors.Is(err, core.ErrTidyDeletionNotFound) {
		t.Errorf("StopDeletion(9) error = %v, want not found", err)
	}
	stopping, err := tidy.StopDeletion(started.ID)
	if err != nil || !stopping.Stopping {
		t.Fatalf("StopDeletion = %+v, %v, want the run stopping", stopping, err)
	}
	close(gate.release)
	tidy.Wait()

	stopped, _ := tidy.LatestDeletion()
	if stopped.Status != app.TidyDeletionStopped || stopped.Stopping || stopped.Done != 1 || stopped.Deleted != 1 || stopped.Current != nil {
		t.Fatalf("stopped = %+v, want stopped after a.mkv", stopped)
	}
	if stopped.Report == nil || stopped.Report.Deleted != 1 || len(stopped.Recent) != 1 || stopped.Recent[0].Item.Path != "a.mkv" {
		t.Errorf("stopped = %+v, want a report and a.mkv as the one removed", stopped)
	}

	if _, err := tidy.StartDeletion(ctx, app.TidyDeleteRequest{Items: items[1:]}); err != nil {
		t.Fatal(err)
	}
	tidy.Wait()
	done, _ := tidy.LatestDeletion()
	if done.ID != 2 || done.Status != app.TidyDeletionDone || done.Deleted != 1 || done.Failed != 1 || len(done.Report.Failed) != 1 {
		t.Fatalf("done = %+v, want run 2 done, c.mkv removed and b.mkv failed", done)
	}
	if done.Recent[0].Item.Path != "c.mkv" || done.Recent[1].Error == "" {
		t.Errorf("recent = %+v, want c.mkv first and the failure of b.mkv", done.Recent)
	}
	if !slices.Equal(done.Failures, []string{"b.mkv"}) {
		t.Errorf("failures = %v, want b.mkv named", done.Failures)
	}
}

func TestARemovalRunSaysTheTimeItStillNeeds(t *testing.T) {
	t.Parallel()
	running := app.TidyDeletion{Status: app.TidyDeletionRunning, Done: 2, Total: 21, Elapsed: 66 * time.Second}.Summary()
	if !running.Running || running.Left != 19*33*time.Second {
		t.Errorf("summary = %+v, want 33 s for each of the 19 items left", running)
	}
	if ended := (app.TidyDeletion{Status: app.TidyDeletionStopped, Done: 2, Total: 21}).Summary(); ended.Left != 0 || !ended.Stopped {
		t.Errorf("summary of a stopped run = %+v, want stopped, nothing left", ended)
	}
}
