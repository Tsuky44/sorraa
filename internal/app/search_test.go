package app_test

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
	"github.com/Tsuky44/sorraa/internal/store"
)

// fakeLibrary holds the media a search is made for.
type fakeLibrary map[int64]core.Media

func (f fakeLibrary) Media(_ context.Context, id int64) (core.Media, error) {
	media, found := f[id]
	if !found {
		return core.Media{}, core.ErrMediaNotFound
	}

	return media, nil
}

// fakeSearcher answers every search with the same results and remembers
// what it was asked.
type fakeSearcher struct {
	results []app.IndexerResult
	asked   []core.ReleaseQuery
}

func (f *fakeSearcher) Search(_ context.Context, query core.ReleaseQuery) ([]app.IndexerResult, error) {
	f.asked = append(f.asked, query)

	return f.results, nil
}

func newSearch(t *testing.T, searcher *fakeSearcher) *app.Releases {
	t.Helper()

	return newSearchAt(t, searcher, func() time.Time { return time.Date(2026, 10, 9, 12, 0, 0, 0, time.UTC) })
}

func newSearchAt(t *testing.T, searcher *fakeSearcher, now func() time.Time) *app.Releases {
	t.Helper()

	db, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "sorraa.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("close store: %v", err)
		}
	})
	// Profile 1 is the HD 1080p profile every new database has.
	library := fakeLibrary{
		1: {
			ID: 1, Kind: core.MediaKindMovie, Title: "The Matrix", OriginalTitle: "The Matrix", OriginalLanguage: "en", Year: 1999,
			Units:    []core.Unit{{ID: 10, Kind: core.UnitKindMovie}},
			Versions: []core.Version{{ID: 100, Name: "Standard", EffectiveQualityProfileID: 1}},
		},
		2: {
			ID: 2, Kind: core.MediaKindSeries, Title: "Breaking Bad", Year: 2008,
			Units: []core.Unit{
				{ID: 20, Kind: core.UnitKindSeason, SeasonNumber: 1},
				{ID: 21, Kind: core.UnitKindEpisode, SeasonNumber: 1, EpisodeNumber: 1},
			},
			Versions: []core.Version{{ID: 200, Name: "Standard", EffectiveQualityProfileID: 1}},
		},
		3: {ID: 3, Kind: core.MediaKindMovie, Title: "No Profile", Versions: []core.Version{{ID: 300, Name: "Standard"}}},
	}

	return app.NewReleases(db, db, library, searcher, db, now)
}

func TestSearchDecidesOnWhatIndexersOffer(t *testing.T) {
	t.Parallel()

	usenet := core.Indexer{ID: 1, Name: "Usenet"}
	tracker := core.Indexer{ID: 2, Name: "Tracker"}
	older := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	searcher := &fakeSearcher{results: []app.IndexerResult{
		{Indexer: usenet, Releases: []core.Release{
			{IndexerID: 1, Name: "The.Matrix.Reloaded.2003.1080p.BluRay.x264-GRP"},
			{IndexerID: 1, Name: "The.Matrix.1999.720p.WEB-DL.H264-GRP"},
			{IndexerID: 1, Name: "The.Matrix.1999.1080p.BluRay.x264-OLD", PublishedAt: older},
		}},
		{Indexer: tracker, Releases: []core.Release{
			{IndexerID: 2, Name: "The.Matrix.1999.1080p.BluRay.x264-FEW", Seeders: 2, PublishedAt: older.Add(time.Hour)},
			{IndexerID: 2, Name: "The.Matrix.1999.1080p.BluRay.x264-MANY", Seeders: 90},
			{IndexerID: 2, Name: "The.Matrix.1999.DVDRip.XviD-GRP", Seeders: 500},
		}},
		{Indexer: core.Indexer{ID: 3, Name: "Down"}, Failure: core.IndexerFailureUnreachable, Detail: "no answer"},
	}}
	releases := newSearch(t, searcher)

	got, err := releases.Search(context.Background(), app.ReleaseSearchRequest{MediaID: 1})
	if err != nil {
		t.Fatalf("Search() error = %v", err)
	}
	if want := []core.ReleaseQuery{{Kind: core.MediaKindMovie, Text: "The Matrix 1999"}}; !reflect.DeepEqual(searcher.asked, want) {
		t.Errorf("the indexers were asked %+v, want %+v", searcher.asked, want)
	}
	if !reflect.DeepEqual(got.Query, searcher.asked[0]) || len(got.Indexers) != 3 || got.Indexers[2].Failure != core.IndexerFailureUnreachable {
		t.Errorf("Search() = query %+v, indexers %+v; want the query and what each of the 3 indexers answered", got.Query, got.Indexers)
	}

	// The accepted ones first, the best quality first; between equals, the
	// most seeded, then the most recent. Then the rejected ones.
	type line struct {
		name, indexer string
		accepted      bool
		reasons       []core.RejectionReason
	}
	want := []line{
		{"The.Matrix.1999.1080p.BluRay.x264-MANY", "Tracker", true, nil},
		{"The.Matrix.1999.1080p.BluRay.x264-FEW", "Tracker", true, nil},
		{"The.Matrix.1999.1080p.BluRay.x264-OLD", "Usenet", true, nil},
		{"The.Matrix.1999.720p.WEB-DL.H264-GRP", "Usenet", true, nil},
		{"The.Matrix.Reloaded.2003.1080p.BluRay.x264-GRP", "Usenet", false, []core.RejectionReason{core.RejectWrongTitle, core.RejectWrongYear}},
		{"The.Matrix.1999.DVDRip.XviD-GRP", "Tracker", false, []core.RejectionReason{core.RejectQualityNotAccepted}},
	}
	var lines []line
	for _, found := range got.Releases {
		var reasons []core.RejectionReason
		for _, rejection := range found.Decision.Rejections {
			reasons = append(reasons, rejection.Reason)
		}
		lines = append(lines, line{found.Release.Name, found.Indexer, found.Decision.Accepted, reasons})
	}
	if !reflect.DeepEqual(lines, want) {
		t.Errorf("Search() releases = %+v\nwant %+v", lines, want)
	}
	if got.Releases[0].Info.Title != "The Matrix" || got.Releases[0].Info.Resolution != 1080 {
		t.Errorf("first release was read as %+v, want its title and resolution", got.Releases[0].Info)
	}
}

