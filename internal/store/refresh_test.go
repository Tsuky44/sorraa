package store_test

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
)

func TestUpdateMediaStoresARefresh(t *testing.T) {
	t.Parallel()
	s := open(t, filepath.Join(t.TempDir(), "sorraa.db"))
	ctx := context.Background()

	created, err := s.CreateMedia(ctx, series(t))
	if err != nil {
		t.Fatalf("CreateMedia() error = %v", err)
	}
	if !created.RefreshedAt.Equal(created.AddedAt) {
		t.Errorf("CreateMedia() refreshed at %v, want the time it was added, %v", created.RefreshedAt, created.AddedAt)
	}
	pilot := created.Units[3]
	// The user stops monitoring the pilot while the refresh is on its way.
	if err := s.SetUnitsMonitored(ctx, created.ID, []int64{pilot.ID}, false); err != nil {
		t.Fatal(err)
	}

	refreshed, _, err := created.Refresh(core.TitleMetadata{
		Kind: core.MediaKindSeries, TMDBID: 1396, Title: "Breaking Bad", Overview: "A chemistry teacher.", PosterPath: "/bb.jpg",
		ReleaseDate: time.Date(2008, 1, 20, 0, 0, 0, 0, time.UTC), SeriesStatus: core.SeriesStatusEnded,
		Seasons: []core.SeasonMetadata{
			{Number: 1, Title: "Season 1", Episodes: []core.EpisodeMetadata{
				{Number: 1, Title: "Pilot", ReleaseDate: time.Date(2008, 1, 21, 0, 0, 0, 0, time.UTC)},
				{Number: 2, Title: "Cat's in the Bag..."},
				{Number: 3, Title: "...And the Bag's in the River"},
			}},
			{Number: 3, Title: "Season 3", Episodes: []core.EpisodeMetadata{{Number: 1, Title: "No Más"}}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	refreshed.RefreshedAt = time.Date(2026, 10, 10, 8, 0, 0, 0, time.UTC)

	refreshed.AlternativeTitles = []string{"Breaking Bad : Le Chimiste"}
	updated, err := s.UpdateMedia(ctx, refreshed)
	if err != nil {
		t.Fatalf("UpdateMedia() error = %v", err)
	}
	for _, unit := range updated.Units {
		if unit.ID == 0 {
			t.Errorf("UpdateMedia() left unit %+v without an identifier", unit)
		}
	}

	got, err := s.Media(ctx, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	// The stored pilot keeps the monitoring the user chose meanwhile.
	want := updated
	want.Units = slices.Clone(updated.Units)
	want.Units[3].Monitored = false
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Media() after UpdateMedia() =\n%+v\nwant\n%+v", got, want)
	}
	if !slices.Equal(got.AlternativeTitles, []string{"Breaking Bad : Le Chimiste"}) {
		t.Errorf("Media() alternative titles = %q, want the one a refresh stored", got.AlternativeTitles)
	}
	if got.Overview != "A chemistry teacher." || len(got.Units) != 10 || !got.RefreshedAt.Equal(refreshed.RefreshedAt) {
		t.Errorf("Media() = %+v, want the new overview, 10 units and the refresh time", got)
	}
	if got.SeriesStatus != core.SeriesStatusEnded {
		t.Errorf("Media() series status = %q, want the one a refresh stored, %q", got.SeriesStatus, core.SeriesStatusEnded)
	}
	if got.Units[3].ReleaseDate.Day() != 21 || got.Units[5].Title != "...And the Bag's in the River" {
		t.Errorf("Media() units = %+v, want the pilot moved to the 21st and the third episode added", got.Units)
	}
}

func TestUpdateMediaOfWhatDoesNotExist(t *testing.T) {
	t.Parallel()
	s := open(t, filepath.Join(t.TempDir(), "sorraa.db"))
	ctx := context.Background()

	media := movie(t, 603, "The Matrix")
	media.ID = 42
	if _, err := s.UpdateMedia(ctx, media); !errors.Is(err, core.ErrMediaNotFound) {
		t.Errorf("UpdateMedia() error = %v, want %v", err, core.ErrMediaNotFound)
	}
	if err := s.MarkMediaRefreshed(ctx, 42, time.Now()); !errors.Is(err, core.ErrMediaNotFound) {
		t.Errorf("MarkMediaRefreshed() error = %v, want %v", err, core.ErrMediaNotFound)
	}
}

func TestMediaDueForRefresh(t *testing.T) {
	t.Parallel()
	s := open(t, filepath.Join(t.TempDir(), "sorraa.db"))
	ctx := context.Background()

	// Three films added at the same time: 10:00 on 2026-10-09.
	var ids []int64
	for i, title := range []string{"One", "Two", "Three"} {
		created, err := s.CreateMedia(ctx, movie(t, int64(600+i), title))
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, created.ID)
	}
	added := time.Date(2026, 10, 9, 10, 0, 0, 0, time.UTC)
	if err := s.MarkMediaRefreshed(ctx, ids[0], added.Add(2*time.Hour)); err != nil {
		t.Fatalf("MarkMediaRefreshed() error = %v", err)
	}

	tests := []struct {
		name   string
		before time.Time
		limit  int
		want   []int64
	}{
		{name: "nothing is due before it was last refreshed", before: added, limit: 10, want: []int64{}},
		{name: "the media refreshed since are left out", before: added.Add(time.Hour), limit: 10, want: []int64{ids[1], ids[2]}},
		{name: "the longest waiting come first", before: added.Add(3 * time.Hour), limit: 10, want: []int64{ids[1], ids[2], ids[0]}},
		{name: "the batch is bounded", before: added.Add(3 * time.Hour), limit: 1, want: []int64{ids[1]}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := s.MediaDueForRefresh(ctx, tt.before, tt.limit)
			if err != nil || !slices.Equal(got, tt.want) {
				t.Errorf("MediaDueForRefresh() = %v, %v; want %v", got, err, tt.want)
			}
		})
	}
}
