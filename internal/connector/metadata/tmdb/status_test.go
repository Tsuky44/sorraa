package tmdb

import (
	"testing"

	"github.com/Tsuky44/sorraa/internal/core"
)

func TestSeriesStatus(t *testing.T) {
	t.Parallel()

	tests := []struct {
		tmdb string
		want core.SeriesStatus
	}{
		{tmdb: "Ended", want: core.SeriesStatusEnded},
		{tmdb: "Canceled", want: core.SeriesStatusCanceled},
		{tmdb: "Cancelled", want: core.SeriesStatusCanceled},
		{tmdb: " ended ", want: core.SeriesStatusEnded},
		{tmdb: "Returning Series", want: core.SeriesStatusContinuing},
		{tmdb: "In Production", want: core.SeriesStatusContinuing},
		{tmdb: "", want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.tmdb, func(t *testing.T) {
			t.Parallel()

			if got := seriesStatus(tt.tmdb); got != tt.want {
				t.Errorf("seriesStatus(%q) = %q, want %q", tt.tmdb, got, tt.want)
			}
		})
	}
}
