package app_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
	"github.com/Tsuky44/sorraa/internal/store"
)

type stuckFixture struct {
	db      *store.Store
	grabs   *app.Grabs
	finder  *fakeFinder
	clients *fakeClients
	clock   *clock
	media   core.Media
	good    app.FoundRelease
}

// newStuckFixture holds a film, the release first in its search, under way
// with a grab stalled since noon, and a lesser release after it.
func newStuckFixture(t *testing.T) *stuckFixture {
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
	noon := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	film, err := core.NewMedia(core.TitleMetadata{Kind: core.MediaKindMovie, TMDBID: 603, Title: "The Matrix"}, noon)
	if err != nil {
		t.Fatal(err)
	}
	media, err := db.CreateMedia(ctx, film)
	if err != nil {
		t.Fatal(err)
	}
	f := &stuckFixture{db: db, media: media, clock: &clock{at: noon}}
	f.stall(t, "The.Matrix.1999.2160p-DEAD", "dddd", noon)

	release := func(name, hash string) app.FoundRelease {
		return app.FoundRelease{
			ID: name, MediaID: media.ID, MediaKind: core.MediaKindMovie, UnitID: media.Units[0].ID, VersionID: media.Versions[0].ID, Indexer: "Tracker",
			Release:  core.Release{IndexerID: 1, Protocol: core.DownloadTorrent, Name: name, DownloadURL: "magnet:?xt=urn:btih:" + hash},
			Decision: core.Decision{Accepted: true},
		}
	}
	f.good = release("The.Matrix.1999.1080p-GOOD", "0123456789abcdef0123456789abcdef01234567")
	f.finder = &fakeFinder{search: app.ReleaseSearch{Releases: []app.FoundRelease{release("The.Matrix.1999.2160p-DEAD", "dddd"), f.good}}}
	f.clients = &fakeClients{
		clients: map[int64]core.DownloadClient{1: {ID: 1, Name: "qBit", MovieCategory: "films"}},
		states:  map[string]core.DownloadState{"dddd": {ID: "dddd", Status: core.GrabStalled}},
	}
	f.grabs = app.NewGrabs(f.finder, magnets{}, f.clients, db, db, storedLibrary{db}, f.clock.now, slog.New(slog.NewTextHandler(io.Discard, nil)))

	return f
}

// stall records a grab of the film stalled since at.
func (f *stuckFixture) stall(t *testing.T, name, hash string, at time.Time) core.Grab {
	t.Helper()
	grab, err := f.db.CreateGrab(context.Background(), core.Grab{
		MediaID: f.media.ID, UnitID: f.media.Units[0].ID, VersionID: f.media.Versions[0].ID, IndexerID: 1, Indexer: "Tracker",
		DownloadClientID: 1, DownloadClient: "qBit", ReleaseName: name, Protocol: core.DownloadTorrent, DownloadID: hash,
		Status: core.GrabStalled, GrabbedAt: at,
	})
	if err != nil {
		t.Fatal(err)
	}

	return grab
}

func (f *stuckFixture) active(t *testing.T) []core.Grab {
	t.Helper()
	page, err := f.grabs.List(context.Background(), app.GrabQuery{ActiveOnly: true})
	if err != nil {
		t.Fatal(err)
	}

	return page.Items
}

