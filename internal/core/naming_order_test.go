package core_test

import (
	"testing"

	"github.com/Tsuky44/sorraa/internal/core"
)

// blueBox is a series TMDb airs as one season of 34 episodes, which
// streaming platforms split in two: its "Seasons" episode group puts
// episodes 26 to 34 in a season 2.
func blueBox(groupID string) core.Media {
	media := core.Media{Kind: core.MediaKindSeries, Title: "Blue Box", Year: 2024, EpisodeGroupID: groupID}
	seasons := core.EpisodeGroup{ID: "seasons", Name: "Seasons"}
	for episode := 1; episode <= 34; episode++ {
		media.Units = append(media.Units, core.Unit{
			ID: int64(episode), Kind: core.UnitKindEpisode, SeasonNumber: 1, EpisodeNumber: episode, Title: "Episode title",
		})
		mapping := core.EpisodeMapping{GroupSeason: 1, GroupEpisode: episode, Season: 1, Episode: episode}
		if episode > 25 {
			mapping.GroupSeason, mapping.GroupEpisode = 2, episode-25
		}
		seasons.Entries = append(seasons.Entries, mapping)
	}
	media.Units = append(media.Units, core.Unit{ID: 100, Kind: core.UnitKindEpisode, SeasonNumber: 0, EpisodeNumber: 1, Title: "Recap"})
	media.EpisodeGroups = []core.EpisodeGroup{seasons}

	return media
}

func blueBoxEpisode(media core.Media, season, episode int) core.Unit {
	for _, unit := range media.Units {
		if unit.Kind == core.UnitKindEpisode && unit.SeasonNumber == season && unit.EpisodeNumber == episode {
			return unit
		}
	}

	return core.Unit{}
}

func TestNamingFollowsTheEpisodeOrderOfTheSeries(t *testing.T) {
	t.Parallel()
	naming := core.DefaultNaming()
	facts := core.FileFacts{Quality: core.QualityWebDL1080p, Extension: ".mkv"}
	untitled := func(media core.Media, season, episode int) core.Unit {
		unit := blueBoxEpisode(media, season, episode)
		unit.Title = ""

		return unit
	}

	tests := []struct {
		name     string
		media    core.Media
		episodes func(core.Media) []core.Unit
		want     string
	}{
		{
			"the aired order keeps the numbers of TMDb",
			blueBox(""),
			func(m core.Media) []core.Unit { return []core.Unit{blueBoxEpisode(m, 1, 30)} },
			"Blue Box (2024)/Season 01/Blue Box - S01E30 - Episode title WEB-DL-1080p.mkv",
		},
		{
			"an episode group gives its season and its number",
			blueBox("seasons"),
			func(m core.Media) []core.Unit { return []core.Unit{blueBoxEpisode(m, 1, 30)} },
			"Blue Box (2024)/Season 02/Blue Box - S02E05 - Episode title WEB-DL-1080p.mkv",
		},
		{
			"an episode the group leaves in its first season",
			blueBox("seasons"),
			func(m core.Media) []core.Unit { return []core.Unit{blueBoxEpisode(m, 1, 25)} },
			"Blue Box (2024)/Season 01/Blue Box - S01E25 - Episode title WEB-DL-1080p.mkv",
		},
		{
			"two episodes in one file",
			blueBox("seasons"),
			func(m core.Media) []core.Unit { return []core.Unit{blueBoxEpisode(m, 1, 26), blueBoxEpisode(m, 1, 27)} },
			"Blue Box (2024)/Season 02/Blue Box - S02E01-E02 - Episode title + Episode title WEB-DL-1080p.mkv",
		},
		{
			"an episode without title is named by its number in the group",
			blueBox("seasons"),
			func(m core.Media) []core.Unit { return []core.Unit{untitled(m, 1, 34)} },
			"Blue Box (2024)/Season 02/Blue Box - S02E09 - Episode 9 WEB-DL-1080p.mkv",
		},
		{
			"a special the group does not list stays a special",
			blueBox("seasons"),
			func(m core.Media) []core.Unit { return []core.Unit{blueBoxEpisode(m, 0, 1)} },
			"Blue Box (2024)/Specials/Blue Box - S00E01 - Recap WEB-DL-1080p.mkv",
		},
		{
			"a group the media does not have is the aired order",
			blueBox("gone"),
			func(m core.Media) []core.Unit { return []core.Unit{blueBoxEpisode(m, 1, 30)} },
			"Blue Box (2024)/Season 01/Blue Box - S01E30 - Episode title WEB-DL-1080p.mkv",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := naming.EpisodePath(tt.media, tt.episodes(tt.media), facts); got != tt.want {
				t.Errorf("EpisodePath() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestRenamingATitleFollowsTheEpisodeOrder(t *testing.T) {
	t.Parallel()
	media := blueBox("seasons")
	before := blueBoxEpisode(media, 1, 30)
	before.Title = ""
	after := blueBoxEpisode(media, 1, 30)
	after.Title = "Pilot"

	got, renamed := core.RenamedEpisodePath(
		"Blue Box (2024)/Season 02/Blue Box - S02E05 - Episode 5.mkv", media, []core.Unit{before}, []core.Unit{after},
	)
	if want := "Blue Box (2024)/Season 02/Blue Box - S02E05 - Pilot.mkv"; got != want || !renamed {
		t.Errorf("RenamedEpisodePath() = %q, %v; want %q, true", got, renamed, want)
	}
}

func TestOrderNumbersOfASeason(t *testing.T) {
	t.Parallel()
	split := blueBox("seasons")
	season := core.Unit{Kind: core.UnitKindSeason, SeasonNumber: 1}
	if _, ok := split.OrderSeason(season); ok {
		t.Error("OrderSeason() of a season the group splits in two is known; want unknown")
	}

	whole := blueBox("seasons")
	for i := range whole.EpisodeGroups[0].Entries {
		whole.EpisodeGroups[0].Entries[i].GroupSeason = 3
	}
	if got, ok := whole.OrderSeason(season); !ok || got != 3 {
		t.Errorf("OrderSeason() = %d, %v; want 3, true", got, ok)
	}

	if got, ok := blueBox("").OrderSeason(season); !ok || got != 1 {
		t.Errorf("OrderSeason() in the aired order = %d, %v; want 1, true", got, ok)
	}
}
