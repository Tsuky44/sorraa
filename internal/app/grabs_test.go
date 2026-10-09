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
}

func (f *fakeClients) For(context.Context, core.DownloadProtocol) (core.DownloadClient, error) {
	return core.DownloadClient{}, core.ErrNoDownloadClient
}

func (f *fakeClients) Send(context.Context, core.DownloadClient, core.Download) error { return nil }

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
	grabs := app.NewGrabs(nil, nil, clients, db, now.now, slog.New(slog.NewTextHandler(io.Discard, nil)))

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
