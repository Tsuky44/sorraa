package app

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
)

// RenameRunStatus says whether a rename run runs, ended, or failed (ADR 0073).
type RenameRunStatus string

// The states of a rename run.
const (
	RenameRunRunning RenameRunStatus = "running"
	RenameRunDone    RenameRunStatus = "done"
	RenameRunFailed  RenameRunStatus = "failed"
	// RenameRunStopped is a run stopped when asked, before its end.
	RenameRunStopped RenameRunStatus = "stopped"
)

// RenameRunStep is what a running rename run is doing.
type RenameRunStep string

// The steps of a rename run, in their order.
const (
	// RenameStepLibrary reads the files of the library and works out their
	// new names.
	RenameStepLibrary RenameRunStep = "library"
	// RenameStepCheck looks on the disk for what is in the way of each new
	// name.
	RenameStepCheck RenameRunStep = "check"
	// RenameStepRename renames the files one by one; only a run that
	// applies has it.
	RenameStepRename RenameRunStep = "rename"
)

// renameRecentKept is how many of the files renamed or failed last a run
// keeps to show.
const renameRecentKept = 100

// RenameRun is a preview or an application of the naming templates run in
// the background: its step, how far the step has come, the file being
// renamed, the last ones renamed or failed, and once it ended its report.
type RenameRun struct {
	ID     int64
	Status RenameRunStatus
	Step   RenameRunStep
	// Apply tells a run that renames the files from one that only checks
	// them.
	Apply bool
	// Stopping tells a run asked to stop that finishes the file being
	// renamed.
	Stopping      bool
	StartedAt     time.Time
	StepStartedAt time.Time
	EndedAt       time.Time
	// Elapsed is how long the run has run, or ran, when it was read.
	Elapsed time.Duration
	// Done and Total are how far the step has come: the media read, the
	// files checked, or the files renamed or failed, out of how many.
	Done    int
	Total   int
	Renamed int
	Failed  int
	// Current is the file being renamed; nil outside the rename step.
	Current *RenameItem
	// Recent holds the last files renamed or failed, the latest first.
	Recent []RenameItem
	// Report is there once the run is done, or stopped while renaming.
	Report *RenameReport
	Error  string
}

// renameTracker is where a run says how far it has come. A nil tracker
// takes nothing down: a run asked for in a request has none.
type renameTracker struct {
	mu  *sync.Mutex
	run *RenameRun
	now func() time.Time
}

func (t *renameTracker) update(change func(*RenameRun)) {
	if t == nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	change(t.run)
}

// step begins a step that has total things to go through.
func (t *renameTracker) step(step RenameRunStep, total int) {
	if t == nil {
		return
	}
	at := t.now()
	t.update(func(run *RenameRun) {
		run.Step, run.StepStartedAt = step, at
		run.Done, run.Total = 0, total
	})
}

// advance counts one more thing of the step gone through.
func (t *renameTracker) advance() {
	t.update(func(run *RenameRun) { run.Done++ })
}

// renaming says which file is being renamed now.
func (t *renameTracker) renaming(item RenameItem) {
	t.update(func(run *RenameRun) { run.Current = &item })
}

// finished counts a file renamed or failed and puts it first of the recent
// ones.
func (t *renameTracker) finished(item RenameItem) {
	t.update(func(run *RenameRun) {
		run.Done++
		if item.Status == RenameRenamed {
			run.Renamed++
		} else {
			run.Failed++
		}
		run.Current = nil
		run.Recent = slices.Insert(run.Recent[:min(len(run.Recent), renameRecentKept-1)], 0, item)
	})
}

// WithLifetime has the runs started in the background run under ctx, dated
// by now: they stop with ctx. Wait waits for them.
func (r *LibraryRenamer) WithLifetime(ctx context.Context, now func() time.Time) *LibraryRenamer {
	r.stopped, r.now = ctx.Done(), now

	return r
}

// Wait returns once no run started in the background runs any more.
func (r *LibraryRenamer) Wait() {
	r.wg.Wait()
}

// StartRun starts in the background what Run does and returns the run at
// once. A run is refused while another runs (core.ErrRenameRunning). The
// run outlives ctx, whose values it keeps: it stops with the lifetime of
// the service, after the file being renamed.
func (r *LibraryRenamer) StartRun(ctx context.Context, req RenameRequest) (RenameRun, error) {
	if err := req.check(); err != nil {
		return RenameRun{}, err
	}
	if req.MediaID > 0 {
		if _, err := r.store.Media(ctx, req.MediaID); err != nil {
			return RenameRun{}, fmt.Errorf("rename library: %w", err)
		}
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	if r.latest != nil && r.latest.Status == RenameRunRunning {
		return RenameRun{}, core.ErrRenameRunning
	}

	r.runs++
	started := r.now()
	track := &renameTracker{mu: &r.mu, now: r.now, run: &RenameRun{
		ID: r.runs, Status: RenameRunRunning, Step: RenameStepLibrary, Apply: req.Apply,
		StartedAt: started, StepStartedAt: started,
	}}
	r.latest = track.run

	runCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	r.stop = cancel
	r.wg.Go(func() {
		defer cancel()
		go func() {
			select {
			case <-r.stopped:
				cancel()
			case <-runCtx.Done():
			}
		}()
		report, err := r.run(runCtx, req, track)
		ended := r.now()
		track.update(func(run *RenameRun) {
			run.EndedAt = ended
			run.Current = nil
			r.stop = nil
			if run.Stopping {
				// A stop asked for cuts the reading short with an error,
				// and the renaming with a report of what was renamed.
				run.Status, run.Stopping = RenameRunStopped, false
				if err == nil {
					run.Report = &report
				}

				return
			}
			if err != nil {
				run.Status = RenameRunFailed
				run.Error = err.Error()

				return
			}
			run.Status = RenameRunDone
			run.Report = &report
		})
	})

	return r.snapshot(track.run), nil
}

// StopRun asks the run id to stop and returns it: the file being renamed
// is finished, no other is begun, and those left stay ready. A run that
// ended already is returned as it is; only the latest run can be stopped
// (core.ErrRenameRunNotFound).
func (r *LibraryRenamer) StopRun(id int64) (RenameRun, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.latest == nil || r.latest.ID != id {
		return RenameRun{}, core.ErrRenameRunNotFound
	}
	if r.latest.Status == RenameRunRunning && r.stop != nil {
		r.latest.Stopping = true
		r.stop()
	}

	return r.snapshot(r.latest), nil
}

// LatestRun returns the run started last since the service started,
// running or ended, and false when there was none.
func (r *LibraryRenamer) LatestRun() (RenameRun, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.latest == nil {
		return RenameRun{}, false
	}

	return r.snapshot(r.latest), true
}

// snapshot is run as read now, under r.mu: a copy no later update reaches.
// The report is never changed once set, so it is shared.
func (r *LibraryRenamer) snapshot(run *RenameRun) RenameRun {
	out := *run
	out.Recent = slices.Clone(run.Recent)
	if run.Current != nil {
		current := *run.Current
		out.Current = &current
	}
	end := out.EndedAt
	if end.IsZero() {
		end = r.now()
	}
	out.Elapsed = max(end.Sub(out.StartedAt), 0)

	return out
}