func TestSearchAsksForThePartOfASeries(t *testing.T) {
	t.Parallel()
	searcher := &fakeSearcher{results: []app.IndexerResult{{Indexer: core.Indexer{ID: 1, Name: "Usenet"}, Releases: []core.Release{
		{IndexerID: 1, Name: "Breaking.Bad.S01E01.1080p.BluRay.x264-GRP"},
		{IndexerID: 1, Name: "Breaking.Bad.S01E02.1080p.BluRay.x264-GRP"},
	}}}}
	releases := newSearch(t, searcher)
	ctx := context.Background()
	one := 1

	episode, err := releases.Search(ctx, app.ReleaseSearchRequest{MediaID: 2, UnitID: 21, VersionID: 200})
	if err != nil {
		t.Fatalf("Search(episode) error = %v", err)
	}
	if want := (core.ReleaseQuery{Kind: core.MediaKindSeries, Text: "Breaking Bad", Season: &one, Episode: &one}); !reflect.DeepEqual(episode.Query, want) {
		t.Errorf("Search(episode) asked %+v, want %+v", episode.Query, want)
	}
	if len(episode.Releases) != 2 || !episode.Releases[0].Decision.Accepted || episode.Releases[1].Decision.Rejections[0].Reason != core.RejectWrongUnit {
		t.Errorf("Search(episode) = %+v, want the episode accepted and the other one rejected as the wrong unit", episode.Releases)
	}

	season, err := releases.Search(ctx, app.ReleaseSearchRequest{MediaID: 2, UnitID: 20})
	if err != nil || season.Query.Season == nil || *season.Query.Season != 1 || season.Query.Episode != nil {
		t.Errorf("Search(season) asked %+v, %v; want season 1 and no episode", season.Query, err)
	}
	if len(season.Releases) != 2 || !season.Releases[0].Decision.Accepted || !season.Releases[1].Decision.Accepted {
		t.Errorf("Search(season) = %+v, want both episodes of the season accepted", season.Releases)
	}

	whole, err := releases.Search(ctx, app.ReleaseSearchRequest{MediaID: 2})
	if err != nil || whole.Query.Season != nil || whole.Query.Text != "Breaking Bad" {
		t.Errorf("Search(series) asked %+v, %v; want the title alone", whole.Query, err)
	}

	for name, tt := range map[string]struct {
		request app.ReleaseSearchRequest
		want    error
	}{
		"an unknown media":           {app.ReleaseSearchRequest{MediaID: 42}, core.ErrMediaNotFound},
		"a unit of another media":    {app.ReleaseSearchRequest{MediaID: 2, UnitID: 10}, core.ErrUnitNotFound},
		"a version of another media": {app.ReleaseSearchRequest{MediaID: 2, VersionID: 100}, core.ErrVersionNotFound},
		"a version without profile":  {app.ReleaseSearchRequest{MediaID: 3}, core.ErrQualityProfileNotFound},
	} {
		if _, err := releases.Search(ctx, tt.request); !errors.Is(err, tt.want) {
			t.Errorf("Search(%s) error = %v, want %v", name, err, tt.want)
		}
	}
}

