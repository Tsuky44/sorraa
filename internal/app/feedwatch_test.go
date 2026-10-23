package app_test

import (
	"context"
	"io"
	"log/slog"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
	"github.com/Tsuky44/sorraa/internal/store"
)

type memoryCursors map[int64]time.Time

func (m memoryCursors) FeedCursor(_ context.Context, id int64) (time.Time, error) { return m[id], nil }

func (m memoryCursors) SaveFeedCursor(_ context.Context, id int64, newest time.Time) error {
	m[id] = newest

	return nil
}

func TestReadingAFeedQueuesASearchWhenItDroppedReleases(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	db, err := store.Open(ctx, filepath.Join(t.TempDir(), "sorraa.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("close store: %v", err)
		}
	})
	noon := time.Date(2026, 10, 9, 12, 0, 0, 0, time.UTC)
	// A full feed whose releases were published one minute apart, the most
	// recent first, the newest at `newest`.
	feed := func(newest time.Time) []app.IndexerResult {
		var offered []core.Release
		for i := range core.FeedPageSize {
			offered = append(offered, core.Release{IndexerID: 1, Protocol: core.DownloadTorrent, Name: "Inception.2010.1080p-GRP", PublishedAt: newest.Add(-time.Duration(i) * time.Minute)})
		}

		return []app.IndexerResult{{Indexer: core.Indexer{ID: 1, Name: "Tracker"}, Releases: offered}}
	}
	searcher := &fakeSearcher{}
	cursors, queue := memoryCursors{}, &fakeQueue{}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	releases := app.NewReleases(db, db, storedLibrary{db}, searcher, db, db, func() time.Time { return noon }).WithFeedWatch(cursors, queue, logger)

	read := func(newest time.Time) {
		t.Helper()
		searcher.results = feed(newest)
		if _, err := releases.Recent(ctx); err != nil {
			t.Fatalf("Recent() error = %v", err)
		}
	}

	// The first reading only sets the cursor.
	read(noon.Add(-time.Hour))
	if !cursors[1].Equal(noon.Add(-time.Hour)) || len(queue.jobs) != 0 {
		t.Fatalf("after the first reading: cursor %v, jobs %+v; want the cursor and no job", cursors[1], queue.jobs)
	}

	// The next one overlaps the cursor: nothing was missed.
	read(noon.Add(-time.Hour + 10*time.Minute))
	if len(queue.jobs) != 0 {
		t.Fatalf("an overlapping feed queued %+v", queue.jobs)
	}

	// Hours later, the whole page is more recent than the cursor.
	read(noon.Add(3 * time.Hour))
	want := []queuedJob{{kind: app.JobSweepSearches, key: app.SweepGapKey, runAt: noon}}
	if !reflect.DeepEqual(queue.jobs, want) {
		t.Errorf("queued jobs = %+v, want %+v", queue.jobs, want)
	}
	if !cursors[1].Equal(noon.Add(3 * time.Hour)) {
		t.Errorf("cursor = %v, want %v", cursors[1], noon.Add(3*time.Hour))
	}

	// An indexer that did not answer moves nothing.
	searcher.results = []app.IndexerResult{{Indexer: core.Indexer{ID: 2}, Failure: core.IndexerFailureUnreachable}}
	if _, err := releases.Recent(ctx); err != nil || len(cursors) != 1 || len(queue.jobs) != 1 {
		t.Errorf("Recent() with a silent indexer: %v, cursors %v, jobs %+v", err, cursors, queue.jobs)
	}
}

func TestRefreshQueuesTheSearchOfANewEpisodeAtItsReleaseDate(t *testing.T) {
	t.Parallel()
	refresher, _, queue, source := newRefresher(t)
	aired := core.EpisodeMetadata{Number: 2, Title: "Half Loop", ReleaseDate: now.Add(-time.Hour)}
	later := core.EpisodeMetadata{Number: 3, Title: "The Woe", ReleaseDate: now.Add(48 * time.Hour)}
	source.titles[titleKey{core.MediaKindSeries, 95396}] = show(pilot, aired, later)

	if _, err := refresher.Refresh(context.Background(), 1); err != nil {
		t.Fatalf("Refresh() error = %v", err)
	}

	// Units: season 1, then its three episodes; the fake store numbers the
	// new ones itself.
	want := []queuedJob{
		{kind: app.JobSearchUnit, key: "1:" + unitKey(t, queue, 0), runAt: now},
		{kind: app.JobSearchUnit, key: "1:" + unitKey(t, queue, 1), runAt: later.ReleaseDate},
	}
	if !reflect.DeepEqual(queue.jobs, want) {
		t.Errorf("queued jobs = %+v, want %+v", queue.jobs, want)
	}
}

// unitKey returns the unit identifier of the nth queued job.
func unitKey(t *testing.T, queue *fakeQueue, n int) string {
	t.Helper()
	if n >= len(queue.jobs) {
		t.Fatalf("only %d jobs queued: %+v", len(queue.jobs), queue.jobs)
	}
	key := queue.jobs[n].key

	return key[len("1:"):]
}
