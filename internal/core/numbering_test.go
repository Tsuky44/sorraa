package core_test

import (
	"reflect"
	"testing"

	"github.com/Tsuky44/sorraa/internal/core"
	"github.com/Tsuky44/sorraa/internal/parser"
)

// read is a release name as the decision engine sees it.
func read(name string) core.ReleaseInfo {
	parsed := parser.Parse(name)

	return core.ReleaseInfo{
		Name: name, Title: parsed.Title, Year: parsed.Year,
		Seasons: parsed.Seasons, Episodes: parsed.Episodes, Absolute: parsed.Absolute,
		Source: core.SourceWebDL, Resolution: 1080, Revision: 1,
	}
}

// anime is a series of two seasons of three episodes, and a special.
func anime() core.Media {
	units := []core.Unit{{ID: 1, Kind: core.UnitKindSeason, SeasonNumber: 0}, {ID: 2, Kind: core.UnitKindEpisode, SeasonNumber: 0, EpisodeNumber: 1}}
	id := int64(10)
	for season := 1; season <= 2; season++ {
		units = append(units, core.Unit{ID: id, Kind: core.UnitKindSeason, SeasonNumber: season})
		id++
		for episode := 1; episode <= 3; episode++ {
			units = append(units, core.Unit{ID: id, Kind: core.UnitKindEpisode, SeasonNumber: season, EpisodeNumber: episode})
			id++
		}
	}

	return core.Media{
		ID: 1, Kind: core.MediaKindSeries, Title: "Attack on Titan", OriginalTitle: "Shingeki no Kyojin",
		Aliases: []string{"L'Attaque des Titans"}, Units: units,
	}
}

func TestAliasesRecogniseReleases(t *testing.T) {
	t.Parallel()

	index := core.NewLibraryIndex([]core.MediaTitle{
		{ID: 1, Kind: core.MediaKindSeries, Title: "Attack on Titan", OriginalTitle: "Shingeki no Kyojin", Aliases: []string{"L'Attaque des Titans", "AoT"}},
		{ID: 2, Kind: core.MediaKindSeries, Title: "Sousou no Frieren", Aliases: []string{"Frieren: Beyond Journey's End"}},
		{ID: 3, Kind: core.MediaKindMovie, Title: "Spirited Away", Aliases: []string{"Sen to Chihiro no Kamikakushi"}, Year: 2001},
	})

	tests := []struct {
		name string
		want []int64
	}{
		{"Attack.on.Titan.S04E01.1080p.WEB-DL.AAC2.0.H.264-GRP", []int64{1}},
		{"Shingeki.no.Kyojin.S04E01.1080p.WEB-DL.AAC2.0.H.264-GRP", []int64{1}},
		{"L.Attaque.des.Titans.S04E01.MULTI.1080p.WEB.H264-GRP", []int64{1}},
		{"AoT.S04E01.1080p.WEB-DL.x264-GRP", []int64{1}},
		{"Frieren.Beyond.Journeys.End.S01E05.1080p.WEB-DL.x264-GRP", []int64{2}},
		{"[SubsPlease] Sousou no Frieren - 28 (1080p) [ABCD1234].mkv", []int64{2}},
		{"Sen.to.Chihiro.no.Kamikakushi.2001.1080p.BluRay.x264-GRP", []int64{3}},
		{"Some.Other.Show.S01E01.1080p.WEB-DL.x264-GRP", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var got []int64
			for _, media := range index.Match(read(tt.name)) {
				got = append(got, media.ID)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Match(%q) = %v, want %v", tt.name, got, tt.want)
			}
		})
	}
}

func TestWantedKnowsTheAliasesOfAMedia(t *testing.T) {
	t.Parallel()

	media := anime()
	wanted := core.Wanted{Kind: core.MediaKindSeries, Titles: media.Titles()}
	decision := core.Decide(core.Target{Profile: hd(t), Wanted: &wanted}, read("L.Attaque.des.Titans.S01E02.MULTI.1080p.WEB.H264-GRP"))
	if !decision.Accepted {
		t.Errorf("a release under an alias was rejected: %+v", decision.Rejections)
	}
}

func TestNormalizeAliases(t *testing.T) {
	t.Parallel()

	got := core.NormalizeAliases(
		[]string{"  AoT ", "aot", "Attack on Titan", "L'Attaque  des Titans", "", "Shingeki no Kyojin", "Attack-on-Titan!"},
		"Attack on Titan", "Shingeki no Kyojin",
	)
	want := []string{"AoT", "L'Attaque des Titans"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("NormalizeAliases() = %v, want %v", got, want)
	}
}

func TestAbsoluteNumberingFindsTheEpisode(t *testing.T) {
	t.Parallel()

	media := anime()
	tests := []struct {
		name   string
		want   core.Unit
		wanted bool
	}{
		{"[Erai-raws] Shingeki no Kyojin - 1 [1080p]", core.Unit{ID: 11}, true},
		{"[Erai-raws] Shingeki no Kyojin - 3 [1080p]", core.Unit{ID: 13}, true},
		{"[Erai-raws] Shingeki no Kyojin - 4 [1080p]", core.Unit{ID: 15}, true},
		{"[Judas] Shingeki no Kyojin - 6v2 [1080p HEVC x265 10bit]", core.Unit{ID: 17}, true},
		{"[Erai-raws] Shingeki no Kyojin - 7 [1080p]", core.Unit{}, false},
		{"Shingeki.no.Kyojin.S02E01.1080p.WEB-DL.x264-GRP", core.Unit{ID: 15}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			unit, ok := media.UnitFor(read(tt.name))
			if ok != tt.wanted || unit.ID != tt.want.ID {
				t.Errorf("UnitFor(%q) = unit %d (%v), want unit %d (%v)", tt.name, unit.ID, ok, tt.want.ID, tt.wanted)
			}
		})
	}
}

