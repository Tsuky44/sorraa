package app

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
)

// TidyScanStatus says whether a tidy scan runs, ended, or failed (ADR 0051).
type TidyScanStatus string

// The states of a tidy scan.
const (
	TidyScanRunning TidyScanStatus = "running"
	TidyScanDone    TidyScanStatus = "done"
	TidyScanFailed  TidyScanStatus = "failed"
)

// TidyScanStep is what a running tidy scan is doing.
type TidyScanStep string

// The steps of a tidy scan, in their order.
const (
	// TidyStepLibrary reads what the library holds.
	TidyStepLibrary TidyScanStep = "library"
	// TidyStepFolders reads the folders of the root folders.
	TidyStepFolders TidyScanStep = "folders"
	// TidyStepClassify tells apart what only the whole of a root folder
	// can: which of two unknown copies is kept.
	TidyStepClassify TidyScanStep = "classify"
)

// TidyRootProgress is how far a scan has read one root folder. Its folders
// are what it holds directly: the folder of a title, mostly.
type TidyRootProgress struct {
	RootFolderID int64
	Path         string
	Folders      int
	FoldersDone  int
	Files        int
	// Skipped tells a root folder that could not be read.
	Skipped bool
}

// TidyScan is a tidy scan run in the background: how far it has come, what
// it found so far, and once it ended its report.
type TidyScan struct {
	ID        int64
	Status    TidyScanStatus
	Step      TidyScanStep
	Scheduled bool
	StartedAt time.Time
	EndedAt   time.Time
	// Elapsed is how long the scan has run, or ran, when it was read.
	Elapsed time.Duration
	// Media is how many media of the library were read.
	Media int
	Roots []TidyRootProgress
	// Current is the folder being read, absolute.
	Current    string
	Found      map[TidyCategory]int
	FoundBytes int64
	// Report is there once the scan is done.
	Report *TidyReport
	Error  string
}

func (s *TidyScan) found(items []TidyItem) {
	for _, item := range items {
		s.Found[item.Category]++
		s.FoundBytes += item.Size
	}
}

// clone returns a copy that no later update of s reaches. The report is
// never changed in place, so it is shared.
func (s *TidyScan) clone() TidyScan {
	out := *s
	out.Roots = slices.Clone(s.Roots)
	out.Found = maps.Clone(s.Found)

	return out
}

// snapshot is scan as read now, under t.mu.
func (t *LibraryTidy) snapshot(scan *TidyScan) TidyScan {
	out := scan.clone()
	end := out.EndedAt
	if end.IsZero() {
		end = t.now()
	}
	out.Elapsed = max(end.Sub(out.StartedAt), 0)

	return out
}

// tidyTracker is where a scan says how far it has come.
type tidyTracker struct {
	mu   *sync.Mutex
	scan *TidyScan
}

func newTidyTracker(now time.Time) tidyTracker {
	return tidyTracker{mu: &sync.Mutex{}, scan: &TidyScan{
		Status: TidyScanRunning, Step: TidyStepLibrary, StartedAt: now, Found: map[TidyCategory]int{},
	}}
}

func (t tidyTracker) update(change func(*TidyScan)) {
	t.mu.Lock()
	defer t.mu.Unlock()
	change(t.scan)
}

// WithLifetime has the scans started in the background run under ctx: they
// stop with it. Wait waits for them.
func (t *LibraryTidy) WithLifetime(ctx context.Context) *LibraryTidy {
	t.stopped = ctx.Done()

	return t
}

// Wait returns once no scan started in the background runs any more.
func (t *LibraryTidy) Wait() {
	t.wg.Wait()
}

