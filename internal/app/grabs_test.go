package app_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"path/filepath"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
	"github.com/Tsuky44/sorraa/internal/store"
)

// fakeClients stands for the download clients: it knows the clients it
// was given and says of their downloads what the test set.
type fakeClients struct {
	clients map[int64]core.DownloadClient
	states  map[string]core.DownloadState
	// down makes every client fail to answer.
	down  bool
	asked [][]string
	sent  []core.Download
}

func (f *fakeClients) For(context.Context, core.DownloadProtocol) (core.DownloadClient, error) {
	client, known := f.clients[1]
	if !known {
		return core.DownloadClient{}, core.ErrNoDownloadClient
	}

	return client, nil
}

func (f *fakeClients) Send(_ context.Context, _ core.DownloadClient, download core.Download) error {
	f.sent = append(f.sent, download)

	return nil
}

// fakeFinder answers every search with what the test set.
type fakeFinder struct {
	search app.ReleaseSearch
	asked  []app.ReleaseSearchRequest
}

func (f *fakeFinder) Found(string) (app.FoundRelease, error) {
	return app.FoundRelease{}, core.ErrReleaseExpired
}

func (f *fakeFinder) Search(_ context.Context, request app.ReleaseSearchRequest) (app.ReleaseSearch, error) {
	f.asked = append(f.asked, request)

	return f.search, nil
}

// magnets hands back the address it is asked to fetch as a magnet link.
type magnets struct{}

func (magnets) FetchTorrent(_ context.Context, address string) (core.ReleaseFile, error) {
	return core.ReleaseFile{Magnet: address}, nil
}

func (f *fakeClients) Client(_ context.Context, id int64) (core.DownloadClient, error) {
	client, known := f.clients[id]
	if !known {
		return core.DownloadClient{}, core.ErrDownloadClientNotFound
	}

	return client, nil
}

func (f *fakeClients) States(_ context.Context, _ core.DownloadClient, ids []string) (map[string]core.DownloadState, error) {
	f.asked = append(f.asked, ids)
	if f.down {
		return nil, core.ErrDownloadClientUnreachable
	}

	return f.states, nil
}

