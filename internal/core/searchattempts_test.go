package core_test

import (
	"reflect"
	"testing"

	"github.com/Tsuky44/sorraa/internal/core"
)

func TestAttemptsOfAQuery(t *testing.T) {
	t.Parallel()

	season := 2
	film := core.ReleaseQuery{
		Kind: core.MediaKindMovie, Text: "Amelie 2001", IMDBID: "tt0211915", TMDBID: 194,
		OtherTexts: []string{"Le Fabuleux Destin d Amelie Poulain 2001", "amelie 2001", "Die fabelhafte Welt der Amelie 2001", "Amelie from Montmartre 2001"},
	}
	series := core.ReleaseQuery{Kind: core.MediaKindSeries, Text: "Shogun", Season: &season, TVDBID: 392573, IMDBID: "tt2788316"}

	tests := []struct {
		name  string
		query core.ReleaseQuery
		caps  core.IndexerCaps
		want  []core.ReleaseQuery
	}{
		{
			"a film, by the numbers the indexer accepts, then its titles", film,
			core.IndexerCaps{MovieSearch: true, MovieParams: []string{"q", "imdbid"}},
			[]core.ReleaseQuery{
				{Kind: core.MediaKindMovie, IMDBID: "tt0211915"},
				{Kind: core.MediaKindMovie, Text: "Amelie 2001"},
				{Kind: core.MediaKindMovie, Text: "Le Fabuleux Destin d Amelie Poulain 2001"},
				{Kind: core.MediaKindMovie, Text: "Die fabelhafte Welt der Amelie 2001"},
			},
		},
		{
			"a film at an indexer that takes no number", film,
			core.IndexerCaps{MovieSearch: true, MovieParams: []string{"q"}},
			[]core.ReleaseQuery{
				{Kind: core.MediaKindMovie, Text: "Amelie 2001"},
				{Kind: core.MediaKindMovie, Text: "Le Fabuleux Destin d Amelie Poulain 2001"},
				{Kind: core.MediaKindMovie, Text: "Die fabelhafte Welt der Amelie 2001"},
			},
		},
		{
			"a film at an indexer whose capabilities are unknown",
			core.ReleaseQuery{Kind: core.MediaKindMovie, Text: "Amelie 2001", IMDBID: "tt0211915"},
			core.IndexerCaps{},
			[]core.ReleaseQuery{{Kind: core.MediaKindMovie, Text: "Amelie 2001"}},
		},
		{
			"a season, by every number accepted, the season kept", series,
			core.IndexerCaps{TVSearch: true, TVParams: []string{"q", "season", "ep", "tvdbid", "imdbid", "tmdbid"}},
			[]core.ReleaseQuery{
				{Kind: core.MediaKindSeries, Season: &season, TVDBID: 392573, IMDBID: "tt2788316"},
				{Kind: core.MediaKindSeries, Text: "Shogun", Season: &season},
			},
		},
		{
			"the numbers a film search accepts do not count for a series", series,
			core.IndexerCaps{MovieParams: []string{"q", "imdbid"}, TVParams: []string{"q", "season"}},
			[]core.ReleaseQuery{{Kind: core.MediaKindSeries, Text: "Shogun", Season: &season}},
		},
		{
			"the feed is asked as it is",
			core.ReleaseQuery{Recent: true},
			core.IndexerCaps{MovieParams: []string{"q", "imdbid"}},
			[]core.ReleaseQuery{{Recent: true}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := tt.query.Attempts(tt.caps); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Attempts() = %+v\nwant %+v", got, tt.want)
			}
		})
	}
}

func TestANumberAnIndexerStatesConfirmsTheTitle(t *testing.T) {
	t.Parallel()

	wanted := core.Wanted{Kind: core.MediaKindMovie, Titles: []string{"Amélie"}, Year: 2001, IMDBID: "tt0211915", TMDBID: 194}
	tests := []struct {
		name    string
		release core.ReleaseInfo
		want    []core.RejectionReason
	}{
		{"named otherwise, the same IMDb number", core.ReleaseInfo{Title: "Die fabelhafte Welt der Amelie", Year: 2001, IMDBID: "tt0211915"}, nil},
		{"named otherwise, the same TMDb number", core.ReleaseInfo{Title: "Die fabelhafte Welt der Amelie", Year: 2001, TMDBID: 194}, nil},
		{"named otherwise, another number", core.ReleaseInfo{Title: "Die fabelhafte Welt der Amelie", Year: 2001, IMDBID: "tt0000001"}, []core.RejectionReason{core.RejectWrongTitle}},
		{"named otherwise, no number", core.ReleaseInfo{Title: "Die fabelhafte Welt der Amelie", Year: 2001}, []core.RejectionReason{core.RejectWrongTitle}},
		{"named right, another number", core.ReleaseInfo{Title: "Amelie", Year: 2001, IMDBID: "tt0000001"}, nil},
		{"the same number, another year", core.ReleaseInfo{Title: "Amelie", Year: 1990, IMDBID: "tt0211915"}, []core.RejectionReason{core.RejectWrongYear}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			release := tt.release
			release.Source, release.Resolution, release.Revision = core.SourceWebDL, 1080, 1
			decision := core.Decide(core.Target{Profile: hd(t), Wanted: &wanted}, release)
			var got []core.RejectionReason
			for _, rejection := range decision.Rejections {
				got = append(got, rejection.Reason)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Decide() rejected for %v, want %v", got, tt.want)
			}
		})
	}
}

func TestLibraryIndexKnowsAMediaByItsNumber(t *testing.T) {
	t.Parallel()

	index := core.NewLibraryIndex([]core.MediaTitle{
		{ID: 1, Kind: core.MediaKindMovie, Title: "Amélie", Year: 2001, IMDBID: "tt0211915", TMDBID: 194},
		{ID: 2, Kind: core.MediaKindSeries, Title: "Shōgun", Year: 2024, TVDBID: 392573, IMDBID: "tt2788316"},
		{ID: 3, Kind: core.MediaKindMovie, Title: "Dune", Year: 2021, TMDBID: 438631},
	})
	tests := []struct {
		name    string
		release core.ReleaseInfo
		want    []int64
	}{
		{"a film named otherwise, by its IMDb number", core.ReleaseInfo{Title: "Die fabelhafte Welt der Amelie", Year: 2001, IMDBID: "tt0211915"}, []int64{1}},
		{"a series named otherwise, by its TVDB number", core.ReleaseInfo{Title: "Shogun Le Seigneur", Seasons: []int{1}, TVDBID: 392573}, []int64{2}},
		{"a number of a film for an episode", core.ReleaseInfo{Title: "Whatever", Seasons: []int{1}, TMDBID: 438631}, nil},
		{"an unknown number, the title read", core.ReleaseInfo{Title: "Dune", Year: 2021, TMDBID: 1}, []int64{3}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var got []int64
			for _, media := range index.Match(tt.release) {
				got = append(got, media.ID)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Match() = %v, want %v", got, tt.want)
			}
		})
	}
}
