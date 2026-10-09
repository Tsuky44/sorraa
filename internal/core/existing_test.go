package core_test

import (
	"reflect"
	"testing"

	"github.com/Tsuky44/sorraa/internal/core"
)

func TestRankTitlesPutsTheTitleOfAFolderFirst(t *testing.T) {
	t.Parallel()

	dune84 := core.TitleMetadata{Kind: core.MediaKindMovie, TMDBID: 841, Title: "Dune", ReleaseDate: date(1984, 12, 14)}
	dune21 := core.TitleMetadata{Kind: core.MediaKindMovie, TMDBID: 438631, Title: "Dune", ReleaseDate: date(2021, 9, 15)}
	part2 := core.TitleMetadata{Kind: core.MediaKindMovie, TMDBID: 693134, Title: "Dune: Part Two", ReleaseDate: date(2024, 2, 27)}
	amelie := core.TitleMetadata{
		Kind: core.MediaKindMovie, TMDBID: 194, Title: "Amélie", OriginalTitle: "Le Fabuleux Destin d'Amélie Poulain", ReleaseDate: date(2001, 4, 25),
	}
	undated := core.TitleMetadata{Kind: core.MediaKindMovie, TMDBID: 7, Title: "Dune"}

	tests := []struct {
		name      string
		found     []core.TitleMetadata
		title     string
		year      int
		want      []int64
		wantExact bool
	}{
		{"the title and the year name one film", []core.TitleMetadata{part2, dune84, dune21}, "Dune", 2021, []int64{438631, 841, 693134}, true},
		{"a year one off is the same film", []core.TitleMetadata{dune84, dune21}, "Dune", 2022, []int64{438631, 841}, true},
		{"the only title of that name, without a year", []core.TitleMetadata{part2, dune21}, "dune", 0, []int64{438631, 693134}, true},
		{"two titles of that name and no year to tell", []core.TitleMetadata{dune84, dune21}, "Dune", 0, []int64{841, 438631}, false},
		{"the title, of another year", []core.TitleMetadata{part2, dune84}, "Dune", 2021, []int64{841, 693134}, false},
		{"the original title, without its accents", []core.TitleMetadata{dune21, amelie}, "Le Fabuleux Destin d Amelie Poulain", 2001, []int64{194, 438631}, true},
		{"a title the source dates no release of", []core.TitleMetadata{undated}, "Dune", 2021, []int64{7}, false},
		{"another title of the right year stays a guess", []core.TitleMetadata{part2, dune21}, "Dunes", 2021, []int64{693134, 438631}, false},
		{"nothing resembling: the order of the source", []core.TitleMetadata{part2, dune84}, "Arrakis", 0, []int64{693134, 841}, false},
		{"nothing found", nil, "Dune", 2021, []int64{}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ranked, exact := core.RankTitles(tt.found, tt.title, tt.year)
			got := make([]int64, 0, len(ranked))
			for _, title := range ranked {
				got = append(got, title.TMDBID)
			}
			if !reflect.DeepEqual(got, tt.want) || exact != tt.wantExact {
				t.Errorf("RankTitles() = %v, exact %v; want %v, exact %v", got, exact, tt.want, tt.wantExact)
			}
		})
	}
}

// importedSeries is a series as the metadata source gives it: specials, a
// season of two episodes and a season of one.
func importedSeries(t *testing.T) core.Media {
	t.Helper()

	media, err := core.NewMedia(core.TitleMetadata{
		Kind: core.MediaKindSeries, TMDBID: 1396, Title: "Breaking Bad",
		Seasons: []core.SeasonMetadata{
			{Number: 0, Episodes: []core.EpisodeMetadata{{Number: 1}}},
			{Number: 1, Episodes: []core.EpisodeMetadata{{Number: 1}, {Number: 2}}},
			{Number: 2, Episodes: []core.EpisodeMetadata{{Number: 1}}},
		},
	}, date(2026, 10, 10))
	if err != nil {
		t.Fatal(err)
	}

	return media
}

func TestMonitoredAsSaysWhatIsDoneForAnImportedMedia(t *testing.T) {
	t.Parallel()

	// A file was found of the special and of the first episode of season 1.
	held := []core.Unit{
		{Kind: core.UnitKindEpisode, SeasonNumber: 0, EpisodeNumber: 1},
		{Kind: core.UnitKindEpisode, SeasonNumber: 1, EpisodeNumber: 1},
	}
	// The units in order: S00, S00E01, S01, S01E01, S01E02, S02, S02E01.
	tests := []struct {
		mode      core.ImportMonitoring
		wantMedia bool
		wantUnits []bool
	}{
		{core.ImportMonitorNone, false, []bool{false, false, true, true, true, true, true}},
		{core.ImportMonitorExisting, true, []bool{false, true, false, true, false, false, false}},
		{core.ImportMonitorAll, true, []bool{false, false, true, true, true, true, true}},
	}
	for _, tt := range tests {
		t.Run(string(tt.mode), func(t *testing.T) {
			t.Parallel()

			got := importedSeries(t).MonitoredAs(tt.mode, held)
			units := make([]bool, 0, len(got.Units))
			for _, unit := range got.Units {
				units = append(units, unit.Monitored)
			}
			if got.Monitored != tt.wantMedia || !reflect.DeepEqual(units, tt.wantUnits) {
				t.Errorf("MonitoredAs(%s) = media %v, units %v; want media %v, units %v", tt.mode, got.Monitored, units, tt.wantMedia, tt.wantUnits)
			}
		})
	}

	for _, mode := range []core.ImportMonitoring{core.ImportMonitorNone, core.ImportMonitorExisting, core.ImportMonitorAll} {
		if !mode.Valid() {
			t.Errorf("%q.Valid() = false", mode)
		}
	}
	if core.ImportMonitoring("upgrade").Valid() {
		t.Error(`"upgrade".Valid() = true`)
	}
}

func TestASeasonThatAppearsIsNotMonitoredWhenNoneIs(t *testing.T) {
	t.Parallel()

	// Imported to have what is held made better, nothing more.
	stored := storedSeries()
	for i := range stored.Units {
		stored.Units[i].Monitored = stored.Units[i].Kind == core.UnitKindEpisode
	}
	source := sourceSeries()
	source.Seasons = append(source.Seasons, core.SeasonMetadata{
		Number: 2, Title: "Season 2", Episodes: []core.EpisodeMetadata{{Number: 1, Title: "Hello, Ms. Cobel"}},
	})

	got, _, err := stored.Refresh(source)
	if err != nil {
		t.Fatalf("Refresh() error = %v", err)
	}
	for _, unit := range got.Units {
		if unit.SeasonNumber == 2 && unit.Monitored {
			t.Errorf("%s S%02dE%02d is monitored: a new season would be downloaded for a series no season of which is", unit.Kind, unit.SeasonNumber, unit.EpisodeNumber)
		}
	}

	// A series whose seasons are monitored goes on taking the new ones.
	got, _, err = storedSeries().Refresh(source)
	if err != nil {
		t.Fatalf("Refresh() error = %v", err)
	}
	for _, unit := range got.Units {
		if unit.SeasonNumber == 2 && !unit.Monitored {
			t.Errorf("%s S%02dE%02d is not monitored, in a series whose seasons are", unit.Kind, unit.SeasonNumber, unit.EpisodeNumber)
		}
	}
}