func TestTrackFollowsActiveGrabsInTheirClients(t *testing.T) {
	t.Parallel()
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
	noon := time.Date(2026, 10, 9, 12, 0, 0, 0, time.UTC)
	film, err := core.NewMedia(core.TitleMetadata{Kind: core.MediaKindMovie, TMDBID: 603, Title: "The Matrix"}, noon)
	if err != nil {
		t.Fatal(err)
	}
	media, err := db.CreateMedia(ctx, film)
	if err != nil {
		t.Fatal(err)
	}
	grab := func(name, hash string, clientID int64) core.Grab {
		t.Helper()

		made, err := db.CreateGrab(ctx, core.Grab{
			MediaID: media.ID, VersionID: media.Versions[0].ID, IndexerID: 1, Indexer: "Tracker", DownloadClientID: clientID, DownloadClient: "qBit",
			ReleaseName: name, Protocol: core.DownloadTorrent, DownloadID: hash, Status: core.GrabSent, GrabbedAt: noon,
		})
		if err != nil {
			t.Fatal(err)
		}

		return made
	}
	running := grab("Running", "aaaa", 1)
	done := grab("Done", "bbbb", 1)
	broken := grab("Broken", "cccc", 1)
	vanished := grab("Vanished", "dddd", 1)
	orphan := grab("Orphan", "eeee", 2)

	clients := &fakeClients{
		clients: map[int64]core.DownloadClient{1: {ID: 1, Name: "qBit"}},
		states: map[string]core.DownloadState{
			"aaaa": {ID: "aaaa", Status: core.GrabDownloading, Progress: 0.5, Left: 100, Speed: 10, ETA: 10 * time.Second},
			"bbbb": {ID: "bbbb", Status: core.GrabCompleted, Progress: 1, Path: "/downloads/Done"},
			"cccc": {ID: "cccc", Status: core.GrabFailed, Message: "error"},
		},
	}
	now := &clock{at: noon.Add(10 * time.Minute)}
	finder := &fakeFinder{}
	grabs := app.NewGrabs(finder, nil, clients, db, db, now.now, slog.New(slog.NewTextHandler(io.Discard, nil)))

	statuses := func() map[string]core.GrabStatus {
		t.Helper()

		page, err := grabs.List(ctx, app.GrabQuery{})
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]core.GrabStatus{}
		for _, item := range page.Items {
			out[item.ReleaseName] = item.Status
		}

		return out
	}

	// A client that does not answer changes nothing.
	clients.down = true
	if err := grabs.Track(ctx); err != nil {
		t.Fatalf("Track() with a client down error = %v", err)
	}
	if got := statuses(); got["Running"] != core.GrabSent || got["Orphan"] != core.GrabMissing {
		t.Errorf("after a pass with the client down = %v; want its grabs untouched, the one of the removed client missing", got)
	}

	clients.down = false
	if err := grabs.TrackJob(ctx, ""); err != nil {
		t.Fatalf("TrackJob() error = %v", err)
	}
	want := map[string]core.GrabStatus{
		running.ReleaseName: core.GrabDownloading, done.ReleaseName: core.GrabCompleted, broken.ReleaseName: core.GrabFailed,
		vanished.ReleaseName: core.GrabMissing, orphan.ReleaseName: core.GrabMissing,
	}
	got := statuses()
	for name, status := range want {
		if got[name] != status {
			t.Errorf("grab %s is %q, want %q", name, got[name], status)
		}
	}

	// The queue is what is still followed; the next pass asks about it only.
	queue, err := grabs.List(ctx, app.GrabQuery{ActiveOnly: true})
	if err != nil || len(queue.Items) != 1 || queue.Items[0].ReleaseName != "Running" || queue.Items[0].Progress != 0.5 || queue.Items[0].MediaTitle != "The Matrix" {
		t.Errorf("List(active) = %+v, %v; want the one download under way, at half", queue.Items, err)
	}
	clients.asked = nil
	if err := grabs.Track(ctx); err != nil {
		t.Fatal(err)
	}
	if len(clients.asked) != 1 || len(clients.asked[0]) != 1 || clients.asked[0][0] != "aaaa" {
		t.Errorf("the next pass asked about %v, want the one grab still under way", clients.asked)
	}

	if _, err := grabs.List(ctx, app.GrabQuery{Limit: 500}); !errors.Is(err, core.ErrInvalid) {
		t.Errorf("List(too large) error = %v, want %v", err, core.ErrInvalid)
	}
}

