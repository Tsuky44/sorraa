package app_test

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"path/filepath"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
	"github.com/Tsuky44/sorraa/internal/store"
)

// limitFixture is a library, a client with a limit of downloads under way
// and the grabs that hand it releases (ADR 0055).
type limitFixture struct {
	db      *store.Store
	finder  *fakeFinder
	clients *fakeClients
	now     *clock
	grabs   *app.Grabs
	sweeper *app.Sweeper
}

func newLimitFixture(t *testing.T, limit int) *limitFixture {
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
	client, err := db.CreateDownloadClient(ctx, core.DownloadClient{
		Name: "qBit", Kind: core.DownloadClientQBittorrent, URL: "http://qbit.example", Enabled: true, Priority: 1,
		MovieCategory: "films", SeriesCategory: "series", MaxActiveDownloads: limit,
	})
	if err != nil {
		t.Fatal(err)
	}
	f := &limitFixture{
		db: db, finder: &fakeFinder{byUnit: map[int64]app.ReleaseSearch{}, byID: map[string]app.FoundRelease{}},
		clients: &fakeClients{clients: map[int64]core.DownloadClient{1: client}},
		now:     &clock{at: time.Date(2026, 11, 27, 21, 0, 0, 0, time.UTC)},
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	f.grabs = app.NewGrabs(f.finder, magnets{}, f.clients, db, db, storedLibrary{db}, f.now.now, logger)
	f.sweeper = app.NewSweeper(f.grabs, db, db, f.now.now, logger)

	return f
}

// series adds a series whose episodes are all out, each found by a search as
// a release of its own; the search of the season finds no pack.
func (f *limitFixture) series(t *testing.T, episodes int) (core.Media, []int64) {
	t.Helper()
	aired := f.now.at.AddDate(-1, 0, 0)
	meta := core.TitleMetadata{Kind: core.MediaKindSeries, TMDBID: 1, Title: "Hazbin Hotel", ReleaseDate: aired}
	season := core.SeasonMetadata{Number: 2, Title: "Season 2"}
	for number := 1; number <= episodes; number++ {
		season.Episodes = append(season.Episodes, core.EpisodeMetadata{Number: number, Title: fmt.Sprint("Episode ", number), ReleaseDate: aired})
	}
	meta.Seasons = []core.SeasonMetadata{season}
	show, err := f.db.CreateMedia(context.Background(), mustMedia(t, meta, f.now.at))
	if err != nil {
		t.Fatal(err)
	}

	var units []int64
	for _, unit := range show.Units {
		if unit.Kind == core.UnitKindSeason {
			f.finder.byUnit[unit.ID] = answeredSearch()
		}
		if unit.Kind != core.UnitKindEpisode {
			continue
		}
		units = append(units, unit.ID)
		found := f.release(show, unit.ID, fmt.Sprintf("Hazbin.Hotel.S02E%02d.MULTi.1080p.WEB.H264-SUPPLY", unit.EpisodeNumber))
		f.finder.byUnit[unit.ID] = answeredSearch(found)
		f.finder.byID[found.ID] = found
	}

	return show, units
}

// release is an accepted release of a unit, its own torrent.
func (f *limitFixture) release(media core.Media, unitID int64, name string) app.FoundRelease {
	return app.FoundRelease{
		ID: name, MediaID: media.ID, MediaKind: media.Kind, UnitID: unitID, VersionID: media.Versions[0].ID, Indexer: "Tracker",
		Release: core.Release{
			IndexerID: 1, Protocol: core.DownloadTorrent, Name: name, DownloadURL: fmt.Sprintf("magnet:?xt=urn:btih:%040d", unitID),
		},
		Decision: core.Decision{Accepted: true},
	}
}

// A grab keeps when what it brings was asked for (ADR 0086), and nothing when
// nobody asked for that season or when it improves a file held.
func TestAGrabKeepsWhenItWasAskedFor(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newLimitFixture(t, 10)
	show, units := f.series(t, 3)
	asked := f.now.at
	if _, err := f.db.CreateRequest(ctx, core.Request{MediaID: show.ID, RequesterName: "Vico", Seasons: []int{2}, CreatedAt: asked}); err != nil {
		t.Fatal(err)
	}
	f.now.at = asked.Add(time.Hour)
	take := func(unit int64, held *core.HeldFile) core.Grab {
		t.Helper()

		found := f.finder.byUnit[unit].Releases[0]
		found.Weighed.Held = held
		f.finder.byID[found.ID] = found
		grab, err := f.grabs.Grab(ctx, found.ID)
		if err != nil {
			t.Fatal(err)
		}

		return grab
	}
	if grab := take(units[0], nil); !grab.RequestedAt.Equal(asked) {
		t.Errorf("asked for at %s, want %s", grab.RequestedAt, asked)
	}
	if grab := take(units[1], &core.HeldFile{Quality: core.QualityHDTV720p}); !grab.RequestedAt.IsZero() {
		t.Errorf("an upgrade is asked for at %s, want nothing", grab.RequestedAt)
	}
	if err := f.db.RecordEvent(ctx, core.Event{
		MediaID: show.ID, Kind: core.EventRequestChanged, Message: core.RequestChangeMessage(1, core.RequestAvailable), RequestID: 1, At: f.now.at,
	}); err != nil {
		t.Fatal(err)
	}
	if grab := take(units[2], nil); !grab.RequestedAt.IsZero() {
		t.Errorf("once the request is served, asked for at %s, want nothing", grab.RequestedAt)
	}
}

// sweep runs a pass of the scheduled search, one interval after the last.
func (f *limitFixture) sweep(t *testing.T) {
	t.Helper()
	f.finder.asked = nil
	f.now.at = f.now.at.Add(app.SweepInterval)
	if err := f.sweeper.SweepJob(context.Background(), ""); err != nil {
		t.Fatalf("SweepJob() error = %v", err)
	}
}

// The scheduled search hands the client no more than its limit of downloads
// under way, and stops without marking what it left; a release taken by hand
// goes past the limit, and a download that stalls frees its place.
func TestAutomaticGrabsWaitForAPlaceInTheClient(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newLimitFixture(t, 2)
	show, units := f.series(t, 4)

	// The season is looked for first, for a pack, and finds none.
	f.sweep(t)
	if len(f.clients.sent) != 2 || len(f.finder.asked) != 3 {
		t.Fatalf("first pass sent %d downloads after %d searches; want 2, the limit, after the season and 2 episodes",
			len(f.clients.sent), len(f.finder.asked))
	}
	searches, err := f.db.UnitSearches(ctx, show.ID)
	if err != nil || len(searches) != 1 || searches[show.Units[0].ID].Attempts != 1 {
		t.Errorf("searches remembered = %+v, %v; want the season alone: the episodes left were not looked for", searches, err)
	}
	page, err := f.grabs.List(ctx, app.GrabQuery{Tab: core.ActivityQueue})
	if err != nil || len(page.Downloads) != 1 || page.Downloads[0] != (core.DownloadLoad{ClientID: 1, Client: "qBit", UnderWay: 2, Limit: 2}) {
		t.Errorf("Downloads = %+v, %v; want qBit with 2 under way out of 2", page.Downloads, err)
	}

	// Full, the next pass asks no indexer.
	f.sweep(t)
	if len(f.finder.asked) != 0 || len(f.clients.sent) != 2 {
		t.Fatalf("full client: %d searches, %d sent; want none", len(f.finder.asked), len(f.clients.sent))
	}

	// A release taken by hand is the user's decision: it goes.
	third := fmt.Sprintf("Hazbin.Hotel.S02E%02d.MULTi.1080p.WEB.H264-SUPPLY", 3)
	if _, err := f.grabs.Grab(ctx, third); err != nil || len(f.clients.sent) != 3 {
		t.Fatalf("Grab(by hand) error = %v, %d sent; want it sent past the limit", err, len(f.clients.sent))
	}

	// The two first downloads stall: their places free, the last episode is
	// taken.
	active, err := f.db.Grabs(ctx, show.ID, 0, true, 10)
	if err != nil {
		t.Fatal(err)
	}
	for _, grab := range active {
		if grab.UnitID == units[0] || grab.UnitID == units[1] {
			grab.Status = core.GrabStalled
			if err := f.db.UpdateGrabState(ctx, grab); err != nil {
				t.Fatal(err)
			}
		}
	}
	f.sweep(t)
	if len(f.clients.sent) != 4 || len(f.finder.asked) != 1 || f.finder.asked[0].UnitID != units[3] {
		t.Errorf("after two stalled: searched %+v, %d sent; want the last episode taken", f.finder.asked, len(f.clients.sent))
	}
}

// A client without a limit takes whatever is found.
func TestAClientWithoutALimitTakesAll(t *testing.T) {
	t.Parallel()
	f := newLimitFixture(t, 0)
	f.series(t, 3)

	f.sweep(t)
	if len(f.clients.sent) != 3 {
		t.Errorf("sent %d downloads, want the 3 episodes", len(f.clients.sent))
	}
	page, err := f.grabs.List(context.Background(), app.GrabQuery{Tab: core.ActivityQueue})
	if err != nil || len(page.Downloads) != 0 {
		t.Errorf("Downloads = %+v, %v; want none for a client without a limit", page.Downloads, err)
	}
}

// The feeds and a retry take nothing past the limit, and that is no error.
func TestFeedsAndRetriesWaitForAPlace(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newLimitFixture(t, 1)
	show, units := f.series(t, 3)
	for _, unit := range units {
		f.finder.recent = append(f.finder.recent, f.finder.byUnit[unit].Releases[0])
	}

	taken, err := f.grabs.SyncFeeds(ctx)
	if err != nil || len(taken) != 1 || len(f.clients.sent) != 1 {
		t.Fatalf("SyncFeeds() = %d taken, %v, %d sent; want one, the limit, and no error", len(taken), err, len(f.clients.sent))
	}

	failed, err := f.db.CreateGrab(ctx, core.Grab{
		MediaID: show.ID, UnitID: units[2], VersionID: show.Versions[0].ID, IndexerID: 1, Indexer: "Tracker", DownloadClientID: 1,
		DownloadClient: "qBit", ReleaseName: "Hazbin.Hotel.S02E03.VOSTFR.720p", Protocol: core.DownloadTorrent,
		DownloadID: "ffffffffffffffffffffffffffffffffffffffff", Status: core.GrabFailed, GrabbedAt: f.now.at,
	})
	if err != nil {
		t.Fatal(err)
	}
	f.finder.asked = nil
	if err := f.grabs.RetryJob(ctx, fmt.Sprint(failed.ID)); err != nil || len(f.finder.asked) != 0 || len(f.clients.sent) != 1 {
		t.Errorf("RetryJob() error = %v, %d searches, %d sent; want nothing asked nor sent, and no error", err, len(f.finder.asked), len(f.clients.sent))
	}
}

// When places are few, what the library misses is looked for before what it
// would upgrade, whichever media comes first.
func TestTheScheduledSearchLooksForWhatIsMissingFirst(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newLimitFixture(t, 1)
	released := f.now.at.AddDate(-2, 0, 0)

	held, err := f.db.CreateMedia(ctx, mustMedia(t, core.TitleMetadata{Kind: core.MediaKindMovie, TMDBID: 603, Title: "The Matrix", ReleaseDate: released}, f.now.at))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.SaveMediaFile(ctx, core.MediaFile{
		MediaID: held.ID, UnitID: held.Units[0].ID, VersionID: held.Versions[0].ID, RootFolderID: 1,
		Path: "The Matrix (1999)/The Matrix (1999).mkv", Size: 1, Quality: core.QualityWebDL720p, Revision: 1, ImportedAt: f.now.at,
	}); err != nil {
		t.Fatal(err)
	}
	missing, err := f.db.CreateMedia(ctx, mustMedia(t, core.TitleMetadata{Kind: core.MediaKindMovie, TMDBID: 604, Title: "Dune", ReleaseDate: released}, f.now.at))
	if err != nil {
		t.Fatal(err)
	}
	for _, media := range []core.Media{held, missing} {
		f.finder.byUnit[media.Units[0].ID] = answeredSearch(f.release(media, media.Units[0].ID, media.Title+".1080p.BluRay"))
	}

	f.sweep(t)
	if len(f.finder.asked) != 1 || f.finder.asked[0].MediaID != missing.ID || len(f.clients.sent) != 1 {
		t.Errorf("searched %+v, %d sent; want the missing film taken first, then the client full", f.finder.asked, len(f.clients.sent))
	}
}
