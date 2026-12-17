package app

import (
	"context"
	"path"
	"slices"
	"strconv"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
)

// TidyDeletionStatus says whether a removal run runs or ended (ADR 0075).
type TidyDeletionStatus string

// The states of a removal run.
const (
	TidyDeletionRunning TidyDeletionStatus = "running"
	TidyDeletionDone    TidyDeletionStatus = "done"
	// TidyDeletionStopped is a run stopped when asked, before its end.
	TidyDeletionStopped TidyDeletionStatus = "stopped"
)

// tidyRecentKept is how many of the items removed or failed last a run keeps
// to show.
const tidyRecentKept = 100

// TidyDeletionEntry is an item a removal run went through: removed, freeing
// BytesFreed, or failed with Error, in Elapsed. Copied tells a file copied
// to the trash, its disk having no room to move it there (ADR 0077).
type TidyDeletionEntry struct {
	Item       TidyDeleteItem
	BytesFreed int64
	Error      string
	Elapsed    time.Duration
	Copied     bool
}

// TidyDeletion is a removal of tidy findings run in the background: how far
// it has come, the item being removed, the last ones removed or failed, and
// once it ended its report.
type TidyDeletion struct {
	ID        int64
	Status    TidyDeletionStatus
	Permanent bool
	// Stopping tells a run asked to stop that finishes the item being
	// removed.
	Stopping  bool
	StartedAt time.Time
	EndedAt   time.Time
	// Elapsed is how long the run has run, or ran, when it was read.
	Elapsed time.Duration
	// Done is how many items were removed or failed, out of Total.
	Done       int
	Total      int
	Deleted    int
	Replaced   int
	Failed     int
	BytesFreed int64
	// Current is the item being removed; nil between two. CurrentSince is
	// when it began, CurrentElapsed how long it has taken when read, and
	// Copy how far its copy to the trash has come, when its disk has no room
	// to move it there (ADR 0077).
	Current        *TidyDeleteItem
	CurrentSince   time.Time
	CurrentElapsed time.Duration
	Copy           *core.CopyProgress
	// Copied counts the files copied to the trash for want of room on their
	// disk.
	Copied int
	// Recent holds the last items removed or failed, the latest first.
	Recent []TidyDeletionEntry
	// Titles names the first titles whose library file was replaced,
	// Failures the first items that failed, for its summary (ADR 0076).
	Titles   []string
	Failures []string
	// Report is there once the run is over, done or stopped.
	Report *TidyDeleteReport
}

// deletionTracker is where a removal run says how far it has come. A nil
// tracker takes nothing down: a removal asked for in a request has none.
type deletionTracker struct {
	tidy *LibraryTidy
	run  *TidyDeletion
}

func (d *deletionTracker) update(change func(*TidyDeletion)) {
	if d == nil {
		return
	}
	d.tidy.mu.Lock()
	defer d.tidy.mu.Unlock()
	change(d.run)
}

// removing says which item is being removed now.
func (d *deletionTracker) removing(item TidyDeleteItem) {
	d.update(func(run *TidyDeletion) { run.Current, run.CurrentSince, run.Copy = &item, d.tidy.now(), nil })
}

// watch is what the trash tells how far the copy of the item being removed
// has come; nil when nobody looks.
func (d *deletionTracker) watch() core.CopyWatch {
	if d == nil {
		return nil
	}

	return func(progress core.CopyProgress) {
		d.update(func(run *TidyDeletion) { run.Copy = &progress })
	}
}

// removed counts an item removed, or failed with err, and puts it first of
// the recent ones. title is the title of the media whose library file the
// item replaced; empty for a plain removal.
func (d *deletionTracker) removed(item TidyDeleteItem, freed int64, title string, err error) {
	d.update(func(run *TidyDeletion) {
		run.Done++
		entry := TidyDeletionEntry{Item: item, BytesFreed: freed, Copied: run.Copy != nil}
		if !run.CurrentSince.IsZero() {
			entry.Elapsed = max(d.tidy.now().Sub(run.CurrentSince), 0)
		}
		summary := core.LibraryTidySummary{Titles: run.Titles, Failures: run.Failures}
		if err != nil {
			run.Failed++
			entry.Error, entry.BytesFreed = err.Error(), 0
			summary.AddFailure(path.Base(item.Path))
		} else {
			run.Deleted++
			run.BytesFreed += freed
			if entry.Copied {
				run.Copied++
			}
			if item.Replacement != nil {
				run.Replaced++
				summary.AddTitle(title)
			}
		}
		run.Titles, run.Failures = summary.Titles, summary.Failures
		run.Current, run.CurrentSince, run.Copy = nil, time.Time{}, nil
		run.Recent = slices.Insert(run.Recent[:min(len(run.Recent), tidyRecentKept-1)], 0, entry)
	})
}

