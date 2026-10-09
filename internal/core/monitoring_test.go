package core_test

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
)

// library is a series whose units carry identifiers, as read from the store.
func library() core.Media {
	return core.Media{
		ID: 1, Kind: core.MediaKindSeries,
		Units: []core.Unit{
			{ID: 10, Kind: core.UnitKindSeason, SeasonNumber: 1},
			{ID: 11, Kind: core.UnitKindEpisode, SeasonNumber: 1, EpisodeNumber: 1, ReleaseDate: date(2008, 1, 20)},
			{ID: 12, Kind: core.UnitKindEpisode, SeasonNumber: 1, EpisodeNumber: 2, ReleaseDate: date(2008, 1, 27)},
			{ID: 20, Kind: core.UnitKindSeason, SeasonNumber: 2},
			{ID: 21, Kind: core.UnitKindEpisode, SeasonNumber: 2, EpisodeNumber: 1, ReleaseDate: date(2030, 1, 1)},
			{ID: 22, Kind: core.UnitKindEpisode, SeasonNumber: 2, EpisodeNumber: 2},
		},
	}
}

func TestMonitoringScope(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		unitID  int64
		want    []int64
		wantErr error
	}{
		{name: "an episode is monitored alone", unitID: 12, want: []int64{12}},
		{name: "a season carries its episodes, and only its own", unitID: 10, want: []int64{10, 11, 12}},
		{name: "a unit of another media is not found", unitID: 99, wantErr: core.ErrUnitNotFound},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := library().MonitoringScope(tt.unitID)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("MonitoringScope() error = %v, want %v", err, tt.wantErr)
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("MonitoringScope() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestEvaluateGivesEachUnitItsStatus(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 10, 9, 12, 0, 0, 0, time.UTC)
	media := library()

	got := media.Evaluate(now)

	want := map[int64]core.UnitStatus{
		10: "", // a season has no status of its own
		11: core.UnitStatusMissing,
		12: core.UnitStatusMissing,
		20: "",
		21: core.UnitStatusUpcoming, // airs later
		22: core.UnitStatusUpcoming, // no date yet
	}
	for _, unit := range got.Units {
		if unit.Status != want[unit.ID] {
			t.Errorf("unit %d status = %q, want %q", unit.ID, unit.Status, want[unit.ID])
		}
	}
	if media.Units[1].Status != "" {
		t.Errorf("Evaluate() changed the media it was called on")
	}
}

func TestEvaluateCountsTheReleaseDayAsReleased(t *testing.T) {
	t.Parallel()
	film := core.Media{Units: []core.Unit{{ID: 1, Kind: core.UnitKindMovie, ReleaseDate: date(2026, 10, 9)}}}

	if got := film.Evaluate(time.Date(2026, 10, 9, 0, 0, 0, 0, time.UTC)).Units[0].Status; got != core.UnitStatusMissing {
		t.Errorf("status on the release day = %q, want %q", got, core.UnitStatusMissing)
	}
	if got := film.Evaluate(time.Date(2026, 10, 8, 23, 59, 0, 0, time.UTC)).Units[0].Status; got != core.UnitStatusUpcoming {
		t.Errorf("status the day before = %q, want %q", got, core.UnitStatusUpcoming)
	}
}
