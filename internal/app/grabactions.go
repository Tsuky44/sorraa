package app

import (
	"context"
	"fmt"
	"slices"
	"strconv"

	"github.com/Tsuky44/sorraa/internal/core"
)

// MaxBatch bounds what one call acts on: grabs, events, blocked releases
// (ADR 0039).
const MaxBatch = 200

// Forget removes a grab from sorraa: under way, it leaves the queue with no
// failure, no blocklist and no search; ended, it leaves the activity. The
// download stays in its client and the events of the grab in the history.
// It returns core.ErrGrabNotFound, or core.ErrGrabImporting for a grab whose
// import is under way.
func (g *Grabs) Forget(ctx context.Context, id int64) error {
	grab, err := g.store.Grab(ctx, id)
	if err != nil {
		return fmt.Errorf("forget grab %d: %w", id, err)
	}
	if grab.Status == core.GrabCompleted && grab.Import.Begun() {
		return fmt.Errorf("forget grab %d: %w", id, core.ErrGrabImporting)
	}
	if err := g.store.ForgetGrab(ctx, id); err != nil {
		return fmt.Errorf("forget grab %d: %w", id, err)
	}
	g.logger.InfoContext(ctx, "grab forgotten", "grab_id", id, "release", grab.ReleaseName, "status", string(grab.Status))

	return nil
}

// Unblock takes off the blocklist of its media what a grab put there when
// it failed: its release may be taken again. It returns
// core.ErrBlockedReleaseNotFound when nothing of it is on the blocklist.
func (g *Grabs) Unblock(ctx context.Context, id int64) error {
	grab, err := g.store.Grab(ctx, id)
	if err != nil {
		return fmt.Errorf("unblock grab %d: %w", id, err)
	}
	gone, err := g.store.UnblockGrab(ctx, grab)
	if err != nil {
		return fmt.Errorf("unblock grab %d: %w", id, err)
	}
	if gone == 0 {
		return fmt.Errorf("unblock grab %d: %w", id, core.ErrBlockedReleaseNotFound)
	}

	return nil
}

// QueueImport asks for a completed download, or one whose import failed, to
// be brought into the library in the background; one whose import failed, or
// brought nothing, is a completed download again. It returns
// core.ErrGrabNotImportable for another grab.
func (g *Grabs) QueueImport(ctx context.Context, id int64) error {
	grab, err := g.store.Grab(ctx, id)
	if err != nil {
		return fmt.Errorf("queue the import of grab %d: %w", id, err)
	}
	if !grab.Status.Importable() {
		return fmt.Errorf("queue the import of grab %d: %w: it is %s", id, core.ErrGrabNotImportable, grab.Status)
	}
	if grab.Status != core.GrabCompleted {
		// Relaunched, it waits for its import like any downloaded grab, and
		// is followed as one (ADR 0057).
		grab.Status, grab.Message, grab.ImportFailure, grab.UpdatedAt = core.GrabCompleted, "", "", g.now()
		if err := g.store.UpdateGrabState(ctx, grab); err != nil {
			return fmt.Errorf("queue the import of grab %d: %w", id, err)
		}
	}
	if err := g.queue.EnqueueJob(ctx, JobImportGrab, strconv.FormatInt(id, 10), g.now()); err != nil {
		return fmt.Errorf("queue the import of grab %d: %w", id, err)
	}

	return nil
}

// Follow takes up again a grab that is no longer followed, failed or
// missing, whose download its client still lists (ADR 0061): the grab is
// what the client says of it, what it put on the blocklist is taken off,
// and its import is queued when the download is complete. It returns
// core.ErrGrabNotFollowable for another grab or one its client reports
// failed, core.ErrDownloadNotListed when the download is gone, and
// core.ErrGrabUnderWay when another grab under way brings a same film or
// episode (ADR 0063).
func (g *Grabs) Follow(ctx context.Context, id int64) (core.Grab, error) {
	grab, err := g.store.Grab(ctx, id)
	if err != nil {
		return core.Grab{}, fmt.Errorf("follow grab %d: %w", id, err)
	}
	if grab.Status != core.GrabFailed && grab.Status != core.GrabMissing {
		return core.Grab{}, fmt.Errorf("follow grab %d: %w: it is %s", id, core.ErrGrabNotFollowable, grab.Status)
	}

	client, err := g.clients.Client(ctx, grab.DownloadClientID)
	if err != nil {
		return core.Grab{}, fmt.Errorf("follow grab %d: %w", id, err)
	}
	states, err := g.clients.States(ctx, client, []string{grab.DownloadID})
	if err != nil {
		return core.Grab{}, fmt.Errorf("follow grab %d: %w", id, err)
	}
	state, known := states[grab.DownloadID]
	if !known {
		return core.Grab{}, fmt.Errorf("follow grab %d: %w", id, core.ErrDownloadNotListed)
	}
	now := g.now()
	followed := grab.Followed(state, true, now)
	if followed.Status == core.GrabFailed {
		return core.Grab{}, fmt.Errorf("follow grab %d: %w: its client reports it failed: %s", id, core.ErrGrabNotFollowable, followed.Message)
	}

	media, err := g.media.Media(ctx, grab.MediaID)
	if err != nil {
		return core.Grab{}, fmt.Errorf("follow grab %d: %w", id, err)
	}
	others, err := g.store.Grabs(ctx, grab.MediaID, 0, false, maxTracked)
	if err != nil {
		return core.Grab{}, fmt.Errorf("follow grab %d: %w", id, err)
	}
	for _, other := range others {
		underWay := other.ID != grab.ID && (other.Status.Active() || other.Status == core.GrabCompleted)
		if underWay && sameContent(media, followed, other) {
			return core.Grab{}, fmt.Errorf("follow grab %d: %w: %s", id, core.ErrGrabUnderWay, other.ReleaseName)
		}
	}

	if err := g.store.UpdateGrabState(ctx, followed); err != nil {
		return core.Grab{}, fmt.Errorf("follow grab %d: %w", id, err)
	}
	// Followed again, its release is no longer one to keep away from.
	if _, err := g.store.UnblockGrab(ctx, followed); err != nil {
		return core.Grab{}, fmt.Errorf("follow grab %d: %w", id, err)
	}
	if followed.Status == core.GrabCompleted {
		if err := g.queue.EnqueueJob(ctx, JobImportGrab, strconv.FormatInt(id, 10), now); err != nil {
			return core.Grab{}, fmt.Errorf("queue the import of grab %d: %w", id, err)
		}
	}
	g.logger.InfoContext(ctx, "grab followed again", "grab_id", id, "release", grab.ReleaseName,
		"status", string(followed.Status), "previous_status", string(grab.Status))

	return followed, nil
}

