package app_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"path/filepath"
	"strconv"
	"strings"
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
	// byUnit, when set, is what a search for each unit finds.
	byUnit map[int64]app.ReleaseSearch
	// recent is what the feeds hold that is worth taking.
	recent []app.FoundRelease
	asked  []app.ReleaseSearchRequest
	// byID is what a search found, for a release taken by hand.
	byID map[string]app.FoundRelease
}

func (f *fakeFinder) Recent(context.Context) ([]app.FoundRelease, error) { return f.recent, nil }

func (f *fakeFinder) Found(id string) (app.FoundRelease, error) {
	if found, known := f.byID[id]; known {
		return found, nil
	}

	return app.FoundRelease{}, core.ErrReleaseExpired
}

func (f *fakeFinder) Search(_ context.Context, request app.ReleaseSearchRequest) (app.ReleaseSearch, error) {
	f.asked = append(f.asked, request)
	if f.byUnit != nil {
		return f.byUnit[request.UnitID], nil
	}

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
	grabs := app.NewGrabs(finder, nil, clients, db, db, storedLibrary{db}, now.now, slog.New(slog.NewTextHandler(io.Discard, nil)))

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

	// It is left alone a while before it is asked again.
	clients.down = false
	if err := grabs.Track(ctx); err != nil || len(clients.asked) != 1 {
		t.Fatalf("Track() right after the client did not answer: asked %v, %v; want it left alone", clients.asked, err)
	}
	now.at = now.at.Add(30 * time.Second)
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
	now.at = now.at.Add(core.FollowMoving)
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
		DownloadClientID: 1, DownloadClient: "qBit", ReleaseName: "The.Matrix.1999.1080p-BAD", GUID: "https://tracker.example/t/1",
		Protocol: core.DownloadTorrent, DownloadID: "cccc", Status: core.GrabSent, GrabbedAt: noon,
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
	grabs := app.NewGrabs(finder, magnets{}, clients, db, db, storedLibrary{db}, now.now, slog.New(slog.NewTextHandler(io.Discard, nil)))

	if err := grabs.Track(ctx); err != nil {
		t.Fatalf("Track() error = %v", err)
	}
	// The failed release is on the blocklist of its media, with the reason.
	blocked, err := db.BlockedReleases(ctx, media.ID, 0, 10)
	if err != nil || len(blocked) != 1 || blocked[0].ReleaseName != broken.ReleaseName || blocked[0].Reason != "the client reports an error" ||
		blocked[0].Indexer != "Tracker" || blocked[0].DownloadID != "cccc" || !blocked[0].BlockedAt.Equal(now.at) ||
		blocked[0].InfoHash != "cccc" || blocked[0].GUID != "https://tracker.example/t/1" {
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
	if taken, err := grabs.TakeBest(ctx, app.ReleaseSearchRequest{MediaID: media.ID}, false); err != nil || taken != nil {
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
	if identities, err := db.BlockedIdentities(ctx, media.ID); err != nil || len(identities) != 2 {
		t.Errorf("blocklist after Fail() = %v, %v; want both releases", identities, err)
	}
	if _, err := grabs.Fail(ctx, retried.ID); !errors.Is(err, core.ErrGrabNotActive) {
		t.Errorf("Fail(again) error = %v, want %v", err, core.ErrGrabNotActive)
	}
	if _, err := grabs.Fail(ctx, 4242); !errors.Is(err, core.ErrGrabNotFound) {
		t.Errorf("Fail(unknown) error = %v, want %v", err, core.ErrGrabNotFound)
	}
}

func TestADownloadTheClientStoppedOnAnErrorIsFollowedNotBlocked(t *testing.T) {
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
	stopped, err := db.CreateGrab(ctx, core.Grab{
		MediaID: media.ID, UnitID: media.Units[0].ID, VersionID: media.Versions[0].ID, IndexerID: 1, Indexer: "Tracker",
		DownloadClientID: 1, DownloadClient: "qBit", ReleaseName: "The.Matrix.1999.1080p-GRP", GUID: "https://tracker.example/t/1",
		Protocol: core.DownloadTorrent, DownloadID: "cccc", Status: core.GrabSent, GrabbedAt: noon,
	})
	if err != nil {
		t.Fatal(err)
	}

	// The disk of the client is full: it stopped the torrent on an error.
	finder := &fakeFinder{}
	clients := &fakeClients{
		clients: map[int64]core.DownloadClient{1: {ID: 1, Name: "qBit", Enabled: true}},
		states:  map[string]core.DownloadState{"cccc": {ID: "cccc", Status: core.GrabPaused, Progress: 0.4, Detail: core.ClientError}},
	}
	now := &clock{at: noon.Add(10 * time.Minute)}
	grabs := app.NewGrabs(finder, magnets{}, clients, db, db, storedLibrary{db}, now.now, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err := grabs.Track(ctx); err != nil {
		t.Fatalf("Track() error = %v", err)
	}

	// The release is not at fault: nothing is blocked, nothing searched
	// again, and the grab stays in the queue with what the client says.
	if blocked, err := db.BlockedReleases(ctx, media.ID, 0, 10); err != nil || len(blocked) != 0 {
		t.Errorf("blocklist = %+v, %v; want it empty", blocked, err)
	}
	if job, err := db.NextDueJob(ctx, now.at); !errors.Is(err, store.ErrNoJob) {
		t.Errorf("queued job = %+v, %v; want none", job, err)
	}
	held, err := db.Grab(ctx, stopped.ID)
	if err != nil || held.Status != core.GrabPaused || held.ClientDetail != core.ClientError || !held.Status.Active() {
		t.Fatalf("the grab is %s (%q), %v; want it paused on the error of the client, still followed", held.Status, held.ClientDetail, err)
	}

	// One problem of health says it for the client, with the download named.
	issues, err := app.StoppedDownloadsCheck{Grabs: db}.Check(ctx, nil)
	if err != nil || len(issues) != 1 {
		t.Fatalf("Check() = %+v, %v; want one problem", issues, err)
	}
	if issue := issues[0]; issue.Code != core.HealthDownloadsStopped || issue.Severity != core.HealthWarning ||
		issue.Subject != (core.HealthSubject{Kind: core.SubjectDownloadClient, ID: 1, Name: "qBit"}) ||
		!strings.Contains(issue.Detail, "1 download") || !strings.Contains(issue.Detail, stopped.ReleaseName) {
		t.Errorf("issue = %+v; want the client named, with its one stopped download", issue)
	}

	// Room was made and the torrent resumed: it completes and is imported
	// like any other.
	now.at = now.at.Add(time.Hour)
	clients.states = map[string]core.DownloadState{"cccc": {ID: "cccc", Status: core.GrabCompleted, Progress: 1, Path: "/downloads/The.Matrix"}}
	if err := grabs.Track(ctx); err != nil {
		t.Fatalf("Track() once resumed error = %v", err)
	}
	if job, err := db.NextDueJob(ctx, now.at); err != nil || job.Kind != app.JobImportGrab || job.Key != "1" {
		t.Errorf("queued job = %+v, %v; want the import of the grab", job, err)
	}
	if issues, err := (app.StoppedDownloadsCheck{Grabs: db}).Check(ctx, nil); err != nil || len(issues) != 0 {
		t.Errorf("Check() once resumed = %+v, %v; want no problem left", issues, err)
	}
}

func TestSearchMediaTakesWhatIsMissing(t *testing.T) {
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
	aired := noon.AddDate(-1, 0, 0)
	show, err := core.NewMedia(core.TitleMetadata{
		Kind: core.MediaKindSeries, TMDBID: 1396, Title: "Breaking Bad", ReleaseDate: aired,
		Seasons: []core.SeasonMetadata{
			{Number: 0, Title: "Specials", Episodes: []core.EpisodeMetadata{{Number: 1, Title: "Special", ReleaseDate: aired}}},
			{Number: 1, Title: "Season 1", Episodes: []core.EpisodeMetadata{
				{Number: 1, Title: "Pilot", ReleaseDate: aired},
				{Number: 2, Title: "Second", ReleaseDate: aired},
				{Number: 3, Title: "Later", ReleaseDate: noon.AddDate(0, 1, 0)},
			}},
		},
	}, noon)
	if err != nil {
		t.Fatal(err)
	}
	media, err := db.CreateMedia(ctx, show)
	if err != nil {
		t.Fatal(err)
	}
	// Units: specials, its episode, season 1, its three episodes.
	special, season := media.Units[1], media.Units[2]
	// Specials are not monitored when a series is added: this one is asked
	// for.
	if err := db.SetUnitsMonitored(ctx, media.ID, []int64{special.ID}, true); err != nil {
		t.Fatal(err)
	}
	version := media.Versions[0].ID

	found := func(name, hash string, unitID int64, episodes []int) app.FoundRelease {
		return app.FoundRelease{
			ID: name, MediaID: media.ID, MediaKind: core.MediaKindSeries, UnitID: unitID, VersionID: version, Indexer: "Tracker",
			Release:  core.Release{IndexerID: 1, Protocol: core.DownloadTorrent, Name: name, DownloadURL: "magnet:?xt=urn:btih:" + hash},
			Info:     core.ReleaseInfo{Name: name, Seasons: []int{1}, Episodes: episodes},
			Decision: core.Decision{Accepted: true},
		}
	}
	const packHash, specialHash = "1111111111111111111111111111111111111111", "2222222222222222222222222222222222222222"
	finder := &fakeFinder{byUnit: map[int64]app.ReleaseSearch{
		// The engine ranks an episode first; a search for a season still
		// takes the release that holds all of it.
		season.ID: {Releases: []app.FoundRelease{
			found("Breaking.Bad.S01E01", "3333333333333333333333333333333333333333", season.ID, []int{1}),
			found("Breaking.Bad.S01.PACK", packHash, season.ID, nil),
		}},
		special.ID: {Releases: []app.FoundRelease{found("Breaking.Bad.S00E01", specialHash, special.ID, []int{1})}},
	}}
	clients := &fakeClients{clients: map[int64]core.DownloadClient{1: {ID: 1, Name: "qBit", SeriesCategory: "series"}}}
	now := &clock{at: noon}
	grabs := app.NewGrabs(finder, magnets{}, clients, db, db, storedLibrary{db}, now.now, slog.New(slog.NewTextHandler(io.Discard, nil)))

	taken, err := grabs.SearchMedia(ctx, media.ID)
	if err != nil {
		t.Fatalf("SearchMedia() error = %v", err)
	}
	// The special by itself, then the season as a whole: the episode not
	// aired yet is not waited for.
	if len(taken) != 2 || taken[0].DownloadID != specialHash || taken[0].UnitID != special.ID || taken[1].DownloadID != packHash || taken[1].UnitID != season.ID {
		t.Fatalf("SearchMedia() took %+v; want the special, then the pack of season 1", taken)
	}
	want := []app.ReleaseSearchRequest{{MediaID: media.ID, UnitID: special.ID, VersionID: version}, {MediaID: media.ID, UnitID: season.ID, VersionID: version}}
	if len(finder.asked) != 2 || finder.asked[0] != want[0] || finder.asked[1] != want[1] {
		t.Errorf("SearchMedia() searched %+v, want %+v", finder.asked, want)
	}

	// What is being downloaded is not searched again.
	finder.asked = nil
	if again, err := grabs.SearchMedia(ctx, media.ID); err != nil || len(again) != 0 || len(finder.asked) != 0 {
		t.Errorf("SearchMedia() again took %+v after %d searches, %v; want nothing: both are under way", again, len(finder.asked), err)
	}

	// Asked for in the background: a job, which does the same.
	if err := grabs.QueueSearch(ctx, media.ID); err != nil {
		t.Fatalf("QueueSearch() error = %v", err)
	}
	job, err := db.NextDueJob(ctx, now.at)
	if err != nil || job.Kind != app.JobSearchMedia || job.Key != "1" {
		t.Fatalf("queued job = %+v, %v; want the search of media 1", job, err)
	}
	for _, key := range []string{job.Key, "4242", "x"} {
		if err := grabs.SearchJob(ctx, key); err != nil {
			t.Errorf("SearchJob(%q) error = %v", key, err)
		}
	}
	if err := grabs.QueueSearch(ctx, 4242); !errors.Is(err, core.ErrMediaNotFound) {
		t.Errorf("QueueSearch(unknown) error = %v, want %v", err, core.ErrMediaNotFound)
	}

	// Without a download client the search stops at once.
	clients.clients = map[int64]core.DownloadClient{}
	other, err := db.CreateMedia(ctx, mustMedia(t, core.TitleMetadata{Kind: core.MediaKindMovie, TMDBID: 603, Title: "The Matrix", ReleaseDate: aired}, noon))
	if err != nil {
		t.Fatal(err)
	}
	finder.byUnit[other.Units[0].ID] = app.ReleaseSearch{Releases: []app.FoundRelease{found("The.Matrix", packHash, other.Units[0].ID, nil)}}
	if none, err := grabs.SearchMedia(ctx, other.ID); err != nil || len(none) != 0 {
		t.Errorf("SearchMedia() without a download client took %+v, %v; want nothing and no error", none, err)
	}
}

func TestSearchMediaOfSomeSeasonsLeavesTheOthersAlone(t *testing.T) {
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
	aired := noon.AddDate(-1, 0, 0)
	// More single-episode seasons than one search takes.
	var seasons []core.SeasonMetadata
	for number := 1; number <= 15; number++ {
		seasons = append(seasons, core.SeasonMetadata{Number: number, Title: "Season", Episodes: []core.EpisodeMetadata{{Number: 1, ReleaseDate: aired}}})
	}
	media, err := db.CreateMedia(ctx, mustMedia(t, core.TitleMetadata{Kind: core.MediaKindSeries, TMDBID: 456, Title: "The Simpsons", ReleaseDate: aired, Seasons: seasons}, noon))
	if err != nil {
		t.Fatal(err)
	}
	var last core.Unit
	var all []int64
	for _, unit := range media.Units {
		all = append(all, unit.ID)
		if unit.Kind == core.UnitKindEpisode && unit.SeasonNumber == 15 {
			last = unit
		}
	}
	if err := db.SetUnitsMonitored(ctx, media.ID, all, true); err != nil {
		t.Fatal(err)
	}
	finder := &fakeFinder{byUnit: map[int64]app.ReleaseSearch{}}
	clients := &fakeClients{clients: map[int64]core.DownloadClient{1: {ID: 1, Name: "qBit", SeriesCategory: "series"}}}
	grabs := app.NewGrabs(finder, magnets{}, clients, db, db, storedLibrary{db}, (&clock{at: noon}).now, slog.New(slog.NewTextHandler(io.Discard, nil)))

	if err := grabs.SearchJob(ctx, strconv.FormatInt(media.ID, 10)+":15"); err != nil {
		t.Fatalf("SearchJob() error = %v", err)
	}
	if len(finder.asked) != 1 || finder.asked[0].UnitID != last.ID {
		t.Errorf("SearchJob(season 15) searched %+v, want only the episode of season 15", finder.asked)
	}
}

// A release under way is not taken a second time for the same version: not
// the same torrent, nor a release of the same name. Once it failed, it can be
// taken again.
func TestTakeBestLeavesAReleaseAlreadyUnderWay(t *testing.T) {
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
	aired := noon.AddDate(-1, 0, 0)
	media, err := db.CreateMedia(ctx, mustMedia(t, core.TitleMetadata{
		Kind: core.MediaKindSeries, TMDBID: 1, Title: "Show", ReleaseDate: aired,
		Seasons: []core.SeasonMetadata{{Number: 1, Title: "Season 1", Episodes: []core.EpisodeMetadata{
			{Number: 1, Title: "One", ReleaseDate: aired},
			{Number: 2, Title: "Two", ReleaseDate: aired},
			{Number: 3, Title: "Three", ReleaseDate: aired},
		}}},
	}, noon))
	if err != nil {
		t.Fatal(err)
	}
	version := media.Versions[0].ID
	// Units: season 1, then its three episodes.
	one, two, three := media.Units[1].ID, media.Units[2].ID, media.Units[3].ID

	pack := func(unitID int64, name, hash string) app.ReleaseSearch {
		return app.ReleaseSearch{Releases: []app.FoundRelease{{
			ID: name + hash, MediaID: media.ID, MediaKind: core.MediaKindSeries, UnitID: unitID, VersionID: version, Indexer: "Tracker",
			Release:  core.Release{IndexerID: 1, Protocol: core.DownloadTorrent, Name: name, DownloadURL: "magnet:?xt=urn:btih:" + hash},
			Decision: core.Decision{Accepted: true},
		}}}
	}
	const name, hash, other = "Show.S01.1080p.WEB-GRP", "1111111111111111111111111111111111111111", "2222222222222222222222222222222222222222"
	finder := &fakeFinder{byUnit: map[int64]app.ReleaseSearch{
		one:   pack(one, name, hash),
		two:   pack(two, "Show.S01.REPACK.1080p.WEB-GRP", hash),
		three: pack(three, strings.ToLower(name), other),
	}}
	clients := &fakeClients{clients: map[int64]core.DownloadClient{1: {ID: 1, Name: "qBit", SeriesCategory: "series"}}}
	grabs := app.NewGrabs(finder, magnets{}, clients, db, db, storedLibrary{db}, (&clock{at: noon}).now, slog.New(slog.NewTextHandler(io.Discard, nil)))
	take := func(unitID int64) (*core.Grab, error) {
		return grabs.TakeBest(ctx, app.ReleaseSearchRequest{MediaID: media.ID, UnitID: unitID, VersionID: version}, false)
	}

	taken, err := take(one)
	if err != nil || taken == nil {
		t.Fatalf("TakeBest(first episode) = %+v, %v; want a grab", taken, err)
	}
	// The same torrent under another name, then the same name for another
	// torrent: nothing new is taken.
	for _, unitID := range []int64{two, three} {
		if again, err := take(unitID); err != nil || again != nil {
			t.Errorf("TakeBest(unit %d) = %+v, %v; want nothing, grab %d is under way", unitID, again, err, taken.ID)
		}
	}
	if len(clients.sent) != 1 {
		t.Errorf("sent %d downloads, want 1", len(clients.sent))
	}
	if all, err := db.Grabs(ctx, media.ID, 0, false, 10); err != nil || len(all) != 1 {
		t.Errorf("grabs = %+v, %v; want one", all, err)
	}

	// Failed, the release can be taken anew.
	taken.Status = core.GrabFailed
	if err := db.UpdateGrabState(ctx, *taken); err != nil {
		t.Fatal(err)
	}
	if anew, err := take(two); err != nil || anew == nil || anew.ID == taken.ID || len(clients.sent) != 2 {
		t.Errorf("after the failure: %+v, %v, %d sent; want a new grab sent", anew, err, len(clients.sent))
	}
}

func mustMedia(t *testing.T, meta core.TitleMetadata, at time.Time) core.Media {
	t.Helper()

	media, err := core.NewMedia(meta, at)
	if err != nil {
		t.Fatal(err)
	}

	return media
}

func TestSyncFeedsTakesTheBestReleaseOfEachUnit(t *testing.T) {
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
	film, err := db.CreateMedia(ctx, mustMedia(t, core.TitleMetadata{Kind: core.MediaKindMovie, TMDBID: 603, Title: "The Matrix"}, noon))
	if err != nil {
		t.Fatal(err)
	}
	other, err := db.CreateMedia(ctx, mustMedia(t, core.TitleMetadata{Kind: core.MediaKindMovie, TMDBID: 604, Title: "The Matrix Reloaded"}, noon))
	if err != nil {
		t.Fatal(err)
	}
	found := func(media core.Media, name, hash string) app.FoundRelease {
		return app.FoundRelease{
			ID: name, MediaID: media.ID, MediaKind: core.MediaKindMovie, UnitID: media.Units[0].ID, VersionID: media.Versions[0].ID, Indexer: "Tracker",
			Release:  core.Release{IndexerID: 1, Protocol: core.DownloadTorrent, Name: name, DownloadURL: "magnet:?xt=urn:btih:" + hash},
			Decision: core.Decision{Accepted: true},
		}
	}
	// The feeds hold two releases of the first film, the better first.
	finder := &fakeFinder{recent: []app.FoundRelease{
		found(film, "The.Matrix.1080p", "1111111111111111111111111111111111111111"),
		found(film, "The.Matrix.720p", "2222222222222222222222222222222222222222"),
		found(other, "The.Matrix.Reloaded.1080p", "3333333333333333333333333333333333333333"),
	}}
	clients := &fakeClients{clients: map[int64]core.DownloadClient{1: {ID: 1, Name: "qBit", MovieCategory: "films"}}}
	now := &clock{at: noon}
	grabs := app.NewGrabs(finder, magnets{}, clients, db, db, storedLibrary{db}, now.now, slog.New(slog.NewTextHandler(io.Discard, nil)))

	taken, err := grabs.SyncFeeds(ctx)
	if err != nil {
		t.Fatalf("SyncFeeds() error = %v", err)
	}
	if len(taken) != 2 || taken[0].ReleaseName != "The.Matrix.1080p" || taken[1].ReleaseName != "The.Matrix.Reloaded.1080p" || len(clients.sent) != 2 {
		t.Errorf("SyncFeeds() took %+v; want the better release of the first film and the one of the second", taken)
	}
	if err := grabs.SyncFeedsJob(ctx, ""); err != nil {
		t.Errorf("SyncFeedsJob() error = %v", err)
	}

	// Without a download client nothing is taken, and it is no failure.
	clients.clients = map[int64]core.DownloadClient{}
	if none, err := grabs.SyncFeeds(ctx); err != nil || len(none) != 0 {
		t.Errorf("SyncFeeds() without a download client = %+v, %v; want nothing and no error", none, err)
	}
}

func TestSearchMediaFallsBackToEpisodesWithoutSeasonPack(t *testing.T) {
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
	aired := noon.AddDate(0, 0, -7)
	show, err := core.NewMedia(core.TitleMetadata{
		Kind: core.MediaKindSeries, TMDBID: 1397, Title: "Airing Show", ReleaseDate: aired,
		Seasons: []core.SeasonMetadata{
			{Number: 1, Title: "Season 1", Episodes: []core.EpisodeMetadata{
				{Number: 1, Title: "One", ReleaseDate: aired},
				{Number: 2, Title: "Two", ReleaseDate: aired},
				{Number: 3, Title: "Later", ReleaseDate: noon.AddDate(0, 0, 7)},
			}},
		},
	}, noon)
	if err != nil {
		t.Fatal(err)
	}
	media, err := db.CreateMedia(ctx, show)
	if err != nil {
		t.Fatal(err)
	}
	// Units: season 1, its three episodes.
	season, first, second := media.Units[0], media.Units[1], media.Units[2]
	version := media.Versions[0].ID

	const firstHash, secondHash = "3333333333333333333333333333333333333333", "4444444444444444444444444444444444444444"
	found := func(name, hash string, unitID int64, episode int) app.FoundRelease {
		return app.FoundRelease{
			ID: name, MediaID: media.ID, MediaKind: core.MediaKindSeries, UnitID: unitID, VersionID: version, Indexer: "Tracker",
			Release:  core.Release{IndexerID: 1, Protocol: core.DownloadTorrent, Name: name, DownloadURL: "magnet:?xt=urn:btih:" + hash},
			Info:     core.ReleaseInfo{Name: name, Seasons: []int{1}, Episodes: []int{episode}},
			Decision: core.Decision{Accepted: true},
		}
	}
	finder := &fakeFinder{byUnit: map[int64]app.ReleaseSearch{
		// No pack: the search for the season accepts nothing.
		season.ID: {},
		first.ID:  {Releases: []app.FoundRelease{found("Airing.Show.S01E01", firstHash, first.ID, 1)}},
		second.ID: {Releases: []app.FoundRelease{found("Airing.Show.S01E02", secondHash, second.ID, 2)}},
	}}
	clients := &fakeClients{clients: map[int64]core.DownloadClient{1: {ID: 1, Name: "qBit", SeriesCategory: "series"}}}
	now := &clock{at: noon}
	grabs := app.NewGrabs(finder, magnets{}, clients, db, db, storedLibrary{db}, now.now, slog.New(slog.NewTextHandler(io.Discard, nil)))

	taken, err := grabs.SearchMedia(ctx, media.ID)
	if err != nil {
		t.Fatalf("SearchMedia() error = %v", err)
	}
	if len(taken) != 2 || taken[0].DownloadID != firstHash || taken[1].DownloadID != secondHash {
		t.Fatalf("SearchMedia() took %+v; want the two aired episodes one by one", taken)
	}
}