func TestAFoundReleaseIsKnownForHalfAnHour(t *testing.T) {
	t.Parallel()
	searcher := &fakeSearcher{results: []app.IndexerResult{{Indexer: core.Indexer{ID: 1, Name: "Tracker"}, Releases: []core.Release{
		{IndexerID: 1, Name: "Breaking.Bad.S01E01.1080p.BluRay.x264-GRP", DownloadURL: "http://tracker.example/1.torrent?passkey=k"},
		{IndexerID: 1, Name: "Breaking.Bad.S01E01.720p.BluRay.x264-GRP"},
	}}}}
	now := &clock{at: time.Date(2026, 10, 9, 12, 0, 0, 0, time.UTC)}
	releases := newSearchAt(t, searcher, now.now)

	search, err := releases.Search(context.Background(), app.ReleaseSearchRequest{MediaID: 2, UnitID: 21})
	if err != nil {
		t.Fatal(err)
	}
	first, second := search.Releases[0], search.Releases[1]
	if first.ID == "" || first.ID == second.ID {
		t.Fatalf("found releases have ids %q and %q, want two different ones", first.ID, second.ID)
	}

	// The release comes back whole: what it was searched for, and where
	// it is downloaded from, which the API never shows.
	found, err := releases.Found(first.ID)
	if err != nil || found.MediaID != 2 || found.MediaKind != core.MediaKindSeries || found.UnitID != 21 || found.VersionID != 200 ||
		found.Indexer != "Tracker" || found.Release.DownloadURL != "http://tracker.example/1.torrent?passkey=k" {
		t.Errorf("Found() = %+v, %v; want the release with what it was searched for", found, err)
	}

	now.at = now.at.Add(29 * time.Minute)
	if _, err := releases.Found(second.ID); err != nil {
		t.Errorf("Found() after 29 minutes error = %v, want the release", err)
	}
	now.at = now.at.Add(time.Minute)
	if _, err := releases.Found(first.ID); !errors.Is(err, core.ErrReleaseExpired) {
		t.Errorf("Found() after 30 minutes error = %v, want %v", err, core.ErrReleaseExpired)
	}
	if _, err := releases.Found("never-given"); !errors.Is(err, core.ErrReleaseExpired) {
		t.Errorf("Found(unknown) error = %v, want %v", err, core.ErrReleaseExpired)
	}
}

func TestASearchRejectsWhatIsOnTheBlocklist(t *testing.T) {
	t.Parallel()
	searcher := &fakeSearcher{results: []app.IndexerResult{{Indexer: core.Indexer{ID: 1, Name: "Tracker"}, Releases: []core.Release{
		{IndexerID: 1, Name: "No.Profile.1080p.BluRay.x264-BAD"},
	}}}}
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
	film, err := core.NewMedia(core.TitleMetadata{Kind: core.MediaKindMovie, TMDBID: 1, Title: "No Profile"}, time.Date(2026, 10, 9, 12, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	media, err := db.CreateMedia(ctx, film)
	if err != nil {
		t.Fatal(err)
	}
	media.Versions[0].EffectiveQualityProfileID = 1
	releases := app.NewReleases(db, db, fakeLibrary{media.ID: media}, searcher, db, time.Now)

	before, err := releases.Search(ctx, app.ReleaseSearchRequest{MediaID: media.ID})
	if err != nil || len(before.Releases) != 1 || !before.Releases[0].Decision.Accepted {
		t.Fatalf("Search() before the block = %+v, %v; want the release accepted", before.Releases, err)
	}
	if err := db.BlockRelease(ctx, core.BlockedRelease{MediaID: media.ID, ReleaseName: "no.profile.1080p.bluray.x264-bad", BlockedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	after, err := releases.Search(ctx, app.ReleaseSearchRequest{MediaID: media.ID})
	if err != nil || len(after.Releases) != 1 || after.Releases[0].Decision.Accepted ||
		after.Releases[0].Decision.Rejections[0].Reason != core.RejectBlocklisted {
		t.Errorf("Search() after the block = %+v, %v; want the release rejected as blocklisted", after.Releases, err)
	}
}