func TestAbsoluteNumberOfAnEpisode(t *testing.T) {
	t.Parallel()

	media := anime()
	for _, tt := range []struct {
		id     int64
		want   int
		wanted bool
	}{{11, 1, true}, {15, 4, true}, {17, 6, true}, {2, 0, false}, {10, 0, false}} {
		got, ok := media.AbsoluteNumber(unitOf(media, tt.id))
		if got != tt.want || ok != tt.wanted {
			t.Errorf("AbsoluteNumber(unit %d) = %d, %v; want %d, %v", tt.id, got, ok, tt.want, tt.wanted)
		}
	}
}

func unitOf(media core.Media, id int64) core.Unit {
	for _, unit := range media.Units {
		if unit.ID == id {
			return unit
		}
	}

	return core.Unit{}
}

func TestWantedAcceptsAnAbsoluteNumberedRelease(t *testing.T) {
	t.Parallel()

	media := anime()
	four := 4
	wanted := core.Wanted{Kind: core.MediaKindSeries, Titles: media.Titles(), Season: number(2), Episode: number(1), Absolute: &four}
	tests := []struct {
		name string
		want bool
	}{
		{"[Erai-raws] Shingeki no Kyojin - 4 [1080p]", true},
		{"[Erai-raws] Shingeki no Kyojin - 5 [1080p]", false},
		{"Shingeki.no.Kyojin.S02E01.1080p.WEB-DL.x264-GRP", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			decision := core.Decide(core.Target{Profile: hd(t), Wanted: &wanted}, read(tt.name))
			if decision.Accepted != tt.want {
				t.Errorf("Accepted = %v, want %v (%+v)", decision.Accepted, tt.want, decision.Rejections)
			}
		})
	}
}

// withProductionOrder numbers the anime the way a release group that
// follows another order does: three episodes of season 1 move to season 2.
func withProductionOrder() core.Media {
	media := anime()
	media.EpisodeGroupID = "prod"
	media.EpisodeGroups = []core.EpisodeGroup{{ID: "prod", Name: "Production order", Entries: []core.EpisodeMapping{
		{GroupSeason: 1, GroupEpisode: 1, Season: 1, Episode: 1},
		{GroupSeason: 1, GroupEpisode: 2, Season: 1, Episode: 2},
		{GroupSeason: 2, GroupEpisode: 1, Season: 1, Episode: 3},
		{GroupSeason: 2, GroupEpisode: 2, Season: 2, Episode: 1},
		{GroupSeason: 2, GroupEpisode: 3, Season: 2, Episode: 2},
		{GroupSeason: 2, GroupEpisode: 4, Season: 2, Episode: 3},
	}}}

	return media
}

func TestEpisodeGroupMapsReleasesToAiredEpisodes(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		media  core.Media
		want   int64
		wanted bool
	}{
		{"Shingeki.no.Kyojin.S01E03.1080p.WEB-DL.x264-GRP", anime(), 13, true},
		// The production order has no third episode in its first season.
		{"Shingeki.no.Kyojin.S01E03.1080p.WEB-DL.x264-GRP", withProductionOrder(), 0, false},
		{"Shingeki.no.Kyojin.S02E01.1080p.WEB-DL.x264-GRP", withProductionOrder(), 13, true},
		{"Shingeki.no.Kyojin.S02E04.1080p.WEB-DL.x264-GRP", withProductionOrder(), 17, true},
		{"Shingeki.no.Kyojin.S01E01.1080p.WEB-DL.x264-GRP", withProductionOrder(), 11, true},
		{"Shingeki.no.Kyojin.S02E05.1080p.WEB-DL.x264-GRP", withProductionOrder(), 0, false},
		// A season that gathers episodes of two aired seasons names no unit.
		{"Shingeki.no.Kyojin.S02.1080p.WEB-DL.x264-GRP", withProductionOrder(), 0, false},
		{"Shingeki.no.Kyojin.S01.1080p.WEB-DL.x264-GRP", withProductionOrder(), 0, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			unit, ok := tt.media.UnitFor(read(tt.name))
			if ok != tt.wanted || unit.ID != tt.want {
				t.Errorf("UnitFor(%q) = unit %d (%v), want %d (%v)", tt.name, unit.ID, ok, tt.want, tt.wanted)
			}
		})
	}
}

func TestEpisodeGroupGivesTheNumbersAReleaseCarries(t *testing.T) {
	t.Parallel()

	media := withProductionOrder()
	season, episode := media.ReleaseNumbers(core.Unit{SeasonNumber: 1, EpisodeNumber: 3})
	if season != 2 || episode != 1 {
		t.Errorf("ReleaseNumbers(S01E03) = S%02dE%02d, want S02E01", season, episode)
	}
	season, episode = media.ReleaseNumbers(core.Unit{SeasonNumber: 0, EpisodeNumber: 1})
	if season != 0 || episode != 1 {
		t.Errorf("ReleaseNumbers(special) = S%02dE%02d, want S00E01", season, episode)
	}
}
