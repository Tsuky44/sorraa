package core_test

import (
	"reflect"
	"testing"

	"github.com/Tsuky44/sorraa/internal/core"
)

func TestLibraryIndexFindsTheMediaOfARelease(t *testing.T) {
	t.Parallel()

	index := core.NewLibraryIndex([]core.MediaTitle{
		{ID: 1, Kind: core.MediaKindMovie, Title: "The Matrix", Year: 1999},
		{ID: 2, Kind: core.MediaKindSeries, Title: "Doctor Who", Year: 2005},
		{ID: 3, Kind: core.MediaKindSeries, Title: "Doctor Who", Year: 1963},
		{ID: 4, Kind: core.MediaKindMovie, Title: "Amélie", OriginalTitle: "Le Fabuleux Destin d'Amélie Poulain", Year: 2001},
		{ID: 5, Kind: core.MediaKindSeries, Title: "The Matrix", Year: 2030},
		{ID: 6, Kind: core.MediaKindMovie, Title: "Dune", Year: 1984},
		{ID: 7, Kind: core.MediaKindMovie, Title: "Dune", Year: 2021},
		{ID: 8, Kind: core.MediaKindSeries, Title: "The Simpsons", AlternativeTitles: []string{"Les Simpson"}, Year: 1989},
		{ID: 9, Kind: core.MediaKindSeries, Title: "Shōgun", Year: 2024},
		{ID: 10, Kind: core.MediaKindMovie, Title: "Rocky II", Year: 1979},
		{ID: 11, Kind: core.MediaKindSeries, Title: "The Office", Year: 2005},
		{ID: 12, Kind: core.MediaKindSeries, Title: "The Tunnel", Year: 2013},
		{ID: 13, Kind: core.MediaKindSeries, Title: "Le Tunnel", Year: 2016},
		{ID: 14, Kind: core.MediaKindMovie, Title: "Les Misérables", Year: 2012},
		{ID: 15, Kind: core.MediaKindSeries, Title: "One Piece", Year: 1999},
	})

	tests := []struct {
		name    string
		release core.ReleaseInfo
		want    []int64
	}{
		{"a film by its title and year", core.ReleaseInfo{Title: "The Matrix", Year: 1999}, []int64{1}},
		{"a film whose release states no year", core.ReleaseInfo{Title: "the matrix"}, []int64{1}},
		{"the series of the same title, for an episode", core.ReleaseInfo{Title: "The Matrix", Seasons: []int{1}, Episodes: []int{1}}, []int64{5}},
		{"a film under its original title, without accents", core.ReleaseInfo{Title: "Le Fabuleux Destin d Amelie Poulain", Year: 2001}, []int64{4}},
		{"two films of the same title, told apart by the year", core.ReleaseInfo{Title: "Dune", Year: 2021}, []int64{7}},
		{"two films of the same title and no year to tell", core.ReleaseInfo{Title: "Dune"}, nil},
		{"a series named with its year", core.ReleaseInfo{Title: "Doctor Who 2005", Seasons: []int{1}}, []int64{2}},
		{"two series of the same title and no year to tell", core.ReleaseInfo{Title: "Doctor Who", Seasons: []int{1}}, nil},
		{"a film of another year", core.ReleaseInfo{Title: "The Matrix", Year: 2021}, nil},
		{"a series under a title of another language", core.ReleaseInfo{Title: "Les Simpson 1989", Seasons: []int{37}}, []int64{8}},
		{"a title the library does not have", core.ReleaseInfo{Title: "Inception", Year: 2010}, nil},
		{"a series written without its macron", core.ReleaseInfo{Title: "Shogun", Seasons: []int{1}}, []int64{9}},
		{"a sequel numbered in Arabic numerals", core.ReleaseInfo{Title: "Rocky 2", Year: 1979}, []int64{10}},
		{"a series named without its article", core.ReleaseInfo{Title: "Office", Seasons: []int{1}}, []int64{11}},
		{"a film named without its French article", core.ReleaseInfo{Title: "Miserables", Year: 2012}, []int64{14}},
		{"a series named with its article, another one without", core.ReleaseInfo{Title: "The Tunnel", Seasons: []int{1}}, []int64{12}},
		{"two series the article alone tells apart, named without", core.ReleaseInfo{Title: "Tunnel", Seasons: []int{1}}, nil},
		{"a name whose title could not be read", core.ReleaseInfo{}, nil},
		{"a series with its year", core.ReleaseInfo{Title: "One Piece", Year: 1999, Seasons: []int{1}, Episodes: []int{8}}, []int64{15}},
		{"a series of the same title from another year", core.ReleaseInfo{Title: "One Piece", Year: 2023, Seasons: []int{1}, Episodes: []int{8}}, nil},
		{"a series without a year", core.ReleaseInfo{Title: "One Piece", Seasons: []int{1}, Episodes: []int{8}}, []int64{15}},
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

func TestUnitsOfARelease(t *testing.T) {
	t.Parallel()

	film := core.Media{Kind: core.MediaKindMovie, Units: []core.Unit{{ID: 10, Kind: core.UnitKindMovie}}}
	series := core.Media{Kind: core.MediaKindSeries, Units: []core.Unit{
		{ID: 20, Kind: core.UnitKindSeason, SeasonNumber: 1},
		{ID: 21, Kind: core.UnitKindEpisode, SeasonNumber: 1, EpisodeNumber: 1},
		{ID: 22, Kind: core.UnitKindEpisode, SeasonNumber: 1, EpisodeNumber: 2},
		{ID: 23, Kind: core.UnitKindEpisode, SeasonNumber: 1, EpisodeNumber: 3},
	}}

	tests := []struct {
		name    string
		media   core.Media
		release core.ReleaseInfo
		want    []int64
	}{
		{"a film", film, core.ReleaseInfo{}, []int64{10}},
		{"an episode", series, core.ReleaseInfo{Seasons: []int{1}, Episodes: []int{2}}, []int64{22}},
		{"several episodes: each of them", series, core.ReleaseInfo{Seasons: []int{1}, Episodes: []int{1, 2}}, []int64{21, 22}},
		{"a range of episodes", series, core.ReleaseInfo{Seasons: []int{1}, Episodes: []int{1, 2, 3}}, []int64{21, 22, 23}},
		{"several episodes, one the series does not have", series, core.ReleaseInfo{Seasons: []int{1}, Episodes: []int{3, 4}}, []int64{23}},
		{"a whole season", series, core.ReleaseInfo{Seasons: []int{1}}, []int64{20}},
		{"an episode the series does not have", series, core.ReleaseInfo{Seasons: []int{1}, Episodes: []int{9}}, nil},
		{"a season the series does not have", series, core.ReleaseInfo{Seasons: []int{4}}, nil},
		{"several seasons at once", series, core.ReleaseInfo{Seasons: []int{1, 2}}, nil},
		{"a film release for a series", series, core.ReleaseInfo{}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var got []int64
			for _, unit := range tt.media.UnitsFor(tt.release) {
				got = append(got, unit.ID)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("UnitsFor() = %v, want %v", got, tt.want)
			}
		})
	}
}
