package jobs_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/jobs"
	"github.com/Tsuky44/sorraa/internal/store"
)

var noon = time.Date(2026, 10, 9, 12, 0, 0, 0, time.UTC)

// clock is a time the test moves by hand.
type clock struct{ now time.Time }

func (c *clock) Now() time.Time { return c.now }

func openStore(ctx context.Context, t *testing.T, path string) *store.Store {
	t.Helper()

	s, err := store.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })

	return s
}

func newRunner(t *testing.T) (*jobs.Runner, *store.Store, *clock) {
	t.Helper()

	s := openStore(context.Background(), t, filepath.Join(t.TempDir(), "sorraa.db"))
	c := &clock{now: noon}

	return jobs.New(s, c.Now, slog.New(slog.NewTextHandler(io.Discard, nil))), s, c
}

func runDue(t *testing.T, runner *jobs.Runner) {
	t.Helper()

	if err := runner.RunDue(context.Background()); err != nil {
		t.Fatalf("RunDue() error = %v", err)
	}
}

func TestRunDueRunsEachDueJobOnce(t *testing.T) {
	t.Parallel()
	runner, s, c := newRunner(t)
	ctx := context.Background()

	var ran []string
	runner.Handle("refresh", func(_ context.Context, key string) error {
		ran = append(ran, key)

		return nil
	})
	for key, runAt := range map[string]time.Time{"now": noon, "later": noon.Add(time.Hour)} {
		if err := s.EnqueueJob(ctx, "refresh", key, runAt); err != nil {
			t.Fatal(err)
		}
	}

	runDue(t, runner)
	runDue(t, runner)
	if len(ran) != 1 || ran[0] != "now" {
		t.Errorf("ran %v, want only the due job, once", ran)
	}

	c.now = noon.Add(time.Hour)
	runDue(t, runner)
	if len(ran) != 2 || ran[1] != "later" {
		t.Errorf("ran %v, want the later job once its time came", ran)
	}
}

func TestAFailedJobIsRetriedLaterThenGivenUp(t *testing.T) {
	t.Parallel()
	runner, s, c := newRunner(t)
	ctx := context.Background()

	runs := 0
	runner.Handle("refresh", func(context.Context, string) error {
		runs++
		if runs == 2 {
			panic("a handler that panics fails, it does not stop the runner")
		}

		return errors.New("source unavailable")
	})
	if err := s.EnqueueJob(ctx, "refresh", "7", noon); err != nil {
		t.Fatal(err)
	}

	runDue(t, runner)
	runDue(t, runner)
	if runs != 1 {
		t.Fatalf("ran %d times, want the failed job to wait before its retry", runs)
	}
	job, err := s.NextDueJob(ctx, noon.Add(time.Minute))
	if err != nil || job.Attempts != 1 || job.LastError != "source unavailable" || !job.RunAt.Equal(noon.Add(time.Minute)) {
		t.Errorf("after a failure the job is %+v, %v; want one attempt, its error, a retry a minute later", job, err)
	}

	// Each retry waits longer than the one before.
	for _, wait := range []time.Duration{time.Minute, 2 * time.Minute, 4 * time.Minute, 8 * time.Minute} {
		c.now = c.now.Add(wait - time.Second)
		before := runs
		runDue(t, runner)
		if runs != before {
			t.Fatalf("the job ran %v after its failure, want it to wait %v", wait-time.Second, wait)
		}
		c.now = c.now.Add(time.Second)
		runDue(t, runner)
	}
	if runs != jobs.MaxAttempts {
		t.Errorf("ran %d times, want %d", runs, jobs.MaxAttempts)
	}

	c.now = c.now.Add(24 * time.Hour)
	runDue(t, runner)
	if _, err := s.NextDueJob(ctx, c.now); runs != jobs.MaxAttempts || !errors.Is(err, store.ErrNoJob) {
		t.Errorf("ran %d times, queue error %v; want the job given up after %d attempts", runs, err, jobs.MaxAttempts)
	}
}

func TestAPeriodicJobComesBackAndSurvivesARestart(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "sorraa.db")
	c := &clock{now: noon}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	ctx := context.Background()

	runs := 0
	start := func() *jobs.Runner {
		runner := jobs.New(openStore(ctx, t, path), c.Now, logger)
		runner.Every("plan", time.Hour, func(context.Context, string) error {
			runs++

			return nil
		})
		if err := runner.Start(ctx); err != nil {
			t.Fatalf("Start() error = %v", err)
		}

		return runner
	}

	runner := start()
	runDue(t, runner)
	runDue(t, runner)
	if runs != 1 {
		t.Fatalf("ran %d times at start, want once", runs)
	}

	// A restart half an hour later neither runs it early nor forgets it.
	c.now = noon.Add(30 * time.Minute)
	runner = start()
	runDue(t, runner)
	if runs != 1 {
		t.Errorf("ran %d times after a restart, want the schedule kept", runs)
	}
	c.now = noon.Add(time.Hour)
	runDue(t, runner)
	if runs != 2 {
		t.Errorf("ran %d times after the interval, want 2", runs)
	}
}