// StartScan starts a tidy scan in the background and returns it, or returns
// the one that runs already. scheduled tells a scan the schedule started.
// The scan outlives ctx, whose values it keeps: it stops with the lifetime
// of the service.
func (t *LibraryTidy) StartScan(ctx context.Context, scheduled bool) TidyScan {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.latest != nil && t.latest.Status == TidyScanRunning {
		return t.snapshot(t.latest)
	}

	t.scans++
	track := newTidyTracker(t.now())
	track.mu = &t.mu
	track.scan.ID = t.scans
	track.scan.Scheduled = scheduled
	t.latest = track.scan

	scanCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	t.wg.Go(func() {
		defer cancel()
		go func() {
			select {
			case <-t.stopped:
				cancel()
			case <-scanCtx.Done():
			}
		}()
		report, err := t.run(scanCtx, track)
		ended := t.now()
		if err == nil {
			// The schedule counts from the last scan, whoever started it.
			// A clock that cannot be written only brings the next one sooner.
			_ = t.store.SetSetting(context.WithoutCancel(scanCtx), settingTidyLastScan, strconv.FormatInt(ended.Unix(), 10))
		}
		track.update(func(scan *TidyScan) {
			scan.EndedAt = ended
			scan.Current = ""
			if err != nil {
				scan.Status = TidyScanFailed
				scan.Error = err.Error()

				return
			}
			scan.Status = TidyScanDone
			scan.Report = &report
			scan.Found = maps.Clone(report.Counts)
			scan.FoundBytes = report.TotalBytes
		})
	})

	return t.snapshot(track.scan)
}

// LatestScan returns the scan started last since the service started, running
// or ended, and false when there was none.
func (t *LibraryTidy) LatestScan() (TidyScan, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.latest == nil {
		return TidyScan{}, false
	}

	return t.snapshot(t.latest), true
}

type tidyItemKey struct {
	rootFolderID int64
	path         string
	isDir        bool
}

// forget takes what was removed out of the report of the latest scan, so
// that it says what is left when read again: the items removed, the files
// found that replaced a library file, and the findings whose kept file was
// removed (ADR 0052). A duplicate whose kept copy outside the library was
// removed is left alone: it becomes an orphan.
func (t *LibraryTidy) forget(removed []TidyDeleteItem) {
	if len(removed) == 0 {
		return
	}
	gone := map[tidyItemKey]bool{}
	for _, item := range removed {
		gone[tidyItemKey{item.RootFolderID, item.Path, item.IsDir}] = true
		if item.Replacement != nil {
			gone[tidyItemKey{item.Replacement.RootFolderID, item.Replacement.Path, false}] = true
		}
	}

	t.rewrite(func(item TidyItem) (TidyItem, bool) {
		if gone[tidyItemKey{item.RootFolderID, item.Path, item.IsDir}] {
			return item, false
		}
		if item.KeptPath == "" {
			return item, true
		}
		keptRoot := item.KeptRootFolderID
		if keptRoot == 0 {
			keptRoot = item.RootFolderID
		}
		if !gone[tidyItemKey{keptRoot, item.KeptPath, false}] {
			return item, true
		}
		if item.Category == TidyDuplicate && item.KeptMediaFileID == 0 {
			return item.orphaned(), true
		}

		return item, false
	}, false)
}

// orphaned is a duplicate whose kept copy is gone, outside the library: an
// orphan.
func (item TidyItem) orphaned() TidyItem {
	item.Category = TidyOrphan
	item.KeptRootFolderID, item.KeptRootPath, item.KeptPath, item.KeptSize = 0, "", "", 0
	item.KeptQuality, item.KeptResolution, item.KeptLanguages, item.KeptBecause = "", 0, nil, ""

	return item
}

