package app_test

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
	"github.com/Tsuky44/sorraa/internal/fileops"
)

// gatedTrash puts nothing in the trash: it says when an item begins, waits
// for release, and fails the paths it is told to. The paths of copies are
// copied, as on a disk with no room to move them, of the size given.
type gatedTrash struct {
	entered chan string
	release chan struct{}
	fail    map[string]bool
	copies  map[string]int64
}

func (g *gatedTrash) TrashWatched(_ context.Context, _, relative string, watch core.CopyWatch) (string, error) {
	size, copied := g.copies[relative]
	if copied && watch != nil {
		watch(core.CopyProgress{Size: size})
	}
	select {
	case g.entered <- relative:
	default:
	}
	<-g.release
	if g.fail[relative] {
		return "", errors.New("disk refused")
	}
	if copied && watch != nil {
		watch(core.CopyProgress{Written: size, Size: size, Flushing: true})
	}

	return relative, nil
}

func (g *gatedTrash) Delete(ctx context.Context, root, relative string) error {
	_, err := g.TrashWatched(ctx, root, relative, nil)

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

func TestARemovalRunShowsAFileCopiedToTheTrashAndTheTimeOfEachItem(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	db := openAppTestDB(t)
	root, err := db.CreateRootFolder(ctx, core.RootFolder{Path: t.TempDir(), DefaultFor: []core.MediaKind{core.MediaKindMovie}})
	if err != nil {
		t.Fatal(err)
	}
	gate := &gatedTrash{entered: make(chan string, 1), release: make(chan struct{}), copies: map[string]int64{"full.mkv": 1400}}
	var mu sync.Mutex
	now := time.Date(2026, 12, 16, 22, 19, 0, 0, time.UTC)
	clock := func() time.Time { mu.Lock(); defer mu.Unlock(); return now }
	pass := func(d time.Duration) { mu.Lock(); defer mu.Unlock(); now = now.Add(d) }
	tidy := app.NewLibraryTidy(db, db, fileops.Dirs{}, gate, clock, nil).WithLifetime(ctx)
	items := []app.TidyDeleteItem{{RootFolderID: root.ID, Path: "full.mkv"}, {RootFolderID: root.ID, Path: "room.mkv"}}

	if _, err := tidy.StartDeletion(ctx, app.TidyDeleteRequest{Items: items}); err != nil {
		t.Fatal(err)
	}
	waitRename(t, gate.entered)
	pass(18 * time.Second)
	copying, _ := tidy.LatestDeletion()
	if copying.Copy == nil || *copying.Copy != (core.CopyProgress{Size: 1400}) || copying.CurrentElapsed != 18*time.Second {
		t.Fatalf("copying = %+v, copy %+v; want full.mkv copied for 18 s", copying, copying.Copy)
	}

	gate.release <- struct{}{}
	waitRename(t, gate.entered)
	moving, _ := tidy.LatestDeletion()
	if moving.Copy != nil || moving.Copied != 1 {
		t.Errorf("moving = %+v, want room.mkv moved, not copied, and one file copied so far", moving)
	}
	if first := moving.Recent[0]; !first.Copied || first.Elapsed != 18*time.Second {
		t.Errorf("full.mkv = %+v, want copied in 18 s", first)
	}

	pass(time.Second)
	gate.release <- struct{}{}
	tidy.Wait()
	done, _ := tidy.LatestDeletion()
	if done.Copied != 1 || done.Copy != nil || done.Recent[0].Copied || done.Recent[0].Elapsed != time.Second {
		t.Errorf("done = %+v, want room.mkv moved in 1 s and one file copied in all", done)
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
