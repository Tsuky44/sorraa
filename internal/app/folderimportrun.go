package app

import (
	"context"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
)

// ExistingImportQuiet is how long after the last folder imported an import
// of existing folders is over: the folders imported from the screen that
// lists them, one after the other, make one import, told by its summary
// (ADR 0078).
const ExistingImportQuiet = 2 * time.Minute

// existingImportRun is the import of existing folders under way: what it
// brought so far, the titles it counted, and the time that ends it once no
// folder follows.
type existingImportRun struct {
	summary core.ExistingImportSummary
	titles  map[int64]bool
	quiet   *time.Timer
	last    time.Time
}

// existingImports is where the folder importer keeps the import of existing
// folders under way.
type existingImports struct {
	mu      sync.Mutex
	run     *existingImportRun
	wait    time.Duration
	wg      sync.WaitGroup
	stopped <-chan struct{}
}

// WithLifetime ends the import of existing folders under way when ctx is
// done, telling it at once: Wait returns once it is told.
func (f *FolderImporter) WithLifetime(ctx context.Context) *FolderImporter {
	f.runs.stopped = ctx.Done()

	return f
}

// WithQuiet sets how long after the last folder imported an import of
// existing folders is over; ExistingImportQuiet when not set.
func (f *FolderImporter) WithQuiet(quiet time.Duration) *FolderImporter {
	f.runs.wait = quiet

	return f
}

// Wait returns once no import of existing folders waits to be told.
func (f *FolderImporter) Wait() {
	f.runs.wg.Wait()
}

// noteImport counts a folder imported in the import of existing folders
// under way, starting one when none is. The import is told once no folder
// follows for a while (ADR 0078).
func (f *FolderImporter) noteImport(ctx context.Context, result FolderImportResult) {
	if len(result.Registered) == 0 {
		return
	}
	quiet := f.runs.wait
	if quiet <= 0 {
		quiet = ExistingImportQuiet
	}
	now := f.now()

	f.runs.mu.Lock()
	defer f.runs.mu.Unlock()
	run := f.runs.run
	if run == nil {
		run = &existingImportRun{
			summary: core.ExistingImportSummary{StartedAt: now, Running: true}, titles: map[int64]bool{}, quiet: time.NewTimer(quiet),
		}
		f.runs.run = run
		// The run is told once over, even after the request that started
		// it is answered.
		told := context.WithoutCancel(ctx)
		f.runs.wg.Go(func() {
			select {
			case <-run.quiet.C:
			case <-f.runs.stopped:
			}
			f.endImport(told, run)
		})
	} else {
		run.quiet.Reset(quiet)
	}
	run.last = now

	summary := &run.summary
	if !run.titles[result.Media.ID] {
		run.titles[result.Media.ID] = true
		summary.Titles++
		if result.Created {
			summary.Created++
		}
	}
	summary.AddTitle(result.Media.Title, len(result.Registered))
	summary.Files += len(result.Registered)
	summary.Skipped += len(result.Skipped)
	for _, file := range result.Registered {
		summary.Bytes += file.Size
		summary.AddQuality(file.Quality)
	}
}

// endImport writes in the history what an import of existing folders came
// to, once no folder followed.
func (f *FolderImporter) endImport(ctx context.Context, run *existingImportRun) {
	f.runs.mu.Lock()
	if f.runs.run == run {
		f.runs.run = nil
	}
	summary := run.summary
	summary.Named, summary.Qualities = slices.Clone(summary.Named), slices.Clone(summary.Qualities)
	summary.Running = false
	summary.Elapsed = max(run.last.Sub(summary.StartedAt), 0)
	f.runs.mu.Unlock()

	event := core.Event{
		Kind: core.EventExistingImported, Message: strconv.Itoa(summary.Files) + " files", ExistingImport: &summary, At: run.last.UTC(),
	}
	// Failing to write the history never undoes what happened.
	if err := f.store.RecordEvent(ctx, event); err != nil {
		f.logger.WarnContext(ctx, "event not recorded", "kind", string(event.Kind), "error", err)
	}
}

// LiveExistingImport returns how far the import of existing folders under
// way has come, and false when none is (ADR 0078).
func (f *FolderImporter) LiveExistingImport() (core.ExistingImportSummary, bool) {
	f.runs.mu.Lock()
	defer f.runs.mu.Unlock()
	run := f.runs.run
	if run == nil {
		return core.ExistingImportSummary{}, false
	}
	summary := run.summary
	summary.Named, summary.Qualities = slices.Clone(summary.Named), slices.Clone(summary.Qualities)
	summary.Elapsed = max(f.now().Sub(summary.StartedAt), 0)

	return summary, true
}
