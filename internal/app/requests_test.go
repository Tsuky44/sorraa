package app_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"path/filepath"
	"reflect"
	"strconv"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
	"github.com/Tsuky44/sorraa/internal/store"
)

var requestedShow = core.TitleMetadata{
	Kind: core.MediaKindSeries, TMDBID: 1396, TVDBID: 81189, IMDBID: "tt0903747", Title: "Breaking Bad",
	Seasons: []core.SeasonMetadata{
		{Number: 0, Title: "Specials", Episodes: []core.EpisodeMetadata{{Number: 1}}},
		{Number: 1, Title: "Season 1", Episodes: []core.EpisodeMetadata{
			{Number: 1, ReleaseDate: time.Date(2008, 1, 20, 0, 0, 0, 0, time.UTC)},
			{Number: 2, ReleaseDate: time.Date(2008, 1, 27, 0, 0, 0, 0, time.UTC)},
		}},
		{Number: 2, Title: "Season 2", Episodes: []core.EpisodeMetadata{{Number: 1, ReleaseDate: time.Date(2009, 3, 8, 0, 0, 0, 0, time.UTC)}}},
	},
}

type requestsFixture struct {
	requests *app.Requests
	db       *store.Store
	queue    *fakeQueue
}

// newRequests returns the request use cases on a real store and a library
// whose metadata source knows The Matrix and Breaking Bad.
func newRequests(t *testing.T) requestsFixture {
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
	metadata := fakeMetadata{titles: map[titleKey]core.TitleMetadata{
		{core.MediaKindMovie, 603}:     matrix.titles[titleKey{core.MediaKindMovie, 603}],
		{core.MediaKindSeries, 1396}:   requestedShow,
		{core.MediaKindSeries, 207347}: splitShow,
	}}
	library := app.NewLibrary(metadata, db, unplaced{}, fakeProfiles{}, func() time.Time { return now })
	queue := &fakeQueue{}
	grabs := app.NewGrabs(nil, nil, nil, db, queue, library, func() time.Time { return now }, slog.New(slog.NewTextHandler(io.Discard, nil)))
	requests := app.NewRequests(db, library, grabs, func() time.Time { return now }, slog.New(slog.NewTextHandler(io.Discard, nil)))

	return requestsFixture{requests: requests, db: db, queue: queue}
}

func (f requestsFixture) units(ctx context.Context, t *testing.T, mediaID int64) map[string]bool {
	t.Helper()

	media, err := f.db.Media(ctx, mediaID)
	if err != nil {
		t.Fatal(err)
	}
	monitored := map[string]bool{}
	for _, unit := range media.Units {
		switch unit.Kind {
		case core.UnitKindSeason:
			monitored["s"+strconv.Itoa(unit.SeasonNumber)] = unit.Monitored
		case core.UnitKindEpisode:
			monitored["s"+strconv.Itoa(unit.SeasonNumber)+"e"+strconv.Itoa(unit.EpisodeNumber)] = unit.Monitored
		case core.UnitKindMovie:
			monitored["movie"] = unit.Monitored
		}
	}

	return monitored
}

func TestCreateRequestAddsTheFilmAndQueuesItsSearch(t *testing.T) {
	t.Parallel()
	f := newRequests(t)
	ctx := context.Background()

	view, created, err := f.requests.Create(ctx, app.NewRequest{Kind: core.MediaKindMovie, TMDBID: 603, RequesterName: "Ana", RequesterRef: "7"})
	if err != nil || !created {
		t.Fatalf("Create() = %+v, %v, %v, want a new request", view, created, err)
	}
	if view.Kind != core.MediaKindMovie || view.TMDBID != 603 || view.RequesterName != "Ana" || view.Progress.State != core.RequestPending {
		t.Errorf("request = %+v, want a pending film request of TMDb 603 by Ana", view)
	}
	if id, err := f.db.MediaIDByTMDB(ctx, core.MediaKindMovie, 603); err != nil || id != view.MediaID {
		t.Errorf("the library holds media %d, %v, want the request's media %d", id, err, view.MediaID)
	}
	if want := []queuedJob{{app.JobSearchMedia, strconv.FormatInt(view.MediaID, 10), now}}; !reflect.DeepEqual(f.queue.jobs, want) {
		t.Errorf("queued jobs = %v, want %v", f.queue.jobs, want)
	}
}

