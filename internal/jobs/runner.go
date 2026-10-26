package jobs

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/Tsuky44/sorraa/internal/store"
)

// How a failing job is retried (ADR 0013).
const (
	// MaxAttempts is how many times a job runs before it is given up.
	MaxAttempts = 5

	firstRetryDelay = time.Minute
	maxRetryDelay   = time.Hour
	pollInterval    = 5 * time.Second

	// slowLease is how long a slow job is kept out of the queue's way while
	// it runs; a service that stops meanwhile finds it due again after it.
	slowLease = time.Hour
	// slowBusyDelay is how long a slow job waits when another is running.
	slowBusyDelay = 10 * time.Second
)

// Handler does the work of one kind of job on what key names. It is
// idempotent: a job interrupted by a stop of the service runs again.
type Handler func(ctx context.Context, key string) error

// Queue is the port to the persisted queue.
type Queue interface {
	EnqueueJob(ctx context.Context, kind, key string, runAt time.Time) error
	// NextDueJob returns store.ErrNoJob when nothing is due.
	NextDueJob(ctx context.Context, now time.Time) (store.Job, error)
	RescheduleJob(ctx context.Context, id int64, runAt time.Time, attempts int, lastError string) error
	DeleteJob(ctx context.Context, id int64) error
}

// Runner runs the due jobs of the queue, one at a time, oldest first.
// Handlers are registered before Run or RunDue is called.
type Runner struct {
	queue    Queue
	now      func() time.Time
	logger   *slog.Logger
	handlers map[string]Handler
	periods  map[string]time.Duration

	// slow holds the kinds that run beside the others, one at a time: a
	// job that takes long (a copy of tens of gigabytes) would otherwise keep
	// every other job waiting.
	slow     map[string]bool
	mu       sync.Mutex
	running  map[int64]bool
	slowBusy bool
	wg       sync.WaitGroup
}

// New returns a runner on queue. now is the clock.
func New(queue Queue, now func() time.Time, logger *slog.Logger) *Runner {
	return &Runner{
		queue:    queue,
		now:      now,
		logger:   logger,
		handlers: map[string]Handler{},
		periods:  map[string]time.Duration{},
		slow:     map[string]bool{},
		running:  map[int64]bool{},
	}
}

// Handle registers the handler of the jobs of one kind.
func (r *Runner) Handle(kind string, handler Handler) {
	r.handlers[kind] = handler
}

// HandleSlow registers the handler of the jobs of one kind that may run for
// long: they run beside the other jobs, one at a time, and do not hold them
// up.
func (r *Runner) HandleSlow(kind string, handler Handler) {
	r.handlers[kind] = handler
	r.slow[kind] = true
}

// Every registers a job that runs at start, then again interval after the
// end of each run.
func (r *Runner) Every(kind string, interval time.Duration, handler Handler) {
	r.handlers[kind] = handler
	r.periods[kind] = interval
}

// Start queues the periodic jobs that are not in the queue yet. One that is
// keeps its time: a restart does not run it early.
func (r *Runner) Start(ctx context.Context) error {
	for kind := range r.periods {
		if err := r.queue.EnqueueJob(ctx, kind, "", r.now()); err != nil {
			return fmt.Errorf("schedule %s: %w", kind, err)
		}
	}

	return nil
}

// Run starts the periodic jobs, then runs the jobs as they come due until
// ctx is cancelled.
func (r *Runner) Run(ctx context.Context) error {
	if err := r.Start(ctx); err != nil {
		return err
	}

	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()
	for {
		if err := r.RunDue(ctx); err != nil && ctx.Err() == nil {
			r.logger.ErrorContext(ctx, "job queue failed", "error", err)
		}
		select {
		case <-ctx.Done():
			r.Wait()

			return nil
		case <-ticker.C:
		}
	}
}

// RunDue runs every job that is due, until none is left or ctx is cancelled.
// It returns an error only when the queue itself fails.
func (r *Runner) RunDue(ctx context.Context) error {
	for ctx.Err() == nil {
		job, err := r.queue.NextDueJob(ctx, r.now())
		if errors.Is(err, store.ErrNoJob) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("next job: %w", err)
		}
		if r.slow[job.Kind] {
			if err := r.dispatchSlow(ctx, job); err != nil {
				return fmt.Errorf("job %d (%s %q): %w", job.ID, job.Kind, job.Key, err)
			}

			continue
		}
		if err := r.run(ctx, job); err != nil {
			return fmt.Errorf("job %d (%s %q): %w", job.ID, job.Kind, job.Key, err)
		}
	}

	return nil
}

