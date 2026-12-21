package core_test

import (
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
)

func TestAskedAt(t *testing.T) {
	t.Parallel()

	day := func(d int) time.Time { return time.Date(2026, 12, d, 0, 0, 0, 0, time.UTC) }
	const film, first, firstEpisode, second, out, sameDay, later, third, upcoming = 1, 10, 11, 20, 21, 22, 23, 30, 31
	movie := core.Media{Kind: core.MediaKindMovie, Units: []core.Unit{{ID: film, Kind: core.UnitKindMovie, ReleaseDate: day(20)}}}
	season := func(id int64, number int) core.Unit {
		return core.Unit{ID: id, Kind: core.UnitKindSeason, SeasonNumber: number}
	}
	episode := func(id int64, season, number int, released time.Time) core.Unit {
		return core.Unit{ID: id, Kind: core.UnitKindEpisode, SeasonNumber: season, EpisodeNumber: number, ReleaseDate: released}
	}
	series := core.Media{Kind: core.MediaKindSeries, Units: []core.Unit{
		season(first, 1), episode(firstEpisode, 1, 1, time.Time{}),
		season(second, 2), episode(out, 2, 1, day(3)), episode(sameDay, 2, 2, day(10)), episode(later, 2, 3, day(17)),
		season(third, 3), episode(upcoming, 3, 1, day(24)),
	}}
	at := day(10).Add(19*time.Hour + 28*time.Minute)
	asked := func(id int64, at time.Time, seasons ...int) core.Request {
		return core.Request{ID: id, Seasons: seasons, CreatedAt: at}
	}

	tests := []struct {
		name     string
		media    core.Media
		unit     int64
		requests []core.Request
		named    int64
		want     time.Time
	}{
		{name: "nobody asked", media: movie, unit: film},
		{name: "a film, even asked for before it came out", media: movie, unit: film, requests: []core.Request{asked(1, at)}, want: at},
		{name: "a season among those asked for", media: series, unit: first, requests: []core.Request{asked(1, at, 1, 2)}, want: at},
		{name: "a season nobody asked for", media: series, unit: first, requests: []core.Request{asked(1, at, 2)}},
		{name: "an episode with no known date", media: series, unit: firstEpisode, requests: []core.Request{asked(1, at, 1)}, want: at},
		{name: "an episode out when it was asked for", media: series, unit: out, requests: []core.Request{asked(1, at, 2)}, want: at},
		{name: "an episode out that day", media: series, unit: sameDay, requests: []core.Request{asked(1, at, 2)}, want: at},
		{name: "an episode that came out since", media: series, unit: later, requests: []core.Request{asked(1, at, 2)}},
		{name: "a season begun when it was asked for", media: series, unit: second, requests: []core.Request{asked(1, at, 2)}, want: at},
		{name: "a season that came out since", media: series, unit: third, requests: []core.Request{asked(1, at, 3)}},
		{name: "the whole series", media: series, requests: []core.Request{asked(1, at, 2)}, want: at},
		{
			name: "the first who asked", media: series, unit: out, want: at,
			requests: []core.Request{asked(2, at.Add(time.Hour), 2), asked(1, at, 2)},
		},
		{
			name: "the one the message names", media: series, unit: out, named: 2, want: at.Add(time.Hour),
			requests: []core.Request{asked(1, at, 1, 2), asked(2, at.Add(time.Hour), 2)},
		},
		{
			name: "one named that asked for something else", media: series, unit: out, named: 2, want: at,
			requests: []core.Request{asked(1, at, 2), asked(2, at.Add(time.Hour), 1)},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := core.AskedAt(tc.media, tc.unit, tc.requests, tc.named); !got.Equal(tc.want) {
				t.Errorf("AskedAt() = %v, want %v", got, tc.want)
			}
		})
	}
}