func TestCreateRequestForSomeSeasonsWantsOnlyThose(t *testing.T) {
	t.Parallel()
	f := newRequests(t)
	ctx := context.Background()

	view, _, err := f.requests.Create(ctx, app.NewRequest{Kind: core.MediaKindSeries, TMDBID: 1396, Seasons: []int{2}, RequesterName: "Ana"})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if !reflect.DeepEqual(view.Seasons, []int{2}) {
		t.Errorf("seasons = %v, want [2]", view.Seasons)
	}
	want := map[string]bool{"s0": false, "s0e1": false, "s1": false, "s1e1": false, "s1e2": false, "s2": true, "s2e1": true}
	if got := f.units(ctx, t, view.MediaID); !reflect.DeepEqual(got, want) {
		t.Errorf("monitoring = %v, want %v", got, want)
	}

	t.Run("asking for another season later adds it without touching the first", func(t *testing.T) {
		again, created, err := f.requests.Create(ctx, app.NewRequest{Kind: core.MediaKindSeries, TMDBID: 1396, Seasons: []int{1}, RequesterName: "Ana"})
		if err != nil || !created {
			t.Fatalf("Create() = %+v, %v, %v, want a new request", again, created, err)
		}
		want := map[string]bool{"s0": false, "s0e1": false, "s1": true, "s1e1": true, "s1e2": true, "s2": true, "s2e1": true}
		if got := f.units(ctx, t, view.MediaID); !reflect.DeepEqual(got, want) {
			t.Errorf("monitoring = %v, want %v", got, want)
		}
	})
}

func TestCreateRequestForSomeSeasonsQueuesTheSearchOfThoseOnly(t *testing.T) {
	t.Parallel()
	f := newRequests(t)
	ctx := context.Background()

	view, _, err := f.requests.Create(ctx, app.NewRequest{Kind: core.MediaKindSeries, TMDBID: 1396, Seasons: []int{2}, RequesterName: "Ana"})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	// Other seasons the library watches must not take the place of the one
	// asked for in a search that is capped.
	if want := []queuedJob{{app.JobSearchMedia, strconv.FormatInt(view.MediaID, 10) + ":2", now}}; !reflect.DeepEqual(f.queue.jobs, want) {
		t.Errorf("queued jobs = %v, want %v", f.queue.jobs, want)
	}
}

func TestCreateRequestWithoutSeasonsAsksForAllButSpecials(t *testing.T) {
	t.Parallel()
	f := newRequests(t)

	view, _, err := f.requests.Create(context.Background(), app.NewRequest{Kind: core.MediaKindSeries, TMDBID: 1396, RequesterName: "Ana"})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if !reflect.DeepEqual(view.Seasons, []int{1, 2}) {
		t.Errorf("seasons = %v, want [1 2]", view.Seasons)
	}
}

