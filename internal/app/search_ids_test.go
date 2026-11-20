package app_test

import (
	"context"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
	"github.com/Tsuky44/sorraa/internal/store"
)

// A search asks by the numbers of the title and every title it goes by; a
// release the indexer says is for that number is the title, however named.
func TestSearchAsksByTheNumbersAndTheTitlesOfAMedia(t *testing.T) {
	t.Parallel()

	db, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "sorraa.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("close store: %v", err)
		}
	})
	library := fakeLibrary{1: {
		ID: 1, Kind: core.MediaKindMovie, Title: "Amélie", OriginalTitle: "Le Fabuleux Destin d'Amélie Poulain", Year: 2001,
		AlternativeTitles: []string{"Die fabelhafte Welt der Amélie"}, TMDBID: 194, IMDBID: "tt0211915",
		Units:    []core.Unit{{ID: 10, Kind: core.UnitKindMovie}},
		Versions: []core.Version{{ID: 100, Name: "Standard", EffectiveQualityProfileID: 1}},
	}}
	searcher := &fakeSearcher{results: []app.IndexerResult{{Indexer: core.Indexer{ID: 1, Name: "Tracker"}, Releases: []core.Release{
		{IndexerID: 1, Name: "Wunderbare.Welt.2001.1080p.BluRay.x264-GRP", IMDBID: "tt0211915"},
		{IndexerID: 1, Name: "Wunderbare.Welt.2001.1080p.BluRay.x264-OTHER"},
	}}}}
	releases := app.NewReleases(db, db, library, searcher, db, db, func() time.Time { return time.Date(2026, 10, 9, 12, 0, 0, 0, time.UTC) })

	got, err := releases.Search(context.Background(), app.ReleaseSearchRequest{MediaID: 1})
	if err != nil {
		t.Fatalf("Search() error = %v", err)
	}
	want := core.ReleaseQuery{
		Kind: core.MediaKindMovie, Text: "Amelie 2001", IMDBID: "tt0211915", TMDBID: 194,
		OtherTexts: []string{"Le Fabuleux Destin dAmelie Poulain 2001", "Die fabelhafte Welt der Amelie 2001"},
	}
	if !reflect.DeepEqual(searcher.asked, []core.ReleaseQuery{want}) {
		t.Errorf("the indexers were asked %+v\nwant %+v", searcher.asked, want)
	}
	accepted := map[string]bool{}
	for _, release := range got.Releases {
		accepted[release.Release.Name] = release.Decision.Accepted
	}
	if !accepted["Wunderbare.Welt.2001.1080p.BluRay.x264-GRP"] || accepted["Wunderbare.Welt.2001.1080p.BluRay.x264-OTHER"] {
		t.Errorf("accepted %v; want the release the indexer numbers as the film, not the one it does not", accepted)
	}
}

// The feeds recognise a media by the number the indexer states, whatever
// the name says.
func TestRecentKnowsAMediaByItsNumber(t *testing.T) {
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
	film, err := db.CreateMedia(ctx, mustMedia(t, core.TitleMetadata{
		Kind: core.MediaKindMovie, TMDBID: 194, IMDBID: "tt0211915", Title: "Amélie", ReleaseDate: time.Date(2001, 4, 25, 0, 0, 0, 0, time.UTC),
	}, noon))
	if err != nil {
		t.Fatal(err)
	}
	searcher := &fakeSearcher{results: []app.IndexerResult{{Indexer: core.Indexer{ID: 1, Name: "Tracker"}, Releases: []core.Release{
		{IndexerID: 1, Protocol: core.DownloadTorrent, Name: "Wunderbare.Welt.2001.1080p.BluRay.x264-GRP", TMDBID: 194},
		{IndexerID: 1, Protocol: core.DownloadTorrent, Name: "Wunderbare.Welt.2001.1080p.BluRay.x264-OTHER"},
	}}}}
	releases := app.NewReleases(db, db, storedLibrary{db}, searcher, db, db, func() time.Time { return noon })

	found, err := releases.Recent(ctx)
	if err != nil {
		t.Fatalf("Recent() error = %v", err)
	}
	if len(found) != 1 || found[0].MediaID != film.ID || found[0].Release.Name != "Wunderbare.Welt.2001.1080p.BluRay.x264-GRP" {
		t.Errorf("Recent() = %+v; want the release numbered as the film, for it", found)
	}
}
