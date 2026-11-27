package app

import (
	"context"
	"fmt"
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
// be brought into the library in the background; one whose import failed is
// a completed download again. It returns
// core.ErrGrabNotImportable for another grab.
func (g *Grabs) QueueImport(ctx context.Context, id int64) error {
	grab, err := g.store.Grab(ctx, id)
	if err != nil {
		return fmt.Errorf("queue the import of grab %d: %w", id, err)
	}
	if !grab.Status.Importable() {
		return fmt.Errorf("queue the import of grab %d: %w: it is %s", id, core.ErrGrabNotImportable, grab.Status)
	}
	if grab.Status == core.GrabImportFailed {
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