func TestCreateRequestTwiceReturnsTheFirst(t *testing.T) {
	t.Parallel()
	f := newRequests(t)
	ctx := context.Background()
	in := app.NewRequest{Kind: core.MediaKindMovie, TMDBID: 603, RequesterName: "Ana", RequesterRef: "7"}

	first, _, err := f.requests.Create(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	again, created, err := f.requests.Create(ctx, in)
	if err != nil || created || again.ID != first.ID {
		t.Fatalf("Create() twice = %+v, %v, %v, want request %d again", again, created, err, first.ID)
	}

	other := in
	other.RequesterRef, other.RequesterName = "9", "Bo"
	second, created, err := f.requests.Create(ctx, other)
	if err != nil || !created || second.ID == first.ID {
		t.Fatalf("Create() by another requester = %+v, %v, %v, want a request of their own", second, created, err)
	}
	if len(f.queue.jobs) != 2 {
		t.Errorf("queued jobs = %d, want one search per new request", len(f.queue.jobs))
	}
}

func TestCreateRequestRefusesWhatCannotBeServed(t *testing.T) {
	t.Parallel()
	f := newRequests(t)

	tests := []struct {
		name string
		in   app.NewRequest
		want error
	}{
		{"an unknown kind", app.NewRequest{Kind: "book", TMDBID: 1, RequesterName: "Ana"}, core.ErrInvalid},
		{"no TMDb id", app.NewRequest{Kind: core.MediaKindMovie, RequesterName: "Ana"}, core.ErrInvalid},
		{"nobody asking", app.NewRequest{Kind: core.MediaKindMovie, TMDBID: 603}, core.ErrInvalid},
		{"seasons of a film", app.NewRequest{Kind: core.MediaKindMovie, TMDBID: 603, Seasons: []int{1}, RequesterName: "Ana"}, core.ErrInvalid},
		{"a season the series lacks", app.NewRequest{Kind: core.MediaKindSeries, TMDBID: 1396, Seasons: []int{9}, RequesterName: "Ana"}, core.ErrInvalid},
		{"a title the source does not know", app.NewRequest{Kind: core.MediaKindMovie, TMDBID: 1, RequesterName: "Ana"}, core.ErrTitleNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, _, err := f.requests.Create(context.Background(), tt.in); !errors.Is(err, tt.want) {
				t.Errorf("Create() error = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestRequestFollowsTheGrabsAndTheFiles(t *testing.T) {
	t.Parallel()
	f := newRequests(t)
	ctx := context.Background()

	view, _, err := f.requests.Create(ctx, app.NewRequest{Kind: core.MediaKindMovie, TMDBID: 603, RequesterName: "Ana"})
	if err != nil {
		t.Fatal(err)
	}
	media, err := f.db.Media(ctx, view.MediaID)
	if err != nil {
		t.Fatal(err)
	}
	grab, err := f.db.CreateGrab(ctx, core.Grab{
		MediaID: media.ID, UnitID: media.Units[0].ID, VersionID: media.Versions[0].ID, IndexerID: 1, Indexer: "Tracker", DownloadClientID: 1,
		DownloadClient: "qBit", ReleaseName: "The.Matrix.1999", Protocol: core.DownloadTorrent, DownloadID: "aaaa", Status: core.GrabDownloading,
		GrabbedAt: now,
	})
	if err != nil {
		t.Fatal(err)
	}

	got, err := f.requests.Request(ctx, view.ID)
	if err != nil || got.Progress.State != core.RequestProcessing {
		t.Fatalf("Request() while downloading = %+v, %v, want processing", got.Progress, err)
	}

	grab.Status = core.GrabFailed
	if err := f.db.UpdateGrabState(ctx, grab); err != nil {
		t.Fatal(err)
	}
	got, err = f.requests.Request(ctx, view.ID)
	if err != nil || got.Progress.State != core.RequestPending {
		t.Fatalf("Request() after the download failed = %+v, %v, want pending again", got.Progress, err)
	}
}

func TestListRequestsPagesAndFilters(t *testing.T) {
	t.Parallel()
	f := newRequests(t)
	ctx := context.Background()

	for _, in := range []app.NewRequest{
		{Kind: core.MediaKindMovie, TMDBID: 603, RequesterName: "Ana", RequesterRef: "7"},
		{Kind: core.MediaKindSeries, TMDBID: 1396, RequesterName: "Bo", RequesterRef: "9"},
	} {
		if _, _, err := f.requests.Create(ctx, in); err != nil {
			t.Fatal(err)
		}
	}

	page, err := f.requests.List(ctx, core.RequestFilter{}, 0, 1)
	if err != nil || len(page.Items) != 1 || page.NextAfterID != page.Items[0].ID {
		t.Fatalf("List(limit 1) = %+v, %v, want one request and a cursor", page, err)
	}
	rest, err := f.requests.List(ctx, core.RequestFilter{}, page.NextAfterID, 1)
	if err != nil || len(rest.Items) != 1 || rest.NextAfterID != 0 {
		t.Fatalf("List(after) = %+v, %v, want the last request", rest, err)
	}
	mine, err := f.requests.List(ctx, core.RequestFilter{RequesterRef: "9"}, 0, 0)
	if err != nil || len(mine.Items) != 1 || mine.Items[0].TMDBID != 1396 {
		t.Fatalf("List(by requester) = %+v, %v, want Bo's request", mine, err)
	}
	if _, err := f.requests.List(ctx, core.RequestFilter{}, 0, 1000); !errors.Is(err, core.ErrInvalid) {
		t.Errorf("List(limit 1000) error = %v, want %v", err, core.ErrInvalid)
	}
}

func TestCancelRequestKeepsTheMedia(t *testing.T) {
	t.Parallel()
	f := newRequests(t)
	ctx := context.Background()

	view, _, err := f.requests.Create(ctx, app.NewRequest{Kind: core.MediaKindMovie, TMDBID: 603, RequesterName: "Ana"})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.requests.Cancel(ctx, view.ID); err != nil {
		t.Fatalf("Cancel() error = %v", err)
	}
	if _, err := f.requests.Request(ctx, view.ID); !errors.Is(err, core.ErrRequestNotFound) {
		t.Errorf("Request() after cancel error = %v, want %v", err, core.ErrRequestNotFound)
	}
	if _, err := f.db.Media(ctx, view.MediaID); err != nil {
		t.Errorf("Media() after cancel error = %v, want the media kept", err)
	}
	if err := f.requests.Cancel(ctx, view.ID); !errors.Is(err, core.ErrRequestNotFound) {
		t.Errorf("Cancel() twice error = %v, want %v", err, core.ErrRequestNotFound)
	}
}

// unplaced keeps every new media out of any root folder: the test store is
// a real database with no folder declared.
type unplaced struct{}

func (unplaced) Choose(context.Context, core.MediaKind, int64) (int64, error) { return 0, nil }

func TestRequestSaysWhyItWaits(t *testing.T) {
	t.Parallel()
	f := newRequests(t)
	ctx := context.Background()

	view, _, err := f.requests.Create(ctx, app.NewRequest{Kind: core.MediaKindMovie, TMDBID: 603, RequesterName: "Ana"})
	if err != nil {
		t.Fatal(err)
	}
	if view.Waiting != nil {
		t.Fatalf("Waiting before any search = %+v, want none", view.Waiting)
	}
	media, err := f.db.Media(ctx, view.MediaID)
	if err != nil {
		t.Fatal(err)
	}
	missed := (core.UnitSearch{UnitID: media.Units[0].ID}).Failed(now)
	if err := f.db.SaveUnitSearch(ctx, missed); err != nil {
		t.Fatal(err)
	}

	got, err := f.requests.Request(ctx, view.ID)
	waiting := got.Waiting
	if err != nil || waiting == nil || waiting.Reason != core.ReleaseUnavailable || waiting.Attempts != 1 ||
		!waiting.LastAttemptAt.Equal(now) || !waiting.NextAttemptAt.Equal(missed.NextAt) {
		t.Fatalf("Waiting = %+v, %v, want one attempt now and the next one planned at %s", waiting, err, missed.NextAt)
	}
}
