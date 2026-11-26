package core_test

import (
	"errors"
	"reflect"
	"testing"

	"github.com/Tsuky44/sorraa/internal/core"
)

// storedSeries is a series as the library holds it: season 1 with two
// episodes, the second one unmonitored by the user.
func storedSeries() core.Media {
	return core.Media{
		ID: 9, Kind: core.MediaKindSeries, Title: "Severance", OriginalTitle: "Severance", Year: 2022,
		Overview: "Old overview.", PosterPath: "/old.jpg", TMDBID: 95396, Monitored: true,
		AddedAt: date(2026, 1, 1),
		Units: []core.Unit{
			{ID: 1, Kind: core.UnitKindSeason, SeasonNumber: 1, Title: "Season 1", ReleaseDate: date(2022, 2, 18), Monitored: true},
			{ID: 2, Kind: core.UnitKindEpisode, SeasonNumber: 1, EpisodeNumber: 1, Title: "Good News About Hell", ReleaseDate: date(2022, 2, 18), Monitored: true},
			{ID: 3, Kind: core.UnitKindEpisode, SeasonNumber: 1, EpisodeNumber: 2, Title: "TBA", ReleaseDate: date(2022, 2, 25), Monitored: false},
		},
		Versions: []core.Version{{ID: 4, Name: core.DefaultVersionName, RootFolderID: 2}},
	}
}

// sourceSeries is what the source says of storedSeries when nothing moved.
func sourceSeries() core.TitleMetadata {
	return core.TitleMetadata{
		Kind: core.MediaKindSeries, TMDBID: 95396, Title: "Severance", OriginalTitle: "Severance",
		Overview: "Old overview.", PosterPath: "/old.jpg", ReleaseDate: date(2022, 2, 18),
		Seasons: []core.SeasonMetadata{{
			Number: 1, Title: "Season 1", ReleaseDate: date(2022, 2, 18),
			Episodes: []core.EpisodeMetadata{
				{Number: 1, Title: "Good News About Hell", ReleaseDate: date(2022, 2, 18)},
				{Number: 2, Title: "TBA", ReleaseDate: date(2022, 2, 25)},
			},
		}},
	}
}

func TestMediaRefreshWithoutChange(t *testing.T) {
	t.Parallel()

	got, changes, err := storedSeries().Refresh(sourceSeries())
	if err != nil {
		t.Fatalf("Refresh() error = %v", err)
	}
	if len(changes) != 0 {
		t.Errorf("Refresh() changes = %+v, want none", changes)
	}
	if want := storedSeries(); !reflect.DeepEqual(got, want) {
		t.Errorf("Refresh() = %+v, want the media as it was: %+v", got, want)
	}
}

func TestMediaRefreshDetectsChanges(t *testing.T) {
	t.Parallel()

	source := sourceSeries()
	source.Overview = "New overview."
	source.PosterPath = "/new.jpg"
	source.Seasons[0].Episodes[1] = core.EpisodeMetadata{Number: 2, Title: "Half Loop", ReleaseDate: date(2022, 3, 4)}
	source.Seasons[0].Episodes = append(source.Seasons[0].Episodes, core.EpisodeMetadata{Number: 3, Title: "In Perpetuity"})
	source.Seasons = append(source.Seasons,
		core.SeasonMetadata{Number: 2, Title: "Season 2", Episodes: []core.EpisodeMetadata{{Number: 1, Title: "Hello, Ms. Cobel", ReleaseDate: date(2025, 1, 17)}}},
		core.SeasonMetadata{Number: 0, Title: "Specials", Episodes: []core.EpisodeMetadata{{Number: 1, Title: "Recap"}}},
	)

	got, changes, err := storedSeries().Refresh(source)
	if err != nil {
		t.Fatalf("Refresh() error = %v", err)
	}

	wantUnits := []core.Unit{
		// Specials arrive unmonitored, as at the first addition.
		{Kind: core.UnitKindSeason, SeasonNumber: 0, Title: "Specials"},
		{Kind: core.UnitKindEpisode, SeasonNumber: 0, EpisodeNumber: 1, Title: "Recap"},
		{ID: 1, Kind: core.UnitKindSeason, SeasonNumber: 1, Title: "Season 1", ReleaseDate: date(2022, 2, 18), Monitored: true},
		{ID: 2, Kind: core.UnitKindEpisode, SeasonNumber: 1, EpisodeNumber: 1, Title: "Good News About Hell", ReleaseDate: date(2022, 2, 18), Monitored: true},
		// The user's choice survives the new title and date.
		{ID: 3, Kind: core.UnitKindEpisode, SeasonNumber: 1, EpisodeNumber: 2, Title: "Half Loop", ReleaseDate: date(2022, 3, 4), Monitored: false},
		// A new episode follows its season.
		{Kind: core.UnitKindEpisode, SeasonNumber: 1, EpisodeNumber: 3, Title: "In Perpetuity", Monitored: true},
		{Kind: core.UnitKindSeason, SeasonNumber: 2, Title: "Season 2", Monitored: true},
		{Kind: core.UnitKindEpisode, SeasonNumber: 2, EpisodeNumber: 1, Title: "Hello, Ms. Cobel", ReleaseDate: date(2025, 1, 17), Monitored: true},
	}
	if !reflect.DeepEqual(got.Units, wantUnits) {
		t.Errorf("Refresh() units =\n%+v\nwant\n%+v", got.Units, wantUnits)
	}
	if got.Overview != "New overview." || got.PosterPath != "/new.jpg" || got.ID != 9 || !got.AddedAt.Equal(date(2026, 1, 1)) {
		t.Errorf("Refresh() = %+v, want the new details on the same media", got)
	}
	if !reflect.DeepEqual(got.Versions, storedSeries().Versions) {
		t.Errorf("Refresh() versions = %+v, want them untouched", got.Versions)
	}

	wantChanges := []core.Change{
		{Kind: core.ChangeDetailsUpdated},
		{Kind: core.ChangeUnitAdded, UnitKind: core.UnitKindSeason, SeasonNumber: 0, Title: "Specials"},
		{Kind: core.ChangeUnitAdded, UnitKind: core.UnitKindEpisode, SeasonNumber: 0, EpisodeNumber: 1, Title: "Recap"},
		{Kind: core.ChangeUnitRenamed, UnitKind: core.UnitKindEpisode, SeasonNumber: 1, EpisodeNumber: 2, Title: "Half Loop"},
		{
			Kind: core.ChangeReleaseDateChanged, UnitKind: core.UnitKindEpisode, SeasonNumber: 1, EpisodeNumber: 2, Title: "Half Loop",
			OldReleaseDate: date(2022, 2, 25), NewReleaseDate: date(2022, 3, 4),
		},
		{Kind: core.ChangeUnitAdded, UnitKind: core.UnitKindEpisode, SeasonNumber: 1, EpisodeNumber: 3, Title: "In Perpetuity"},
		{Kind: core.ChangeUnitAdded, UnitKind: core.UnitKindSeason, SeasonNumber: 2, Title: "Season 2"},
		{
			Kind: core.ChangeUnitAdded, UnitKind: core.UnitKindEpisode, SeasonNumber: 2, EpisodeNumber: 1, Title: "Hello, Ms. Cobel",
			NewReleaseDate: date(2025, 1, 17),
		},
	}
	if !reflect.DeepEqual(changes, wantChanges) {
		t.Errorf("Refresh() changes =\n%+v\nwant\n%+v", changes, wantChanges)
	}
}