// sameContent tells whether two grabs under way of a media bring a same
// film or episode to a same version, whatever unit each was taken for: a
// season and one of its episodes do (ADR 0063).
func sameContent(media core.Media, a, b core.Grab) bool {
	if a.VersionID != b.VersionID {
		return false
	}
	unitsOfA, unitsOfB := busyUnitsOf(media, []core.Grab{a}, 0), busyUnitsOf(media, []core.Grab{b}, 0)
	if slices.Contains(unitsOfA, 0) || slices.Contains(unitsOfB, 0) {
		return true
	}

	return slices.ContainsFunc(media.Units, func(unit core.Unit) bool {
		return slices.Contains(unitsOfA, unit.ID) && media.Busy(unit, unitsOfB)
	})
}

// GrabActionKind names what a batch does to each of its grabs.
type GrabActionKind string

// What a batch of grabs can be asked to do.
const (
	// GrabActionFail gives up on the grabs under way, as GiveUp does.
	GrabActionFail GrabActionKind = "fail"
	// GrabActionForget removes the grabs, as Forget does.
	GrabActionForget GrabActionKind = "forget"
	// GrabActionImport queues the import of completed downloads.
	GrabActionImport GrabActionKind = "import"
	// GrabActionUnblock takes their releases off the blocklist.
	GrabActionUnblock GrabActionKind = "unblock"
	// GrabActionFollow follows the failed or missing grabs again, as Follow
	// does.
	GrabActionFollow GrabActionKind = "follow"
	// GrabActionRelaunch asks for another release past stuck grabs, as
	// Relaunch does.
	GrabActionRelaunch GrabActionKind = "relaunch"
)

// GrabAction is one call that acts on many grabs.
type GrabAction struct {
	Kind GrabActionKind
	// IDs lists the grabs, at most MaxBatch; one listed twice is done once.
	IDs []int64
	// GiveUp is what giving up leads to, for GrabActionFail.
	GiveUp GiveUpOptions
}

// GrabActionOutcome is what became of one grab of a batch: Err is nil when
// it was done.
type GrabActionOutcome struct {
	GrabID int64
	Err    error
}

// Act does what a batch asks to each of its grabs, one after the other: one
// that cannot be done is said so and does not stop the others. It returns
// core.ErrInvalid for an unknown action or a batch empty or too large.
func (g *Grabs) Act(ctx context.Context, action GrabAction) ([]GrabActionOutcome, error) {
	if len(action.IDs) == 0 || len(action.IDs) > MaxBatch {
		return nil, fmt.Errorf("%w: a batch holds 1 to %d grabs", core.ErrInvalid, MaxBatch)
	}
	var do func(id int64) error
	switch action.Kind {
	case GrabActionFail:
		do = func(id int64) error {
			_, err := g.GiveUp(ctx, id, action.GiveUp)

			return err
		}
	case GrabActionForget:
		do = func(id int64) error { return g.Forget(ctx, id) }
	case GrabActionImport:
		do = func(id int64) error { return g.QueueImport(ctx, id) }
	case GrabActionUnblock:
		do = func(id int64) error { return g.Unblock(ctx, id) }
	case GrabActionFollow:
		do = func(id int64) error {
			_, err := g.Follow(ctx, id)

			return err
		}
	case GrabActionRelaunch:
		do = func(id int64) error {
			_, err := g.Relaunch(ctx, id)

			return err
		}
	default:
		return nil, fmt.Errorf("%w: unknown action %q", core.ErrInvalid, action.Kind)
	}

	seen := make(map[int64]bool, len(action.IDs))
	outcomes := make([]GrabActionOutcome, 0, len(action.IDs))
	for _, id := range action.IDs {
		if seen[id] {
			continue
		}
		seen[id] = true
		if err := ctx.Err(); err != nil {
			return outcomes, err
		}
		outcomes = append(outcomes, GrabActionOutcome{GrabID: id, Err: do(id)})
	}

	return outcomes, nil
}