// dispatchSlow starts a slow job on its own, or puts it back for a few
// seconds when it already runs or another slow job does. While it runs, the
// job is rescheduled a lease ahead, so that the queue goes on past it.
func (r *Runner) dispatchSlow(ctx context.Context, job store.Job) error {
	r.mu.Lock()
	if r.running[job.ID] || r.slowBusy {
		wait := slowBusyDelay
		if r.running[job.ID] {
			wait = slowLease
		}
		r.mu.Unlock()

		return r.queue.RescheduleJob(ctx, job.ID, r.now().Add(wait), job.Attempts, job.LastError)
	}
	r.running[job.ID], r.slowBusy = true, true
	r.mu.Unlock()

	if err := r.queue.RescheduleJob(ctx, job.ID, r.now().Add(slowLease), job.Attempts, job.LastError); err != nil {
		r.mu.Lock()
		delete(r.running, job.ID)
		r.slowBusy = false
		r.mu.Unlock()

		return err
	}
	r.wg.Add(1)
	go func() {
		defer r.wg.Done()
		defer func() {
			r.mu.Lock()
			delete(r.running, job.ID)
			r.slowBusy = false
			r.mu.Unlock()
		}()
		if err := r.run(ctx, job); err != nil && ctx.Err() == nil {
			r.logger.ErrorContext(ctx, "job queue failed", "error", err, "job_id", job.ID, "job_kind", job.Kind)
		}
	}()

	return nil
}

// Wait returns once the slow jobs started have ended.
func (r *Runner) Wait() {
	r.wg.Wait()
}

// run runs one job and records its outcome in the queue.
func (r *Runner) run(ctx context.Context, job store.Job) error {
	logger := r.logger.With("job_id", job.ID, "job_kind", job.Kind, "job_key", job.Key)

	handler, ok := r.handlers[job.Kind]
	if !ok {
		logger.WarnContext(ctx, "job of an unknown kind dropped")

		return r.queue.DeleteJob(ctx, job.ID)
	}

	if _, periodic := r.periods[job.Kind]; !periodic {
		// What a person asked for leaves a trace, even when it finds nothing.
		logger.InfoContext(ctx, "job started", "attempt", job.Attempts+1)
	}
	err := call(ctx, handler, job.Key)
	select {
	case <-ctx.Done():
		// The service is stopping: the job stays as it was and runs again.
		return nil
	default:
	}
	// The outcome is recorded even if the stop comes right now.
	ctx = context.WithoutCancel(ctx)
	period, periodic := r.periods[job.Kind]

	switch {
	case err == nil && periodic:
		return r.queue.RescheduleJob(ctx, job.ID, r.now().Add(period), 0, "")
	case err == nil:
		return r.queue.DeleteJob(ctx, job.ID)
	}

	attempts := job.Attempts + 1
	if attempts < MaxAttempts {
		delay := retryDelay(attempts)
		logger.WarnContext(ctx, "job failed, will retry", "attempt", attempts, "retry_in", delay.String(), "error", err)

		return r.queue.RescheduleJob(ctx, job.ID, r.now().Add(delay), attempts, err.Error())
	}

	logger.ErrorContext(ctx, "job given up", "attempts", attempts, "error", err)
	if periodic {
		return r.queue.RescheduleJob(ctx, job.ID, r.now().Add(period), 0, err.Error())
	}

	return r.queue.DeleteJob(ctx, job.ID)
}

// call runs handler, turning a panic into a failure of the job.
func call(ctx context.Context, handler Handler, key string) (err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("panic: %v", recovered)
		}
	}()

	return handler(ctx, key)
}

// retryDelay is how long a job waits after its nth failure: one minute,
// doubling, up to an hour.
func retryDelay(attempts int) time.Duration {
	delay := firstRetryDelay
	for range attempts - 1 {
		delay *= 2
		if delay >= maxRetryDelay {
			return maxRetryDelay
		}
	}

	return delay
}