func TestMediaRefreshKeepsWhatTheSourceDropped(t *testing.T) {
	t.Parallel()

	source := sourceSeries()
	source.Seasons[0].Episodes = source.Seasons[0].Episodes[:1]

	got, changes, err := storedSeries().Refresh(source)
	if err != nil {
		t.Fatalf("Refresh() error = %v", err)
	}
	if len(changes) != 0 || !reflect.DeepEqual(got.Units, storedSeries().Units) {
		t.Errorf("Refresh() = %+v, %+v; want the dropped episode kept, without a change", got.Units, changes)
	}
}

func TestMediaRefreshFilm(t *testing.T) {
	t.Parallel()

	film := core.Media{
		ID: 1, Kind: core.MediaKindMovie, Title: "Dune: Part Three", TMDBID: 1, Monitored: true,
		Units: []core.Unit{{ID: 5, Kind: core.UnitKindMovie, Title: "Dune: Part Three", Monitored: false}},
	}
	release := date(2026, 12, 18)

	got, changes, err := film.Refresh(core.TitleMetadata{Kind: core.MediaKindMovie, TMDBID: 1, Title: "Dune: Part Three", ReleaseDate: release})
	if err != nil {
		t.Fatalf("Refresh() error = %v", err)
	}
	wantUnits := []core.Unit{{ID: 5, Kind: core.UnitKindMovie, Title: "Dune: Part Three", ReleaseDate: release, Monitored: false}}
	if !reflect.DeepEqual(got.Units, wantUnits) || got.Year != 2026 {
		t.Errorf("Refresh() = %+v, want the release date on the same unit and the year 2026", got)
	}
	wantChanges := []core.Change{
		{Kind: core.ChangeDetailsUpdated},
		{Kind: core.ChangeReleaseDateChanged, UnitKind: core.UnitKindMovie, Title: "Dune: Part Three", NewReleaseDate: release},
	}
	if !reflect.DeepEqual(changes, wantChanges) {
		t.Errorf("Refresh() changes = %+v, want %+v", changes, wantChanges)
	}
}

func TestMediaRefreshRefusesAnotherTitle(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		change func(*core.TitleMetadata)
	}{
		{"another TMDb id", func(meta *core.TitleMetadata) { meta.TMDBID = 1 }},
		{"another kind", func(meta *core.TitleMetadata) { meta.Kind = core.MediaKindMovie; meta.Seasons = nil }},
		{"no title", func(meta *core.TitleMetadata) { meta.Title = " " }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			source := sourceSeries()
			tt.change(&source)
			if _, _, err := storedSeries().Refresh(source); !errors.Is(err, core.ErrInvalid) {
				t.Errorf("Refresh() error = %v, want %v", err, core.ErrInvalid)
			}
		})
	}
}

func TestMediaRefreshReadsWhetherASeriesEnded(t *testing.T) {
	t.Parallel()

	source := sourceSeries()
	source.SeriesStatus = core.SeriesStatusEnded

	got, changes, err := storedSeries().Refresh(source)
	if err != nil {
		t.Fatalf("Refresh() error = %v", err)
	}
	if got.SeriesStatus != core.SeriesStatusEnded {
		t.Errorf("Refresh() series status = %q, want %q", got.SeriesStatus, core.SeriesStatusEnded)
	}
	// A new status is a new detail: the refresh has to store it.
	if want := []core.Change{{Kind: core.ChangeDetailsUpdated}}; !reflect.DeepEqual(changes, want) {
		t.Errorf("Refresh() changes = %+v, want %+v", changes, want)
	}
}
