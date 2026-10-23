package app

import (
	"context"
	"log/slog"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
)

// FeedCursors is the port to how far the feed of each indexer was read.
type FeedCursors interface {
	// FeedCursor returns the zero time for an indexer never read.
	FeedCursor(ctx context.Context, indexerID int64) (time.Time, error)
	SaveFeedCursor(ctx context.Context, indexerID int64, newest time.Time) error
}

// feedWatch notices what a feed read missed.
type feedWatch struct {
	cursors FeedCursors
	queue   JobQueue
	logger  *slog.Logger
}

// WithFeedWatch makes reading the feeds remember, per indexer, the most
// recent release seen. A feed that is full and whose oldest release is more
// recent than that has dropped releases (EF-10): a pass of active search
// that ignores the waits is queued instead of losing them.
func (r *Releases) WithFeedWatch(cursors FeedCursors, queue JobQueue, logger *slog.Logger) *Releases {
	r.watch = &feedWatch{cursors: cursors, queue: queue, logger: logger}

	return r
}

// watchFeeds compares each feed read with its cursor. It never fails the
// reading: what it cannot do is logged and tried again at the next one.
func (r *Releases) watchFeeds(ctx context.Context, answers []IndexerResult) {
	if r.watch == nil {
		return
	}

	for _, answer := range answers {
		if answer.Failure != "" {
			continue
		}
		cursor, err := r.watch.cursors.FeedCursor(ctx, answer.Indexer.ID)
		if err != nil {
			r.watch.logger.WarnContext(ctx, "feed cursor not read", "indexer_id", answer.Indexer.ID, "error", err)

			continue
		}
		gap, next := core.FeedGap(cursor, answer.Releases, core.FeedPageSize)
		if gap {
			r.watch.logger.WarnContext(ctx, "feed dropped releases since it was last read", "indexer", answer.Indexer.Name, "since", cursor)
		}
		if next.Equal(cursor) {
			continue
		}
		if gap {
			// Queued before the cursor moves: a gap not acted upon is seen again.
			if err := r.watch.queue.EnqueueJob(ctx, JobSweepSearches, SweepGapKey, r.now()); err != nil {
				r.watch.logger.WarnContext(ctx, "search after a feed gap not queued", "error", err)

				continue
			}
		}
		if err := r.watch.cursors.SaveFeedCursor(ctx, answer.Indexer.ID, next); err != nil {
			r.watch.logger.WarnContext(ctx, "feed cursor not saved", "indexer_id", answer.Indexer.ID, "error", err)
		}
	}
}