// StartDeletion starts in the background what Delete does and returns the
// run at once. A run is refused while another runs
// (core.ErrTidyDeletionRunning). The run outlives ctx, whose values it
// keeps: it stops with the lifetime of the service, after the item being
// removed.
func (t *LibraryTidy) StartDeletion(ctx context.Context, req TidyDeleteRequest) (TidyDeletion, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.deletion != nil && t.deletion.Status == TidyDeletionRunning {
		return TidyDeletion{}, core.ErrTidyDeletionRunning
	}

	t.deletions++
	track := &deletionTracker{tidy: t, run: &TidyDeletion{
		ID: t.deletions, Status: TidyDeletionRunning, Permanent: req.Permanent, StartedAt: t.now(), Total: len(req.Items),
	}}
	t.deletion = track.run

	runCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	t.stopDeletion = cancel
	t.wg.Go(func() {
		defer cancel()
		go func() {
			select {
			case <-t.stopped:
				cancel()
			case <-runCtx.Done():
			}
		}()
		report := t.deleteItems(runCtx, req, track)
		ended := t.now()
		track.update(func(run *TidyDeletion) {
			run.EndedAt, run.Current, run.CurrentSince, run.Copy, run.Report = ended, nil, time.Time{}, nil, &report
			t.stopDeletion = nil
			run.Status = TidyDeletionDone
			if run.Stopping {
				run.Status, run.Stopping = TidyDeletionStopped, false
			}
		})
		// Told once the run is over: a message changed as it ran is then
		// left at its end (ADR 0076).
		t.recordDeletion(runCtx, track.run)
	})

	return t.deletionSnapshot(track.run), nil
}

// WithEvents has a removal run write in the history what it came to, told a
// person in one message (ADR 0076).
func (t *LibraryTidy) WithEvents(events EventRecorder) *LibraryTidy {
	t.events = events

	return t
}

// recordDeletion writes in the history what a removal run came to, once
// over, when it went through an item.
func (t *LibraryTidy) recordDeletion(ctx context.Context, tracked *TidyDeletion) {
	t.mu.Lock()
	run := t.deletionSnapshot(tracked)
	t.mu.Unlock()
	if t.events == nil || run.Done == 0 {
		return
	}
	summary := run.Summary()
	event := core.Event{Kind: core.EventLibraryTidied, Message: strconv.Itoa(run.Deleted) + " items", LibraryTidy: &summary, At: run.EndedAt.UTC()}
	// Failing to write the history never undoes what happened.
	_ = t.events.RecordEvent(context.WithoutCancel(ctx), event)
}

// Summary is how far the run has come, or what it came to, as a person is
// told it (ADR 0076).
func (run TidyDeletion) Summary() core.LibraryTidySummary {
	summary := core.LibraryTidySummary{
		StartedAt: run.StartedAt, Running: run.Status == TidyDeletionRunning, Stopped: run.Status == TidyDeletionStopped,
		Permanent: run.Permanent, Done: run.Done, Total: run.Total, Deleted: run.Deleted, Replaced: run.Replaced, Failed: run.Failed,
		BytesFreed: run.BytesFreed, Elapsed: run.Elapsed, Titles: run.Titles, Failures: run.Failures,
	}
	if summary.Running && run.Done > 0 && run.Done < run.Total {
		summary.Left = run.Elapsed / time.Duration(run.Done) * time.Duration(run.Total-run.Done)
	}

	return summary
}

// LiveTidy returns how far the removal run under way has come, once it went
// through an item, and false when none runs (ADR 0076).
func (t *LibraryTidy) LiveTidy() (core.LibraryTidySummary, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	run := t.deletion
	if run == nil || run.Status != TidyDeletionRunning || run.Done == 0 {
		return core.LibraryTidySummary{}, false
	}

	return t.deletionSnapshot(run).Summary(), true
}

// StopDeletion asks the run id to stop and returns it: the item being
// removed is finished and no other is begun. A run that ended already is
// returned as it is; only the latest run can be stopped
// (core.ErrTidyDeletionNotFound).
func (t *LibraryTidy) StopDeletion(id int64) (TidyDeletion, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.deletion == nil || t.deletion.ID != id {
		return TidyDeletion{}, core.ErrTidyDeletionNotFound
	}
	if t.deletion.Status == TidyDeletionRunning && t.stopDeletion != nil {
		t.deletion.Stopping = true
		t.stopDeletion()
	}

	return t.deletionSnapshot(t.deletion), nil
}

// LatestDeletion returns the removal run started last since the service
// started, running or ended, and false when there was none.
func (t *LibraryTidy) LatestDeletion() (TidyDeletion, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.deletion == nil {
		return TidyDeletion{}, false
	}

	return t.deletionSnapshot(t.deletion), true
}

// deletionSnapshot is run as read now, under t.mu: a copy no later update
// reaches. The report is never changed once set, so it is shared.
func (t *LibraryTidy) deletionSnapshot(run *TidyDeletion) TidyDeletion {
	out := *run
	out.Recent = slices.Clone(run.Recent)
	out.Titles, out.Failures = slices.Clone(run.Titles), slices.Clone(run.Failures)
	if run.Current != nil {
		current := *run.Current
		out.Current = &current
	}
	if run.Copy != nil {
		copied := *run.Copy
		out.Copy = &copied
	}
	end := out.EndedAt
	if end.IsZero() {
		end = t.now()
	}
	out.Elapsed = max(end.Sub(out.StartedAt), 0)
	if !out.CurrentSince.IsZero() {
		out.CurrentElapsed = max(end.Sub(out.CurrentSince), 0)
	}

	return out
}
