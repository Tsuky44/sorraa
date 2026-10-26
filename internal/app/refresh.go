package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
)

// The kinds of job of the metadata refresh (EF-07).
const (
	// JobRefreshMedia refreshes the media whose identifier is the key.
	JobRefreshMedia = "media.refresh"
	// JobPlanRefreshes queues a JobRefreshMedia for each media that is due.
	JobPlanRefreshes = "media.refresh.plan"
)

// How often metadata are refreshed.
const (
	// RefreshInterval is how old the metadata of a media may get.
	RefreshInterval = 12 * time.Hour
	// RefreshPlanInterval is how often the media that are due are looked for.
	RefreshPlanInterval = time.Hour

	// refreshBatchSize bounds what one planning pass queues.
	refreshBatchSize = 1000
)

// TitleSource is the port to what a metadata source says of one title.
type TitleSource interface {
	// Title returns core.ErrTitleNotFound for an id the source does not know.
	Title(ctx context.Context, kind core.MediaKind, tmdbID int64) (core.TitleMetadata, error)
}

// RefreshStore is the port to what a refresh reads and writes.
type RefreshStore interface {
	Media(ctx context.Context, id int64) (core.Media, error)
	// UpdateMedia stores a refreshed media and returns it with the
	// identifiers of its new units.
	UpdateMedia(ctx context.Context, media core.Media) (core.Media, error)
	// ReplaceEpisodeGroups keeps what the source says of the numbering of a
	// series (EF-05).
	ReplaceEpisodeGroups(ctx context.Context, mediaID int64, groups []core.EpisodeGroup) error
	// MarkMediaRefreshed records a refresh that found nothing new.
	MarkMediaRefreshed(ctx context.Context, mediaID int64, at time.Time) error
	// MediaDueForRefresh returns up to limit media last refreshed before
	// the given time, the longest waiting first.
	MediaDueForRefresh(ctx context.Context, before time.Time, limit int) ([]int64, error)
}

// JobQueue is the port to the queue of deferred work. Queueing work that is
// already queued changes nothing.
type JobQueue interface {
	EnqueueJob(ctx context.Context, kind, key string, runAt time.Time) error
}

// Refresh is a media after a refresh, with what the refresh found different.
type Refresh struct {
	Media   core.Media
	Changes []core.Change
}

// Refresher keeps the library up to date with the metadata source.
type Refresher struct {
	source TitleSource
	store  RefreshStore
	queue  JobQueue
	view   mediaView
	// renaming is nil until WithRenaming.
	renaming *renaming
	now      func() time.Time
	logger   *slog.Logger
}

// NewRefresher wires the refresh use cases to their ports. now is the clock.
func NewRefresher(
	source TitleSource, store RefreshStore, queue JobQueue, profiles ProfileLister, now func() time.Time, logger *slog.Logger,
) *Refresher {
	return &Refresher{source: source, store: store, queue: queue, view: mediaView{profiles: profiles, now: now}, now: now, logger: logger}
}

// Refresh reads again what the source says of a media and stores what
// changed: new seasons and episodes, moved release dates, new details.
func (r *Refresher) Refresh(ctx context.Context, mediaID int64) (Refresh, error) {
	media, err := r.store.Media(ctx, mediaID)
	if err != nil {
		return Refresh{}, fmt.Errorf("refresh media %d: %w", mediaID, err)
	}
	// The lookup is network I/O: it runs before, never inside, the write
	// transaction.
	meta, err := r.source.Title(ctx, media.Kind, media.TMDBID)
	if err != nil {
		return Refresh{}, fmt.Errorf("refresh media %d: %w", mediaID, err)
	}
	refreshed, changes, err := media.Refresh(meta)
	if err != nil {
		return Refresh{}, fmt.Errorf("refresh media %d: %w", mediaID, err)
	}
	now := r.now()
	// The store keeps seconds: what is answered is what will be read back.
	refreshed.RefreshedAt = now.UTC().Truncate(time.Second)

	if len(changes) == 0 {
		err = r.store.MarkMediaRefreshed(ctx, mediaID, refreshed.RefreshedAt)
	} else {
		refreshed, err = r.store.UpdateMedia(ctx, refreshed)
	}
	if err != nil {
		return Refresh{}, fmt.Errorf("refresh media %d: %w", mediaID, err)
	}
	if meta.EpisodeGroupsRead {
		if err := r.store.ReplaceEpisodeGroups(ctx, mediaID, meta.EpisodeGroups); err != nil {
			return Refresh{}, fmt.Errorf("refresh media %d: %w", mediaID, err)
		}
		if refreshed, err = r.store.Media(ctx, mediaID); err != nil {
			return Refresh{}, fmt.Errorf("refresh media %d: %w", mediaID, err)
		}
	}
	if len(changes) > 0 {
		r.logger.InfoContext(ctx, "metadata changed", "media_id", mediaID, "title", refreshed.Title, "changes", len(changes))
	}

	if r.renaming != nil {
		r.renaming.run(ctx, media, refreshed, changes)
	}
	r.queueNewUnits(ctx, refreshed, changes)

	refreshed, err = r.view.one(ctx, refreshed)
	if err != nil {
		return Refresh{}, fmt.Errorf("refresh media %d: %w", mediaID, err)
	}

	return Refresh{Media: refreshed, Changes: changes}, nil
}

