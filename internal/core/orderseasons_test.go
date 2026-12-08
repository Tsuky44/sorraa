package core_test

import (
	"reflect"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
)

// splitSeries is Blue Box at a smaller scale: one aired season of five
// episodes, which its "Seasons" group splits into three and two, as
// streaming platforms do; a special stays out of the group. followsGroup
// chooses that group.
func splitSeries(followsGroup bool) core.Media {
	aired := time.Date(2024, 10, 3, 0, 0, 0, 0, time.UTC)
	units := []core.Unit{
		{ID: 1, Kind: core.UnitKindSeason, SeasonNumber: 0},
		{ID: 2, Kind: core.UnitKindEpisode, SeasonNumber: 0, EpisodeNumber: 1, ReleaseDate: aired},
		{ID: 10, Kind: core.UnitKindSeason, SeasonNumber: 1},
	}
	group := core.EpisodeGroup{ID: "seasons", Name: "Seasons"}
	for episode := 1; episode <= 5; episode++ {
		units = append(units, core.Unit{
			ID: int64(10 + episode), Kind: core.UnitKindEpisode, SeasonNumber: 1, EpisodeNumber: episode,
			ReleaseDate: aired, Monitored: true, Status: core.UnitStatusMissing,
		})
		season, number := 1, episode
		if episode > 3 {
			season, number = 2, episode-3
		}
		group.Entries = append(group.Entries, core.EpisodeMapping{GroupSeason: season, GroupEpisode: number, Season: 1, Episode: episode})
	}
	media := core.Media{ID: 7, Kind: core.MediaKindSeries, Monitored: true, Units: units, EpisodeGroups: []core.EpisodeGroup{group}}
	if followsGroup {
		media.EpisodeGroupID = group.ID
	}

	return media
}

func TestSeasonsAreThoseOfTheOrderTheSeriesFollows(t *testing.T) {
	t.Parallel()

	if got, want := splitSeries(false).Seasons(), []int{0, 1}; !reflect.DeepEqual(got, want) {
		t.Errorf("Seasons() in the aired order = %v, want %v", got, want)
	}
	if got, want := splitSeries(true).Seasons(), []int{0, 1, 2}; !reflect.DeepEqual(got, want) {
		t.Errorf("Seasons() in the group = %v, want %v", got, want)
	}
}

func TestSeasonScopeIsTheEpisodesTheOrderPutsInIt(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		media  core.Media
		season int
		want   []int64
	}{
		{"aired season with its unit", splitSeries(false), 1, []int64{10, 11, 12, 13, 14, 15}},
		{"first season of the group", splitSeries(true), 1, []int64{11, 12, 13}},
		{"second season of the group, a part of the aired one", splitSeries(true), 2, []int64{14, 15}},
		{"specials the group leaves out", splitSeries(true), 0, []int64{1, 2}},
		{"a season the aired order lacks", splitSeries(false), 2, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := tt.media.SeasonScope(tt.season); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("SeasonScope(%d) = %v, want %v", tt.season, got, tt.want)
			}
		})
	}
}

func TestUnitsInSeasonsKeepTheSpreadSeasonOfTheirEpisodes(t *testing.T) {
	t.Parallel()

	var got []int64
	for _, unit := range splitSeries(true).UnitsInSeasons([]int{2}) {
		got = append(got, unit.ID)
	}
	if want := []int64{10, 14, 15}; !reflect.DeepEqual(got, want) {
		t.Errorf("UnitsInSeasons([2]) = %v, want %v", got, want)
	}
}

func TestSeasonStatusOfASeasonOfTheGroup(t *testing.T) {
	t.Parallel()

	media := splitSeries(true)
	media.Units[6].Status = core.UnitStatusDownloaded // S01E04, the group's S02E01

	got, err := core.SeasonStatus(media, 2, nil)
	if err != nil {
		t.Fatalf("SeasonStatus() error = %v", err)
	}
	want := core.SeasonProgress{Season: 2, State: core.RequestPartial, Held: 1, Released: 2, Total: 2, Monitored: true}
	if got != want {
		t.Errorf("SeasonStatus(2) = %+v, want %+v", got, want)
	}

	t.Run("a pack of the aired season under way is working on it", func(t *testing.T) {
		t.Parallel()

		got, err := core.SeasonStatus(media, 2, []int64{10})
		if err != nil || got.State != core.RequestProcessing {
			t.Errorf("SeasonStatus(2) with the aired season busy = %+v, %v, want processing", got, err)
		}
	})
}

func TestASpreadSeasonIsNoPackToLookFor(t *testing.T) {
	t.Parallel()

	version := int64(1)
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	targets := splitSeries(true).SearchTargets(version, nil, now, 50)
	for _, target := range targets {
		if target.Season {
			t.Errorf("SearchTargets() = %+v, want the episodes one by one: no release of one season holds the spread one", targets)
		}
	}
	if aired := splitSeries(false).SearchTargets(version, nil, now, 50); len(aired) == 0 || !aired[0].Season {
		t.Errorf("SearchTargets() in the aired order = %+v, want the season pack first", aired)
	}
}

func TestDownloadsCountForTheSeasonOfTheOrder(t *testing.T) {
	t.Parallel()

	grabs := []core.Grab{{UnitID: 14, Status: core.GrabDownloading, Size: 100, Progress: 0.5}}
	if _, ok := core.SummariseDownloads(splitSeries(true), []int{1}, grabs); ok {
		t.Error("SummariseDownloads(season 1) counts a download of the group's season 2")
	}
	if got, ok := core.SummariseDownloads(splitSeries(true), []int{2}, grabs); !ok || got.Fraction != 0.5 {
		t.Errorf("SummariseDownloads(season 2) = %+v, %v, want half done", got, ok)
	}
}
