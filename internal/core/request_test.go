package core_test

import (
	"errors"
	"math"
	"reflect"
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

// A request keeps the season numbers it was made with, while the order the
// series follows can change since (ADR 0070): a season the order no longer
// has is served by nothing, and does not fail the request or its listing.
func TestRequestProgressOfASeasonTheOrderLacksIsPending(t *testing.T) {
	t.Parallel()

	got, err := core.RequestProgress(core.Request{Kind: core.MediaKindSeries, Seasons: []int{3}}, core.Media{ID: 7}, nil)
	if err != nil {
		t.Fatalf("RequestProgress() error = %v", err)
	}
	want := core.Progress{State: core.RequestPending, Seasons: []core.SeasonProgress{{Season: 3, State: core.RequestPending}}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("RequestProgress() = %+v, want %+v", got, want)
	}
}

func TestSeasonStatusCountsTheEpisodes(t *testing.T) {
	t.Parallel()

	media := core.Media{ID: 1, Units: []core.Unit{
		{ID: 100, Kind: core.UnitKindSeason, SeasonNumber: 1, Monitored: true},
		{ID: 101, Kind: core.UnitKindEpisode, SeasonNumber: 1, EpisodeNumber: 1, Status: core.UnitStatusDownloaded},
		{ID: 102, Kind: core.UnitKindEpisode, SeasonNumber: 1, EpisodeNumber: 2, Status: core.UnitStatusMissing},
		{ID: 103, Kind: core.UnitKindEpisode, SeasonNumber: 1, EpisodeNumber: 3, Status: core.UnitStatusUpcoming},
	}}

	got, err := core.SeasonStatus(media, 1, nil)
	want := core.SeasonProgress{Season: 1, State: core.RequestPartial, Held: 1, Released: 2, Total: 3, Monitored: true}
	if err != nil || got != want {
		t.Errorf("SeasonStatus() = %+v, %v; want %+v", got, err, want)
	}
	if _, err := core.SeasonStatus(media, 2, nil); err == nil {
		t.Error("SeasonStatus(unknown season) error = nil, want one")
	}
}

func TestDigestIgnoresWhatIsNotAState(t *testing.T) {
	t.Parallel()

	progress := core.Progress{State: core.RequestProcessing, Seasons: []core.SeasonProgress{
		{Season: 1, State: core.RequestProcessing, Held: 1, Released: 3, Total: 3},
		{Season: 2, State: core.RequestPending, Total: 5},
	}}
	more := progress
	more.Seasons = []core.SeasonProgress{{Season: 1, State: core.RequestProcessing, Held: 2, Released: 3, Total: 3}, progress.Seasons[1]}

	if progress.Digest() != more.Digest() {
		t.Errorf("Digest() = %q then %q, want an episode more held to change nothing", progress.Digest(), more.Digest())
	}
	more.Seasons[1].State = core.RequestAvailable
	if progress.Digest() == more.Digest() {
		t.Errorf("Digest() = %q for two different states", progress.Digest())
	}
}

func TestSummariseDownloads(t *testing.T) {
	t.Parallel()

	media := core.Media{Units: []core.Unit{
		{ID: 100, Kind: core.UnitKindSeason, SeasonNumber: 1},
		{ID: 101, Kind: core.UnitKindEpisode, SeasonNumber: 1, EpisodeNumber: 1},
		{ID: 200, Kind: core.UnitKindSeason, SeasonNumber: 2},
	}}
	grabs := []core.Grab{
		{UnitID: 101, Size: 1000, Progress: 0.5, ETA: 90e9, Status: core.GrabDownloading},
		{UnitID: 200, Size: 1000, Progress: 0.1, ETA: 300e9, Status: core.GrabDownloading},
		{UnitID: 100, Size: 2000, Progress: 1, Status: core.GrabCompleted},
		{UnitID: 100, Size: 9000, Progress: 0.2, Status: core.GrabFailed},
		{UnitID: 0, Size: 1000, Progress: 0, Status: core.GrabQueued},
	}

	tests := []struct {
		name    string
		seasons []int
		want    core.DownloadSummary
		found   bool
	}{
		{"season 1, with the grab of the whole media", []int{1}, core.DownloadSummary{Fraction: 0.625, ETA: 90e9}, true},
		{"season 2, with the grab of the whole media", []int{2}, core.DownloadSummary{Fraction: 0.05, ETA: 300e9}, true},
		{"a film asks for every grab", nil, core.DownloadSummary{Fraction: 0.52, ETA: 300e9}, true},
	}
	for _, tt := range tests {
		got, found := core.SummariseDownloads(media, tt.seasons, grabs)
		if math.Abs(got.Fraction-tt.want.Fraction) < 1e-9 {
			got.Fraction = tt.want.Fraction
		}
		if found != tt.found || got != tt.want {
			t.Errorf("%s: SummariseDownloads() = %+v, %v; want %+v, %v", tt.name, got, found, tt.want, tt.found)
		}
	}
	if _, found := core.SummariseDownloads(media, nil, []core.Grab{{Size: 10, Status: core.GrabFailed}, {Size: 10, Status: core.GrabImported}}); found {
		t.Error("SummariseDownloads(only ended grabs) found a download, want none")
	}
}

func TestTitleRefNamesATitleByOneNumber(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		kind core.MediaKind
		ref  core.TitleRef
		want core.TitleRef
		ok   bool
	}{
		{"a TMDb number", core.MediaKindMovie, core.TitleRef{TMDBID: 603}, core.TitleRef{TMDBID: 603}, true},
		{"a TVDB number names a series", core.MediaKindSeries, core.TitleRef{TVDBID: 81189}, core.TitleRef{TVDBID: 81189}, true},
		{"an IMDb number is lower-cased", core.MediaKindMovie, core.TitleRef{IMDBID: " TT0133093 "}, core.TitleRef{IMDBID: "tt0133093"}, true},
		{"no number", core.MediaKindMovie, core.TitleRef{}, core.TitleRef{}, false},
		{"two numbers", core.MediaKindSeries, core.TitleRef{TMDBID: 1, IMDBID: "tt0903747"}, core.TitleRef{}, false},
		{"a TVDB number does not name a film", core.MediaKindMovie, core.TitleRef{TVDBID: 1}, core.TitleRef{}, false},
		{"an IMDb number is tt and digits", core.MediaKindMovie, core.TitleRef{IMDBID: "0133093"}, core.TitleRef{}, false},
		{"a negative number", core.MediaKindMovie, core.TitleRef{TMDBID: -3}, core.TitleRef{}, false},
		{"an unknown kind", core.MediaKind("book"), core.TitleRef{TMDBID: 1}, core.TitleRef{}, false},
	}
	for _, tt := range tests {
		got, err := tt.ref.Normalize(tt.kind)
		if (err == nil) != tt.ok || got != tt.want || (err != nil && !errors.Is(err, core.ErrInvalid)) {
			t.Errorf("%s: Normalize() = %+v, %v; want %+v, ok=%v", tt.name, got, err, tt.want, tt.ok)
		}
	}
}
