package app_test

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
)

// fakeTitles answers every title search with the same titles, or fails,
// and counts the searches.
type fakeTitles struct {
	found []core.TitleMetadata
	err   error
	asked int
}

func (f *fakeTitles) Search(_ context.Context, _ core.MediaKind, _ string) ([]core.TitleMetadata, error) {
	f.asked++

	return f.found, f.err
}

// dune2021 is the film searched for; dune1984 the earlier one of its title.
var (
	dune2021 = core.TitleMetadata{Kind: core.MediaKindMovie, TMDBID: 438631, Title: "Dune"}
	dune1984 = core.TitleMetadata{Kind: core.MediaKindMovie, TMDBID: 841, Title: "Dune"}
)

func TestASearchWaitsPastAFilmWithoutYearWhenItsTitleHasAHomonym(t *testing.T) {
	t.Parallel()

	library := fakeLibrary{1: {
		ID: 1, Kind: core.MediaKindMovie, Title: "Dune", Year: 2021, TMDBID: 438631,
		Units:    []core.Unit{{ID: 10, Kind: core.UnitKindMovie}},
		Versions: []core.Version{{ID: 100, Name: "Standard", EffectiveQualityProfileID: 1}},
	}}
	searcher := func() *fakeSearcher {
		return &fakeSearcher{results: []app.IndexerResult{{Indexer: core.Indexer{ID: 1, Name: "Tracker"}, Releases: []core.Release{
			{IndexerID: 1, Name: "Dune.FRENCH.1080p.BluRay.x264-GRP"},
			{IndexerID: 1, Name: "Dune.2021.FRENCH.1080p.BluRay.x264-GRP"},
		}}}}
	}
	verdicts := func(t *testing.T, releases *app.Releases) map[string][]core.RejectionReason {
		t.Helper()

		got, err := releases.Search(context.Background(), app.ReleaseSearchRequest{MediaID: 1})
		if err != nil {
			t.Fatalf("Search() error = %v", err)
		}
		out := map[string][]core.RejectionReason{}
		for _, found := range got.Releases {
			reasons := []core.RejectionReason{}
			for _, rejection := range found.Decision.Rejections {
				reasons = append(reasons, rejection.Reason)
			}
			out[found.Release.Name] = reasons
		}

		return out
	}
	taken := map[string][]core.RejectionReason{"Dune.FRENCH.1080p.BluRay.x264-GRP": {}, "Dune.2021.FRENCH.1080p.BluRay.x264-GRP": {}}
	waited := map[string][]core.RejectionReason{
		"Dune.FRENCH.1080p.BluRay.x264-GRP":      {core.RejectYearUnknown},
		"Dune.2021.FRENCH.1080p.BluRay.x264-GRP": {},
	}

	tests := []struct {
		name   string
		titles *fakeTitles
		want   map[string][]core.RejectionReason
	}{
		{"the title is the film's alone", &fakeTitles{found: []core.TitleMetadata{dune2021}}, taken},
		{"an earlier film has the title", &fakeTitles{found: []core.TitleMetadata{dune2021, dune1984}}, waited},
		{"the metadata source cannot be asked", &fakeTitles{err: errors.New("unreachable")}, waited},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			db := openStore(t)
			releases := app.NewReleases(db, db, library, searcher(), db, db, time.Now).WithHomonymSearch(tt.titles)
			if got := verdicts(t, releases); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Search() = %v, want %v", got, tt.want)
			}
		})
	}

	// The answer of the source is kept a while; a failure is asked again.
	titles := &fakeTitles{found: []core.TitleMetadata{dune2021, dune1984}}
	db := openStore(t)
	releases := app.NewReleases(db, db, library, searcher(), db, db, time.Now).WithHomonymSearch(titles)
	verdicts(t, releases)
	verdicts(t, releases)
	if titles.asked != 1 {
		t.Errorf("the metadata source was asked %d times for two searches, want once", titles.asked)
	}
}
