package core_test

import (
	"testing"

	"github.com/Tsuky44/sorraa/internal/core"
)

func TestRequestProgress(t *testing.T) {
	t.Parallel()

	episodes := func(season int, statuses ...core.UnitStatus) []core.Unit {
		units := []core.Unit{{ID: int64(season * 100), Kind: core.UnitKindSeason, SeasonNumber: season}}
		for i, status := range statuses {
			units = append(units, core.Unit{
				ID: int64(season*100 + i + 1), Kind: core.UnitKindEpisode, SeasonNumber: season, EpisodeNumber: i + 1, Status: status,
			})
		}

		return units
	}
	join := func(groups ...[]core.Unit) []core.Unit {
		var all []core.Unit
		for _, group := range groups {
			all = append(all, group...)
		}

		return all
	}

	const (
		held     = core.UnitStatusDownloaded
		missing  = core.UnitStatusMissing
		upcoming = core.UnitStatusUpcoming
	)

	tests := []struct {
		name    string
		request core.Request
		units   []core.Unit
		busy    []int64
		want    core.RequestState
		seasons []core.RequestState
	}{
		{
			name:    "a film nothing has moved for is pending",
			request: core.Request{Kind: core.MediaKindMovie},
			units:   []core.Unit{{ID: 1, Kind: core.UnitKindMovie, Status: missing}},
			want:    core.RequestPending,
			seasons: []core.RequestState{core.RequestPending},
		},
		{
			name:    "a film being downloaded is processing",
			request: core.Request{Kind: core.MediaKindMovie},
			units:   []core.Unit{{ID: 1, Kind: core.UnitKindMovie, Status: missing}},
			busy:    []int64{1},
			want:    core.RequestProcessing,
			seasons: []core.RequestState{core.RequestProcessing},
		},
		{
			name:    "a film that is held is available",
			request: core.Request{Kind: core.MediaKindMovie},
			units:   []core.Unit{{ID: 1, Kind: core.UnitKindMovie, Status: held}},
			want:    core.RequestAvailable,
			seasons: []core.RequestState{core.RequestAvailable},
		},
		{
			name:    "a season with every released episode held is available whatever is still to air",
			request: core.Request{Kind: core.MediaKindSeries, Seasons: []int{1}},
			units:   episodes(1, held, held, upcoming),
			want:    core.RequestAvailable,
			seasons: []core.RequestState{core.RequestAvailable},
		},
		{
			name:    "a season of which one episode is held is partial",
			request: core.Request{Kind: core.MediaKindSeries, Seasons: []int{1}},
			units:   episodes(1, held, missing),
			want:    core.RequestPartial,
			seasons: []core.RequestState{core.RequestPartial},
		},
		{
			name:    "a season pack being downloaded is processing",
			request: core.Request{Kind: core.MediaKindSeries, Seasons: []int{1}},
			units:   episodes(1, missing, missing),
			busy:    []int64{100},
			want:    core.RequestProcessing,
			seasons: []core.RequestState{core.RequestProcessing},
		},
		{
			name:    "an episode being downloaded makes its season processing even when another is held",
			request: core.Request{Kind: core.MediaKindSeries, Seasons: []int{1}},
			units:   episodes(1, held, missing),
			busy:    []int64{102},
			want:    core.RequestProcessing,
			seasons: []core.RequestState{core.RequestProcessing},
		},
		{
			name:    "a season with nothing released is pending",
			request: core.Request{Kind: core.MediaKindSeries, Seasons: []int{1}},
			units:   episodes(1, upcoming, upcoming),
			want:    core.RequestPending,
			seasons: []core.RequestState{core.RequestPending},
		},
		{
			name:    "one season served and one pending make the request partial",
			request: core.Request{Kind: core.MediaKindSeries, Seasons: []int{1, 2}},
			units:   join(episodes(1, held, held), episodes(2, missing)),
			want:    core.RequestPartial,
			seasons: []core.RequestState{core.RequestAvailable, core.RequestPending},
		},
		{
			name:    "one season being downloaded makes the request processing",
			request: core.Request{Kind: core.MediaKindSeries, Seasons: []int{1, 2}},
			units:   join(episodes(1, held, held), episodes(2, missing)),
			busy:    []int64{201},
			want:    core.RequestProcessing,
			seasons: []core.RequestState{core.RequestAvailable, core.RequestProcessing},
		},
		{
			name:    "seasons the request did not ask for do not count",
			request: core.Request{Kind: core.MediaKindSeries, Seasons: []int{2}},
			units:   join(episodes(1, missing), episodes(2, held)),
			want:    core.RequestAvailable,
			seasons: []core.RequestState{core.RequestAvailable},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := core.RequestProgress(tt.request, core.Media{ID: 7, Units: tt.units}, tt.busy)
			if err != nil {
				t.Fatalf("RequestProgress() error = %v", err)
			}
			if got.State != tt.want {
				t.Errorf("state = %q, want %q", got.State, tt.want)
			}
			if len(got.Seasons) != len(tt.seasons) {
				t.Fatalf("seasons = %v, want %d of them", got.Seasons, len(tt.seasons))
			}
			for i, season := range got.Seasons {
				if season.State != tt.seasons[i] {
					t.Errorf("season %d state = %q, want %q", season.Season, season.State, tt.seasons[i])
				}
			}
		})
	}
}

func TestRequestProgressRefusesWhatTheMediaLacks(t *testing.T) {
	t.Parallel()

	_, err := core.RequestProgress(core.Request{Kind: core.MediaKindSeries, Seasons: []int{3}}, core.Media{ID: 7}, nil)
	if err == nil {
		t.Fatal("RequestProgress() of a season the media lacks = nil, want an error")
	}
}