// rewrite changes the report of the latest scan item by item: change returns
// the item as it is now, and false for one that leaves the report. ignored
// counts the items that leave it as ignored.
func (t *LibraryTidy) rewrite(change func(TidyItem) (TidyItem, bool), ignored bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.latest == nil || t.latest.Report == nil {
		return
	}
	old := t.latest.Report
	report := *old
	report.Counts = map[TidyCategory]int{}
	report.TotalBytes = 0
	report.Items = make([]TidyItem, 0, len(old.Items))
	for _, item := range old.Items {
		item, stays := change(item)
		if !stays {
			if ignored {
				report.Ignored++
			}

			continue
		}
		report.Counts[item.Category]++
		report.TotalBytes += item.Size
		report.Items = append(report.Items, item)
	}
	t.latest.Report = &report
	t.latest.Found = maps.Clone(report.Counts)
	t.latest.FoundBytes = report.TotalBytes
}

// TidyEvery is how often the library is scanned on its own.
type TidyEvery string

// The schedules of the tidy scan.
const (
	TidyNever  TidyEvery = "never"
	TidyDaily  TidyEvery = "day"
	TidyWeekly TidyEvery = "week"
)

func (e TidyEvery) period() time.Duration {
	switch e {
	case TidyDaily:
		return 24 * time.Hour
	case TidyWeekly:
		return 7 * 24 * time.Hour
	case TidyNever:
	}

	return 0
}

// TidySchedule is when the library is scanned on its own: never, or once a
// day or a week after the last scan, whoever started it.
type TidySchedule struct {
	Every TidyEvery
	// LastScanAt is when the last scan ended; zero before the first.
	LastScanAt time.Time
	// NextScanAt is when the next one is due; zero when none is.
	NextScanAt time.Time
}

const (
	settingTidyEvery    = "tidy.every"
	settingTidyLastScan = "tidy.last_scan"

	// JobTidySchedule starts a tidy scan when the schedule says one is due.
	JobTidySchedule = "library.tidy_schedule"
	// TidyScheduleInterval is how often the schedule is looked at.
	TidyScheduleInterval = time.Hour
)

// Schedule returns when the library is scanned on its own.
func (t *LibraryTidy) Schedule(ctx context.Context) (TidySchedule, error) {
	schedule := TidySchedule{Every: TidyNever}
	every, found, err := t.store.Setting(ctx, settingTidyEvery)
	if err != nil {
		return schedule, fmt.Errorf("tidy schedule: %w", err)
	}
	if found && TidyEvery(every).period() > 0 {
		schedule.Every = TidyEvery(every)
	}
	last, found, err := t.store.Setting(ctx, settingTidyLastScan)
	if err != nil {
		return schedule, fmt.Errorf("tidy schedule: %w", err)
	}
	if seconds, err := strconv.ParseInt(last, 10, 64); found && err == nil {
		schedule.LastScanAt = time.Unix(seconds, 0).UTC()
	}
	if period := schedule.Every.period(); period > 0 {
		schedule.NextScanAt = t.now().UTC().Truncate(time.Second)
		if !schedule.LastScanAt.IsZero() && schedule.LastScanAt.Add(period).After(schedule.NextScanAt) {
			schedule.NextScanAt = schedule.LastScanAt.Add(period)
		}
	}

	return schedule, nil
}

// SetSchedule changes how often the library is scanned on its own.
func (t *LibraryTidy) SetSchedule(ctx context.Context, every TidyEvery) (TidySchedule, error) {
	if every != TidyNever && every.period() == 0 {
		return TidySchedule{}, fmt.Errorf("%w: tidy schedule %q", core.ErrInvalid, every)
	}
	if err := t.store.SetSetting(ctx, settingTidyEvery, string(every)); err != nil {
		return TidySchedule{}, fmt.Errorf("tidy schedule: %w", err)
	}

	return t.Schedule(ctx)
}

// ScheduleJob is the handler of JobTidySchedule: it starts a scan in the
// background when one is due and none runs.
func (t *LibraryTidy) ScheduleJob(ctx context.Context, _ string) error {
	schedule, err := t.Schedule(ctx)
	if err != nil {
		return err
	}
	if schedule.NextScanAt.IsZero() || schedule.NextScanAt.After(t.now()) {
		return nil
	}
	t.StartScan(ctx, true)

	return nil
}