// RefreshJob is the handler of JobRefreshMedia.
func (r *Refresher) RefreshJob(ctx context.Context, key string) error {
	mediaID, ok := mediaIDOf(key)
	if !ok {
		r.logger.WarnContext(ctx, "refresh job without a media", "job_key", key)

		return nil
	}

	_, err := r.Refresh(ctx, mediaID)
	switch {
	case errors.Is(err, core.ErrMediaNotFound):
		// Removed from the library since the job was queued.
		return nil
	case errors.Is(err, core.ErrTitleNotFound):
		// Trying again right away would not help: the media waits for the
		// next round like the others.
		r.logger.WarnContext(ctx, "the metadata source no longer knows a media", "media_id", mediaID)
		if err := r.store.MarkMediaRefreshed(ctx, mediaID, r.now().UTC()); err != nil && !errors.Is(err, core.ErrMediaNotFound) {
			return fmt.Errorf("refresh media %d: %w", mediaID, err)
		}

		return nil
	}

	return err
}

// mediaIDOf reads the media a job key names.
func mediaIDOf(key string) (int64, bool) {
	mediaID, err := strconv.ParseInt(key, 10, 64)

	return mediaID, err == nil
}

// PlanJob is the handler of JobPlanRefreshes: it queues a refresh of every
// media whose metadata are older than RefreshInterval, a batch at a time.
func (r *Refresher) PlanJob(ctx context.Context, _ string) error {
	now := r.now()
	due, err := r.store.MediaDueForRefresh(ctx, now.Add(-RefreshInterval), refreshBatchSize)
	if err != nil {
		return fmt.Errorf("plan refreshes: %w", err)
	}
	for _, mediaID := range due {
		if err := r.queue.EnqueueJob(ctx, JobRefreshMedia, strconv.FormatInt(mediaID, 10), now); err != nil {
			return fmt.Errorf("plan refresh of media %d: %w", mediaID, err)
		}
	}
	if len(due) > 0 {
		r.logger.InfoContext(ctx, "metadata refreshes planned", "media", len(due))
	}

	return nil
}

// queueNewUnits asks for the films and episodes a refresh added, or whose
// release date moved, to be looked for as soon as they are out (EF-10). The
// periodic pass of searches would find them too, later.
func (r *Refresher) queueNewUnits(ctx context.Context, media core.Media, changes []core.Change) {
	if !media.Monitored {
		return
	}
	now := r.now()
	for _, change := range changes {
		if change.Kind != core.ChangeUnitAdded && change.Kind != core.ChangeReleaseDateChanged {
			continue
		}
		if change.UnitKind == core.UnitKindSeason || change.NewReleaseDate.IsZero() {
			continue
		}
		for _, unit := range media.Units {
			if unit.Kind != change.UnitKind || unit.SeasonNumber != change.SeasonNumber || unit.EpisodeNumber != change.EpisodeNumber || !unit.Monitored {
				continue
			}
			if err := QueueUnitSearch(ctx, r.queue, media.ID, unit.ID, unit.ReleaseDate, now); err != nil {
				r.logger.WarnContext(ctx, "search of a new unit not queued", "media_id", media.ID, "unit_id", unit.ID, "error", err)
			}
		}
	}
}
