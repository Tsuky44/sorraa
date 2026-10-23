package store_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
)

func TestUnitSearchesSurviveARestart(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "sorraa.db")
	ctx := context.Background()
	at := time.Date(2026, 10, 9, 12, 0, 0, 0, time.UTC)

	s := open(t, path)
	film, err := s.CreateMedia(ctx, movie(t, 603, "The Matrix"))
	if err != nil {
		t.Fatal(err)
	}
	unit := film.Units[0].ID
	search := (core.UnitSearch{UnitID: unit}).Failed(at).Failed(at.Add(time.Hour))
	if err := s.SaveUnitSearch(ctx, search); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	s = open(t, path)
	got, err := s.UnitSearches(ctx, film.ID)
	if err != nil || len(got) != 1 || got[unit].Attempts != 2 || !got[unit].NextAt.Equal(at.Add(7*time.Hour)) || !got[unit].LastAt.Equal(at.Add(time.Hour)) {
		t.Fatalf("UnitSearches() = %+v, %v; want two attempts and the next in seven hours", got, err)
	}

	if err := s.ResetUnitSearches(ctx, at.Add(2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if got, _ = s.UnitSearches(ctx, film.ID); !got[unit].NextAt.Equal(at.Add(2 * time.Hour)) {
		t.Errorf("after a reset: %+v, want the wait cut to the reset time", got[unit])
	}

	if err := s.ForgetUnitSearch(ctx, unit); err != nil {
		t.Fatal(err)
	}
	if got, _ = s.UnitSearches(ctx, film.ID); len(got) != 0 {
		t.Errorf("after forgetting: %+v, want none", got)
	}
}

func TestFeedCursorRoundTrip(t *testing.T) {
	t.Parallel()
	s := open(t, filepath.Join(t.TempDir(), "sorraa.db"))
	ctx := context.Background()

	indexer, err := s.CreateIndexer(ctx, core.Indexer{Name: "Tracker", Protocol: core.IndexerTorznab, URL: "http://tracker.test", Enabled: true, Priority: 1})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := s.FeedCursor(ctx, indexer.ID); err != nil || !got.IsZero() {
		t.Fatalf("FeedCursor() = %v, %v; want the zero time", got, err)
	}
	at := time.Date(2026, 10, 9, 12, 0, 0, 0, time.UTC)
	for _, newest := range []time.Time{at, at.Add(time.Hour)} {
		if err := s.SaveFeedCursor(ctx, indexer.ID, newest); err != nil {
			t.Fatal(err)
		}
		if got, err := s.FeedCursor(ctx, indexer.ID); err != nil || !got.Equal(newest) {
			t.Errorf("FeedCursor() = %v, %v; want %v", got, err, newest)
		}
	}
}
