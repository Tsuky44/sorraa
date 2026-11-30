package app_test

import (
	"context"
	"io"
	"log/slog"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
	"github.com/Tsuky44/sorraa/internal/store"
)

// importsUnderWay is an importer that says which grabs it is importing.
type importsUnderWay []int64

func (i importsUnderWay) Importing() []int64 { return i }

func (i importsUnderWay) ImportRun(id int64) (core.ImportRun, bool) {
	return core.ImportRun{}, slices.Contains(i, id)
}

// stagesFixture is a store with a film and grabs of it, and the grab use
// cases on it.
type stagesFixture struct {
	db      *store.Store
	media   core.Media
	clients *fakeClients
	now     *clock
}

func newStagesFixture(t *testing.T) stagesFixture {
	t.Helper()
	ctx := context.Background()

	db, err := store.Open(ctx, filepath.Join(t.TempDir(), "sorraa.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("close store: %v", err)
		}
	})
	noon := time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC)
	film, err := core.NewMedia(core.TitleMetadata{Kind: core.MediaKindMovie, TMDBID: 603, Title: "The Matrix"}, noon)
	if err != nil {
		t.Fatal(err)
	}
	media, err := db.CreateMedia(ctx, film)
	if err != nil {
		t.Fatal(err)
	}

	return stagesFixture{
		db: db, media: media, now: &clock{at: noon},
		clients: &fakeClients{clients: map[int64]core.DownloadClient{1: {ID: 1, Name: "qBit"}}, states: map[string]core.DownloadState{}},
	}
}

func (f stagesFixture) grab(t *testing.T, name, hash string, status core.GrabStatus) core.Grab {
	t.Helper()

	grab, err := f.db.CreateGrab(context.Background(), core.Grab{
		MediaID: f.media.ID, VersionID: f.media.Versions[0].ID, IndexerID: 1, Indexer: "Tracker", DownloadClientID: 1, DownloadClient: "qBit",
		ReleaseName: name, Protocol: core.DownloadTorrent, DownloadID: hash, Status: core.GrabSent, GrabbedAt: f.now.at,
	})
	if err != nil {
		t.Fatal(err)
	}
	if status != core.GrabSent {
		grab.Status, grab.UpdatedAt = status, f.now.at
		if err := f.db.UpdateGrabState(context.Background(), grab); err != nil {
			t.Fatal(err)
		}
	}

	return grab
}

func (f stagesFixture) grabs(imports app.ImportWatch) *app.Grabs {
	grabs := app.NewGrabs(&fakeFinder{}, nil, f.clients, f.db, f.db, storedLibrary{f.db}, f.now.now, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if imports != nil {
		grabs.WithImports(imports)
	}

	return grabs
}

func TestAGrabLookedAtIsFollowedAtEveryPass(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newStagesFixture(t)
	stalled := f.grab(t, "Stuck", "bbbb", core.GrabStalled)
	f.clients.states["bbbb"] = core.DownloadState{ID: "bbbb", Status: core.GrabStalled, Progress: 0.1}
	grabs := f.grabs(nil)

	pass := func(d time.Duration) bool {
		t.Helper()

		f.now.at = f.now.at.Add(d)
		f.clients.asked = nil
		if err := grabs.Track(ctx); err != nil {
			t.Fatalf("Track() error = %v", err)
		}

		return len(f.clients.asked) > 0
	}

	// Stalled, it is asked about every 2 minutes; the next time is said.
	if pass(app.TrackInterval) {
		t.Error("a stalled grab heard 5 s ago was asked about again")
	}
	_, next, err := grabs.Get(ctx, stalled.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	if want := stalled.UpdatedAt.Add(core.FollowIdle); !next.CheckAt.Equal(want) {
		t.Errorf("Get().CheckAt = %s, want %s", next.CheckAt, want)
	}

	// Looked at, it is asked about at each pass, for a minute.
	_, next, err = grabs.Get(ctx, stalled.ID, true)
	if err != nil {
		t.Fatal(err)
	}
	if want := stalled.UpdatedAt.Add(app.TrackInterval); !next.CheckAt.Equal(want) {
		t.Errorf("Get(watch).CheckAt = %s, want the next pass, %s", next.CheckAt, want)
	}
	for i := range 2 {
		if !pass(app.TrackInterval) {
			t.Errorf("pass %d: a watched grab was not asked about", i+1)
		}
	}
	if pass(app.WatchFor) {
		t.Error("a grab no longer watched was asked about before its pace")
	}
}

func TestADownloadedGrabSaysWhereItsImportStands(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newStagesFixture(t)
	running := f.grab(t, "Running", "aaaa", core.GrabCompleted)
	waiting := f.grab(t, "Waiting", "bbbb", core.GrabCompleted)
	retrying := f.grab(t, "Retrying", "cccc", core.GrabCompleted)
	forgotten := f.grab(t, "Forgotten", "dddd", core.GrabCompleted)
	downloading := f.grab(t, "Downloading", "eeee", core.GrabDownloading)

	for _, grab := range []core.Grab{running, waiting, retrying} {
		if err := f.db.EnqueueJob(ctx, app.JobImportGrab, strconv.FormatInt(grab.ID, 10), f.now.at); err != nil {
			t.Fatal(err)
		}
	}
	// Each job is taken from the queue once: the one of retrying stops on an
	// error, the others are leased as a run leases them.
	for range 3 {
		due, err := f.db.NextDueJob(ctx, f.now.at)
		if err != nil {
			t.Fatal(err)
		}
		if due.Key == strconv.FormatInt(retrying.ID, 10) {
			if err := f.db.RescheduleJob(ctx, due.ID, f.now.at.Add(time.Minute), 1, "database is locked"); err != nil {
				t.Fatal(err)
			}

			continue
		}
		if err := f.db.RescheduleJob(ctx, due.ID, f.now.at.Add(5*time.Minute), 0, ""); err != nil {
			t.Fatal(err)
		}
	}

	page, err := f.grabs(importsUnderWay{running.ID}).List(ctx, app.GrabQuery{Tab: core.ActivityQueue})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		grab core.Grab
		want *app.ImportJob
	}{
		{name: "the importer is on it", grab: running, want: &app.ImportJob{State: app.ImportRunning}},
		{name: "its job waits for a place", grab: waiting, want: &app.ImportJob{State: app.ImportWaiting}},
		{
			name: "its job stopped on an error", grab: retrying,
			want: &app.ImportJob{State: app.ImportRetrying, Attempts: 1, NextTryAt: f.now.at.Add(time.Minute), LastError: "database is locked"},
		},
		{name: "no job: nothing will import it", grab: forgotten, want: nil},
		{name: "not downloaded yet", grab: downloading, want: nil},
	} {
		got := page.Next[tc.grab.ID].Import
		if (got == nil) != (tc.want == nil) || (got != nil && *got != *tc.want) {
			t.Errorf("%s: Import = %+v, want %+v", tc.name, got, tc.want)
		}
	}
	if want := (app.ImportLoad{Running: 1, Waiting: 1, AtOnce: app.ImportsAtOnce}); page.Imports != want {
		t.Errorf("Imports = %+v, want %+v", page.Imports, want)
	}
	if next := page.Next[downloading.ID]; next.CheckAt.IsZero() {
		t.Error("a grab under way does not say when its client is next asked about it")
	}
	if ids := page.Items; !slices.ContainsFunc(ids, func(grab core.Grab) bool { return grab.ID == forgotten.ID }) {
		t.Errorf("the queue = %v, want the downloaded grabs in it", ids)
	}
}