func TestAStuckDownloadGivesWayToAnotherRelease(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newStuckFixture(t)
	noon := f.clock.at

	// Stalled for less than a day: it holds its film, nothing is looked for.
	f.clock.at = noon.Add(23 * time.Hour)
	if err := f.grabs.Track(ctx); err != nil {
		t.Fatal(err)
	}
	if job, err := f.db.NextDueJob(ctx, f.clock.at); err == nil {
		t.Fatalf("queued job after 23 h = %+v, want none", job)
	}

	// A day stalled: another release is looked for.
	f.clock.at = noon.Add(core.StuckAfter + 5*time.Minute)
	if err := f.grabs.Track(ctx); err != nil {
		t.Fatal(err)
	}
	job, err := f.db.NextDueJob(ctx, f.clock.at)
	if err != nil || job.Kind != app.JobStuckGrab || job.Key != "1" {
		t.Fatalf("queued job = %+v, %v; want the search past grab 1", job, err)
	}
	if err := f.db.DeleteJob(ctx, job.ID); err != nil {
		t.Fatal(err)
	}
	if err := f.grabs.StuckJob(ctx, job.Key); err != nil {
		t.Fatalf("StuckJob() error = %v", err)
	}
	// The stuck release, first in the search, is passed over for the lesser
	// one; the stuck grab stays followed, to replace it should it complete.
	active := f.active(t)
	if len(active) != 2 || active[0].ReleaseName != f.good.Release.Name || active[0].Choice == nil || active[0].Choice.RetryOf == nil ||
		active[0].Choice.RetryOf.ID != 1 || active[1].ID != 1 || active[1].Status != core.GrabStalled {
		t.Fatalf("queue after the search = %+v, want the lesser release, taken past the stuck one that stays", active)
	}

	// The next look at the stuck grab queues nothing more.
	f.clients.states[active[0].DownloadID] = core.DownloadState{ID: active[0].DownloadID, Status: core.GrabDownloading}
	f.clock.at = f.clock.at.Add(5 * time.Minute)
	if err := f.grabs.Track(ctx); err != nil {
		t.Fatal(err)
	}
	if job, err := f.db.NextDueJob(ctx, f.clock.at); err == nil {
		t.Errorf("queued job after the next look = %+v, want none", job)
	}
	// Nor is anything looked for while the other release downloads.
	if err := f.grabs.StuckJob(ctx, "1"); err != nil || len(f.finder.asked) != 1 {
		t.Errorf("StuckJob() while another release downloads: %v, searches %v; want none more", err, f.finder.asked)
	}
}

func TestThreeStuckDownloadsWaitForTheirUser(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newStuckFixture(t)
	noon := f.clock.at
	f.stall(t, "The.Matrix.1999.2160p-DEAD2", "eeee", noon)
	third := f.stall(t, "The.Matrix.1999.2160p-DEAD3", "ffff", noon)
	f.clock.at = noon.Add(30 * time.Hour)

	// The third stuck grab is the limit: it is told, and nothing is looked for.
	if err := f.grabs.StuckJob(ctx, strconv.FormatInt(third.ID, 10)); err != nil {
		t.Fatalf("StuckJob() error = %v", err)
	}
	if len(f.finder.asked) != 0 || len(f.active(t)) != 3 {
		t.Fatalf("searches %v, queue %d; want none and the three stuck grabs", f.finder.asked, len(f.active(t)))
	}
	events, err := f.db.Events(ctx, f.media.ID, 0, 10)
	if err != nil || len(events) != 1 || events[0].Kind != core.EventDownloadStuck || events[0].Message != "3" || events[0].GrabID != third.ID {
		t.Fatalf("events = %+v, %v; want the three stuck downloads told", events, err)
	}
	// The scheduled search leaves the film alone as well.
	if taken, err := f.grabs.SearchMedia(ctx, f.media.ID); err != nil || len(taken) != 0 || len(f.finder.asked) != 0 {
		t.Fatalf("SearchMedia() = %v, %v, searches %v; want nothing looked for", taken, err, f.finder.asked)
	}

	// Its user relaunches the search: the limit is lifted.
	relaunched, err := f.grabs.Relaunch(ctx, third.ID)
	if err != nil || relaunched.RelaunchedAt.IsZero() {
		t.Fatalf("Relaunch() = %+v, %v; want the grab relaunched", relaunched, err)
	}
	job, err := f.db.NextDueJob(ctx, f.clock.at)
	if err != nil || job.Kind != app.JobStuckGrab || job.Key != strconv.FormatInt(third.ID, 10) {
		t.Fatalf("queued job = %+v, %v; want the search past the relaunched grab", job, err)
	}
	if err := f.grabs.StuckJob(ctx, job.Key); err != nil {
		t.Fatal(err)
	}
	if active := f.active(t); len(active) != 4 || active[0].ReleaseName != f.good.Release.Name {
		t.Fatalf("queue after the relaunch = %+v, want the other release besides the three stuck", active)
	}

	// Only a stuck grab can be relaunched.
	if _, err := f.grabs.Relaunch(ctx, f.active(t)[0].ID); !errors.Is(err, core.ErrGrabNotStuck) {
		t.Errorf("Relaunch(a fresh grab) error = %v, want %v", err, core.ErrGrabNotStuck)
	}
	if _, err := f.grabs.Relaunch(ctx, 4242); !errors.Is(err, core.ErrGrabNotFound) {
		t.Errorf("Relaunch(unknown) error = %v, want %v", err, core.ErrGrabNotFound)
	}
}