func TestADailyJobRunsAtMidnightAndNotAtStart(t *testing.T) {
	t.Parallel()
	runner, _, c := newRunner(t)
	ctx := context.Background()

	runs := 0
	runner.Daily("trash", func(context.Context, string) error {
		runs++

		return nil
	})
	if err := runner.Start(ctx); err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	runDue(t, runner)
	if runs != 0 {
		t.Fatalf("ran %d times at start, want none before midnight", runs)
	}

	midnight := time.Date(2026, 10, 10, 0, 0, 0, 0, time.UTC)
	c.now = midnight.Add(-time.Second)
	runDue(t, runner)
	if runs != 0 {
		t.Fatalf("ran %d times before midnight, want none", runs)
	}
	c.now = midnight.Add(3 * time.Second)
	runDue(t, runner)
	if runs != 1 {
		t.Fatalf("ran %d times at midnight, want once", runs)
	}
	c.now = midnight.Add(23 * time.Hour)
	runDue(t, runner)
	if runs != 1 {
		t.Errorf("ran %d times during the day, want the next midnight awaited", runs)
	}
	c.now = midnight.AddDate(0, 0, 1)
	runDue(t, runner)
	if runs != 2 {
		t.Errorf("ran %d times the next midnight, want 2", runs)
	}
}

func TestAnInterruptedJobRunsAgain(t *testing.T) {
	t.Parallel()
	runner, s, _ := newRunner(t)

	ctx, stop := context.WithCancel(context.Background())
	runs := 0
	runner.Handle("refresh", func(ctx context.Context, _ string) error {
		runs++
		if runs == 1 {
			// The service stops while the job is at work.
			stop()

			return ctx.Err()
		}

		return nil
	})
	if err := s.EnqueueJob(ctx, "refresh", "7", noon); err != nil {
		t.Fatal(err)
	}

	if err := runner.RunDue(ctx); err != nil {
		t.Fatalf("RunDue() error = %v", err)
	}
	job, err := s.NextDueJob(context.Background(), noon)
	if err != nil || job.Attempts != 0 {
		t.Fatalf("after an interruption the job is %+v, %v; want it still due, without a failed attempt", job, err)
	}

	runDue(t, runner)
	if runs != 2 {
		t.Errorf("ran %d times, want the interrupted job run again", runs)
	}
}

func TestAJobNobodyHandlesIsDropped(t *testing.T) {
	t.Parallel()
	runner, s, _ := newRunner(t)
	ctx := context.Background()

	if err := s.EnqueueJob(ctx, "from-another-version", "", noon); err != nil {
		t.Fatal(err)
	}
	runDue(t, runner)
	if _, err := s.NextDueJob(ctx, noon); !errors.Is(err, store.ErrNoJob) {
		t.Errorf("NextDueJob() error = %v, want the unknown job dropped", err)
	}
}

func TestRunStopsWithItsContext(t *testing.T) {
	t.Parallel()
	runner, s, _ := newRunner(t)

	ctx, stop := context.WithCancel(context.Background())
	runner.Handle("refresh", func(context.Context, string) error {
		stop()

		return nil
	})
	if err := s.EnqueueJob(ctx, "refresh", "7", noon); err != nil {
		t.Fatal(err)
	}

	done := make(chan error, 1)
	go func() { done <- runner.Run(ctx) }()
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("Run() error = %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Run() did not stop with its context")
	}
}

func TestALongJobDoesNotHoldUpTheOthers(t *testing.T) {
	t.Parallel()
	runner, s, _ := newRunner(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	release := make(chan struct{})
	started := make(chan struct{})
	runner.Handle("import", func(context.Context, string) error {
		close(started)
		<-release

		return nil
	})
	tracked := make(chan struct{}, 1)
	runner.Handle("track", func(context.Context, string) error {
		tracked <- struct{}{}

		return nil
	})
	if err := s.EnqueueJob(ctx, "import", "1", noon); err != nil {
		t.Fatal(err)
	}
	go func() { _ = runner.Run(ctx) }()
	<-started

	// The import is under way and does not end: another job still runs.
	if err := s.EnqueueJob(ctx, "track", "", noon); err != nil {
		t.Fatal(err)
	}
	select {
	case <-tracked:
	case <-time.After(15 * time.Second):
		t.Fatal("the other job did not run while the import was under way")
	}
	close(release)
}

func TestJobsOfOneLaneRunOneAtATime(t *testing.T) {
	t.Parallel()
	runner, s, _ := newRunner(t)
	ctx := context.Background()

	var active, peak, runs int
	var mu sync.Mutex
	handler := func(context.Context, string) error {
		mu.Lock()
		active++
		peak = max(peak, active)
		mu.Unlock()
		time.Sleep(20 * time.Millisecond)
		mu.Lock()
		active--
		runs++
		mu.Unlock()

		return nil
	}
	runner.Handle("search", handler)
	runner.Handle("retry", handler)
	runner.Lane("grabbing", 1, "search", "retry")
	for _, kind := range []string{"search", "retry"} {
		if err := s.EnqueueJob(ctx, kind, "1", noon); err != nil {
			t.Fatal(err)
		}
	}

	runDue(t, runner)
	if peak != 1 || runs != 1 {
		t.Errorf("peak %d, runs %d: want one job at a time, the other put back", peak, runs)
	}
}