func TestAFailedGrabIsBlockedAndTriedAgain(t *testing.T) {
	t.Parallel()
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
	noon := time.Date(2026, 10, 9, 12, 0, 0, 0, time.UTC)
	film, err := core.NewMedia(core.TitleMetadata{Kind: core.MediaKindMovie, TMDBID: 603, Title: "The Matrix"}, noon)
	if err != nil {
		t.Fatal(err)
	}
	media, err := db.CreateMedia(ctx, film)
	if err != nil {
		t.Fatal(err)
	}
	broken, err := db.CreateGrab(ctx, core.Grab{
		MediaID: media.ID, UnitID: media.Units[0].ID, VersionID: media.Versions[0].ID, IndexerID: 1, Indexer: "Tracker",
		DownloadClientID: 1, DownloadClient: "qBit", ReleaseName: "The.Matrix.1999.1080p-BAD", Protocol: core.DownloadTorrent,
		DownloadID: "cccc", Status: core.GrabSent, GrabbedAt: noon,
	})
	if err != nil {
		t.Fatal(err)
	}

	const otherHash = "0123456789abcdef0123456789abcdef01234567"
	other := app.FoundRelease{
		ID: "other", MediaID: media.ID, MediaKind: core.MediaKindMovie, UnitID: media.Units[0].ID, VersionID: media.Versions[0].ID, Indexer: "Tracker",
		Release:  core.Release{IndexerID: 1, Protocol: core.DownloadTorrent, Name: "The.Matrix.1999.1080p-GOOD", DownloadURL: "magnet:?xt=urn:btih:" + otherHash},
		Decision: core.Decision{Accepted: true},
	}
	rejected := app.FoundRelease{Release: core.Release{Name: "The.Matrix.1999.1080p-BAD", Protocol: core.DownloadTorrent}}
	finder := &fakeFinder{search: app.ReleaseSearch{Releases: []app.FoundRelease{other, rejected}}}
	clients := &fakeClients{
		clients: map[int64]core.DownloadClient{1: {ID: 1, Name: "qBit", MovieCategory: "films"}},
		states:  map[string]core.DownloadState{"cccc": {ID: "cccc", Status: core.GrabFailed, Message: "the client reports an error"}},
	}
	now := &clock{at: noon.Add(10 * time.Minute)}
	grabs := app.NewGrabs(finder, magnets{}, clients, db, db, now.now, slog.New(slog.NewTextHandler(io.Discard, nil)))

	if err := grabs.Track(ctx); err != nil {
		t.Fatalf("Track() error = %v", err)
	}
	// The failed release is on the blocklist of its media, with the reason.
	blocked, err := db.BlockedReleases(ctx, media.ID, 0, 10)
	if err != nil || len(blocked) != 1 || blocked[0].ReleaseName != broken.ReleaseName || blocked[0].Reason != "the client reports an error" ||
		blocked[0].Indexer != "Tracker" || blocked[0].DownloadID != "cccc" || !blocked[0].BlockedAt.Equal(now.at) {
		t.Fatalf("blocklist = %+v, %v; want the failed release with its reason", blocked, err)
	}
	// And a job waits to look for another release.
	job, err := db.NextDueJob(ctx, now.at)
	if err != nil || job.Kind != app.JobRetryGrab || job.Key != "1" {
		t.Fatalf("queued job = %+v, %v; want the retry of grab 1", job, err)
	}

	if err := grabs.RetryJob(ctx, job.Key); err != nil {
		t.Fatalf("RetryJob() error = %v", err)
	}
	if want := []app.ReleaseSearchRequest{{MediaID: media.ID, UnitID: media.Units[0].ID, VersionID: media.Versions[0].ID}}; len(finder.asked) != 1 || finder.asked[0] != want[0] {
		t.Errorf("the retry searched %+v, want %+v", finder.asked, want)
	}
	page, err := grabs.List(ctx, app.GrabQuery{ActiveOnly: true})
	if err != nil || len(page.Items) != 1 || page.Items[0].ReleaseName != "The.Matrix.1999.1080p-GOOD" || page.Items[0].DownloadID != otherHash ||
		page.Items[0].UnitID != media.Units[0].ID {
		t.Fatalf("queue after the retry = %+v, %v; want the other release, taken for the same unit", page.Items, err)
	}
	if len(clients.sent) != 1 || clients.sent[0].Category != "films" || clients.sent[0].File.Magnet == "" {
		t.Errorf("the client was handed %+v, want the other release under the category of films", clients.sent)
	}
	retried := page.Items[0]

	// Nothing accepted: nothing is taken, and it is no failure.
	finder.search = app.ReleaseSearch{Releases: []app.FoundRelease{rejected}}
	if taken, err := grabs.TakeBest(ctx, app.ReleaseSearchRequest{MediaID: media.ID}); err != nil || taken != nil {
		t.Errorf("TakeBest() with nothing accepted = %+v, %v; want nothing", taken, err)
	}
	// A retry for a grab that is gone, or a key that names none, is dropped.
	for _, key := range []string{"4242", "not-a-number"} {
		if err := grabs.RetryJob(ctx, key); err != nil {
			t.Errorf("RetryJob(%q) error = %v, want it dropped", key, err)
		}
	}

	// Giving up by hand does the same as a failure the client reports.
	failed, err := grabs.Fail(ctx, retried.ID)
	if err != nil || failed.Status != core.GrabFailed || failed.Message == "" {
		t.Fatalf("Fail() = %+v, %v; want the grab failed, with why", failed, err)
	}
	if names, err := db.BlockedReleaseNames(ctx, media.ID); err != nil || len(names) != 2 {
		t.Errorf("blocklist after Fail() = %v, %v; want both releases", names, err)
	}
	if _, err := grabs.Fail(ctx, retried.ID); !errors.Is(err, core.ErrGrabNotActive) {
		t.Errorf("Fail(again) error = %v, want %v", err, core.ErrGrabNotActive)
	}
	if _, err := grabs.Fail(ctx, 4242); !errors.Is(err, core.ErrGrabNotFound) {
		t.Errorf("Fail(unknown) error = %v, want %v", err, core.ErrGrabNotFound)
	}
}
