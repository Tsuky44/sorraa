package core_test

import (
	"reflect"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
)

func TestSearchTargets(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 10, 9, 12, 0, 0, 0, time.UTC)
	past, future := now.AddDate(-1, 0, 0), now.AddDate(0, 1, 0)

	season := func(id int64, number int) core.Unit {
		return core.Unit{ID: id, Kind: core.UnitKindSeason, SeasonNumber: number, Monitored: true}
	}
	episode := func(id int64, seasonNumber, number int, released time.Time, monitored bool) core.Unit {
		return core.Unit{ID: id, Kind: core.UnitKindEpisode, SeasonNumber: seasonNumber, EpisodeNumber: number, ReleaseDate: released, Monitored: monitored}
	}
	series := core.Media{
		ID: 1, Kind: core.MediaKindSeries, Monitored: true,
		Versions: []core.Version{{ID: 100}},
		Units: []core.Unit{
			season(10, 0), episode(11, 0, 1, past, true), episode(12, 0, 2, past, true),
			season(20, 1), episode(21, 1, 1, past, true), episode(22, 1, 2, past, true), episode(23, 1, 3, past, true),
			season(30, 2), episode(31, 2, 1, past, true), episode(32, 2, 2, past, true), episode(33, 2, 3, future, true),
			season(40, 3), episode(41, 3, 1, past, true), episode(42, 3, 2, past, false),
			season(50, 4), episode(51, 4, 1, future, true),
		},
		// The first episode of season 2 is held.
		Files: []core.MediaFile{{UnitID: 31, VersionID: 100}},
	}
	film := core.Media{
		ID: 2, Kind: core.MediaKindMovie, Monitored: true, Versions: []core.Version{{ID: 200}},
		Units: []core.Unit{{ID: 60, Kind: core.UnitKindMovie, ReleaseDate: past, Monitored: true}},
	}

	tests := []struct {
		name  string
		media core.Media
		busy  []int64
		limit int
		want  []core.SearchTarget
	}{
		{
			// Specials are searched one by one; a season none of whose
			// released episodes is held, as a whole; the others episode
			// by episode; what is not released or not monitored, not at
			// all.
			name: "a series", media: series, limit: 50,
			want: []core.SearchTarget{
				{UnitID: 11},
				{UnitID: 12},
				{UnitID: 20, Season: true},
				{UnitID: 32},
				{UnitID: 41},
			},
		},
		{
			name: "what is already being downloaded is left alone", media: series, busy: []int64{20, 12}, limit: 50,
			want: []core.SearchTarget{{UnitID: 11}, {UnitID: 32}, {UnitID: 41}},
		},
		{
			name: "an episode of a whole season being downloaded turns the season into episodes", media: series, busy: []int64{22}, limit: 50,
			want: []core.SearchTarget{{UnitID: 11}, {UnitID: 12}, {UnitID: 21}, {UnitID: 23}, {UnitID: 32}, {UnitID: 41}},
		},
		{name: "no more than asked", media: series, limit: 2, want: []core.SearchTarget{{UnitID: 11}, {UnitID: 12}}},
		{name: "a film", media: film, limit: 50, want: []core.SearchTarget{{UnitID: 60}}},
		{name: "a film being downloaded", media: film, busy: []int64{60}, limit: 50},
		{name: "a film grabbed as the whole media", media: film, busy: []int64{0}, limit: 50},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := tt.media.SearchTargets(tt.media.Versions[0].ID, tt.busy, now, tt.limit); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("SearchTargets() = %+v\nwant %+v", got, tt.want)
			}
		})
	}

	held := film
	held.Files = []core.MediaFile{{UnitID: 60, VersionID: 200}}
	unmonitored := film
	unmonitored.Monitored = false
	upcoming := film
	upcoming.Units = []core.Unit{{ID: 60, Kind: core.UnitKindMovie, ReleaseDate: future, Monitored: true}}
	for name, media := range map[string]core.Media{"a film that is held": held, "a media that is not monitored": unmonitored, "a film not released yet": upcoming} {
		if got := media.SearchTargets(200, nil, now, 50); len(got) != 0 {
			t.Errorf("SearchTargets(%s) = %+v, want nothing to search", name, got)
		}
	}
}
