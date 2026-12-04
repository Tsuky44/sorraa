package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"

	"github.com/Tsuky44/sorraa/internal/core"
)

// StuckJob is the handler of JobStuckGrab: past a grab stuck (ADR 0066), it
// searches again what the grab was for and takes the best release accepted,
// lower than the stuck one or not; the stuck grab stays followed, and
// replaces it should it complete with a better one. Nothing is looked for
// while another download holds the unit, nor past StuckLimit grabs stuck for
// it unless its user relaunched the search: that is told once, by an event.
func (g *Grabs) StuckJob(ctx context.Context, key string) error {
	grabID, ok := mediaIDOf(key)
	if !ok {
		g.logger.WarnContext(ctx, "stuck job without a grab", "job_key", key)

		return nil
	}
	stuck, err := g.store.Grab(ctx, grabID)
	if errors.Is(err, core.ErrGrabNotFound) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("search past stuck grab %d: %w", grabID, err)
	}
	now := g.now()
	if !stuck.Stuck(now) {
		// It moved again meanwhile: it holds its unit as before.
		return nil
	}

	grabs, err := g.store.Grabs(ctx, stuck.MediaID, 0, false, maxTracked)
	if err != nil {
		return fmt.Errorf("search past stuck grab %d: %w", grabID, err)
	}
	count, relaunched := core.StuckFor(grabs, stuck.UnitID, stuck.VersionID, now)
	if count >= core.StuckLimit && !relaunched {
		if count == core.StuckLimit {
			g.record(ctx, stuck.Event(core.EventDownloadStuck, strconv.Itoa(count), now))
		}
		g.logger.InfoContext(ctx, "stuck grabs at their limit, nothing looked for", "grab_id", grabID, "unit_id", stuck.UnitID, "stuck", count)

		return nil
	}

	media, err := g.media.Media(ctx, stuck.MediaID)
	if errors.Is(err, core.ErrMediaNotFound) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("search past stuck grab %d: %w", grabID, err)
	}
	busy := searchBusyUnitsOf(media, grabs, stuck.VersionID, now)
	pack := false
	if stuck.UnitID == 0 {
		if len(busy) > 0 {
			return nil
		}
	} else {
		i := slices.IndexFunc(media.Units, func(unit core.Unit) bool { return unit.ID == stuck.UnitID })
		if i < 0 {
			return nil
		}
		unit := media.Units[i]
		if media.Busy(unit, busy) {
			g.logger.InfoContext(ctx, "another download holds the unit of a stuck grab", "grab_id", grabID, "unit_id", stuck.UnitID)

			return nil
		}
		pack = unit.Kind == core.UnitKindSeason
	}

	full, err := g.Full(ctx)
	if err != nil {
		return fmt.Errorf("search past stuck grab %d: %w", grabID, err)
	}
	if full {
		// The scheduled search takes the unit once a place frees (ADR 0055).
		return nil
	}

	request := ReleaseSearchRequest{MediaID: stuck.MediaID, UnitID: stuck.UnitID, VersionID: stuck.VersionID}
	taken, err := g.takeBest(ctx, request, pack, core.TriggerRetry, &core.GrabRef{ID: stuck.ID, ReleaseName: stuck.ReleaseName})
	switch {
	case errors.Is(err, core.ErrMediaNotFound), errors.Is(err, core.ErrUnitNotFound),
		errors.Is(err, core.ErrVersionNotFound), errors.Is(err, core.ErrQualityProfileNotFound):
		return nil
	case errors.Is(err, core.ErrNoDownloadClient), errors.Is(err, core.ErrDownloadClientFull):
		g.logger.InfoContext(ctx, "search past a stuck grab left to the scheduled search", "grab_id", grabID, "error", err)

		return nil
	case err != nil:
		return fmt.Errorf("search past stuck grab %d: %w", grabID, err)
	case taken == nil:
		// The scheduled search tries again, at the pace of its misses.
		g.recordMiss(ctx, stuck.MediaID, stuck.UnitID)
		g.logger.InfoContext(ctx, "no release to take past a stuck grab", "grab_id", grabID, "release", stuck.ReleaseName)
	default:
		g.logger.InfoContext(ctx, "release taken past a stuck grab", "grab_id", grabID, "stuck", stuck.ReleaseName, "release", taken.ReleaseName)
	}

	return nil
}

// Relaunch asks for another release past a stuck grab (ADR 0066), whatever
// how many are stuck for its unit: the limit is lifted off it for good. The
// stuck grab stays followed. It returns core.ErrGrabNotFound for an unknown
// grab and core.ErrGrabNotStuck for one that is not stuck.
func (g *Grabs) Relaunch(ctx context.Context, id int64) (core.Grab, error) {
	grab, err := g.store.Grab(ctx, id)
	if err != nil {
		return core.Grab{}, fmt.Errorf("relaunch grab %d: %w", id, err)
	}
	now := g.now()
	if !grab.Stuck(now) {
		return core.Grab{}, fmt.Errorf("relaunch grab %d: %w", id, core.ErrGrabNotStuck)
	}
	if err := g.store.RelaunchGrab(ctx, id, now); err != nil {
		return core.Grab{}, fmt.Errorf("relaunch grab %d: %w", id, err)
	}
	grab.RelaunchedAt = now
	if err := g.queue.EnqueueJob(ctx, JobStuckGrab, strconv.FormatInt(id, 10), now); err != nil {
		return core.Grab{}, fmt.Errorf("relaunch grab %d: %w", id, err)
	}

	return grab, nil
}
