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
	pollInterval    = time.Second

	// lease is how long a job that runs is kept out of the queue's way: its
	// row is rescheduled that far ahead while it runs, so that the queue goes
	// on past it. A service that dies meanwhile finds it due after it; one
	// that runs longer renews it.
	lease = 5 * time.Minute
	// busyDelay is how long a due job waits when the lane it belongs to is
	// full.
	busyDelay = 5 * time.Second
	// defaultLaneLimit is how many jobs of one lane run at once.
	defaultLaneLimit = 1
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

// Runner runs the due jobs of the queue, oldest first, each on its own so
// that a job that takes long (the copy of a season) holds none of the
// others up. Jobs of one lane (by default, one kind) run at most limit at a
// time. Handlers and lanes are registered before Run or RunDue is called.
type Runner struct {
	queue    Queue
	now      func() time.Time
	logger   *slog.Logger
	handlers map[string]Handler
	periods  map[string]schedule

	laneOf  map[string]string
	limits  map[string]int
	mu      sync.Mutex
	running map[int64]bool
	inLane  map[string]int
	wg      sync.WaitGroup
}

// New returns a runner on queue. now is the clock.
func New(queue Queue, now func() time.Time, logger *slog.Logger) *Runner {
	return &Runner{
		queue:    queue,
		now:      now,
		logger:   logger,
		handlers: map[string]Handler{},
		periods:  map[string]schedule{},
		laneOf:   map[string]string{},
		limits:   map[string]int{},
		running:  map[int64]bool{},
		inLane:   map[string]int{},
	}
}

// Lane puts kinds in a lane of their own name, where at most limit of their
// jobs run at once. Kinds that must not run together (two that take the
// same release) share a lane of one; a kind left out has a lane of its own,
// of one.
func (r *Runner) Lane(name string, limit int, kinds ...string) {
	r.limits[name] = limit
	for _, kind := range kinds {
		r.laneOf[kind] = name
	}
}

// Handle registers the handler of the jobs of one kind.
func (r *Runner) Handle(kind string, handler Handler) {
	r.handlers[kind] = handler
}

// Every registers a job that runs at start, then again interval after the
// end of each run.
func (r *Runner) Every(kind string, interval time.Duration, handler Handler) {
	r.handlers[kind] = handler
	r.periods[kind] = schedule{
		first: func(now time.Time) time.Time { return now },
		next:  func(now time.Time) time.Time { return now.Add(interval) },
	}
}

// Daily registers a job that runs each day at midnight, local time, and
// not at start: what it does belongs to the turn of the day.
func (r *Runner) Daily(kind string, handler Handler) {
	r.handlers[kind] = handler
	r.periods[kind] = schedule{first: NextMidnight, next: NextMidnight}
}

// schedule says when a periodic job first runs and when it runs again after
// a run that ended at now.
type schedule struct {
	first, next func(now time.Time) time.Time
}

// NextMidnight is the first midnight after now, in the zone of now.
func NextMidnight(now time.Time) time.Time {
	y, m, d := now.Date()

	return time.Date(y, m, d+1, 0, 0, 0, 0, now.Location())
}

// Start queues the periodic jobs that are not in the queue yet. One that is
// keeps its time: a restart does not run it early.
func (r *Runner) Start(ctx context.Context) error {
	for kind, schedule := range r.periods {
		if err := r.queue.EnqueueJob(ctx, kind, "", schedule.first(r.now())); err != nil {
			return fmt.Errorf("schedule %s: %w", kind, err)
		}
	}

	return nil
}

// Run starts the periodic jobs, then starts the jobs as they come due until
// ctx is cancelled, and waits for those under way.
func (r *Runner) Run(ctx context.Context) error {
	if err := r.Start(ctx); err != nil {
		return err
	}

	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()
	for {
		if err := r.dispatchDue(ctx, nil); err != nil && ctx.Err() == nil {
			r.logger.ErrorContext(ctx, "job queue failed", "error", err)
		}
		select {
		case <-ctx.Done():
			r.wg.Wait()

			return nil
		case <-ticker.C:
		}
	}
}

// RunDue starts every job that is due, until none is left or ctx is
// cancelled, and returns once they have ended. It returns an error only when
// the queue itself fails.
func (r *Runner) RunDue(ctx context.Context) error {
	var started sync.WaitGroup
	err := r.dispatchDue(ctx, &started)
	started.Wait()
	// A stop, even one that cuts a query short, is not a queue failure.
	if errors.Is(err, context.Canceled) && ctx.Err() != nil {
		err = nil
	}

	return err
}

// dispatchDue starts the due jobs. A job whose lane is full, or that already
// runs, is put back for a few seconds. started, when not nil, counts the
// jobs started.
func (r *Runner) dispatchDue(ctx context.Context, started *sync.WaitGroup) error {
	for ctx.Err() == nil {
		job, err := r.queue.NextDueJob(ctx, r.now())
		if errors.Is(err, store.ErrNoJob) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("next job: %w", err)
		}

		lane := r.laneName(job.Kind)
		r.mu.Lock()
		if r.running[job.ID] || r.inLane[lane] >= r.limit(lane) {
			wait := busyDelay
			if r.running[job.ID] {
				wait = lease
			}
			r.mu.Unlock()
			if err := r.queue.RescheduleJob(ctx, job.ID, r.now().Add(wait), job.Attempts, job.LastError); err != nil {
				return fmt.Errorf("job %d (%s %q): %w", job.ID, job.Kind, job.Key, err)
			}

			continue
		}
		r.running[job.ID] = true
		r.inLane[lane]++
		r.mu.Unlock()

		if err := r.queue.RescheduleJob(ctx, job.ID, r.now().Add(lease), job.Attempts, job.LastError); err != nil {
			r.finished(job.ID, lane)

			return fmt.Errorf("job %d (%s %q): %w", job.ID, job.Kind, job.Key, err)
		}
		r.wg.Add(1)
		if started != nil {
			started.Add(1)
		}
		go func() {
			defer r.wg.Done()
			if started != nil {
				defer started.Done()
			}
			defer r.finished(job.ID, lane)
			r.runLeased(ctx, job)
		}()
	}

	return nil
}

func (r *Runner) laneName(kind string) string {
	if name, ok := r.laneOf[kind]; ok {
		return name
	}

	return kind
}

func (r *Runner) limit(lane string) int {
	if limit, ok := r.limits[lane]; ok {
		return limit
	}

	return defaultLaneLimit
}

func (r *Runner) finished(id int64, lane string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.running, id)
	r.inLane[lane]--
}

// runLeased runs a job whose row was moved a lease ahead and records its
// outcome. A job interrupted by the stop of the service gets its time back.
func (r *Runner) runLeased(ctx context.Context, job store.Job) {
	err := r.run(ctx, job)
	switch {
	case errors.Is(err, errStopped):
		if err := r.queue.RescheduleJob(context.WithoutCancel(ctx), job.ID, job.RunAt, job.Attempts, job.LastError); err != nil {
			r.logger.ErrorContext(ctx, "job not given back", "job_id", job.ID, "job_kind", job.Kind, "error", err)
		}
	case err != nil && ctx.Err() == nil:
		r.logger.ErrorContext(ctx, "job queue failed", "error", err, "job_id", job.ID, "job_kind", job.Kind)
	}
}

// errStopped says that a job was cut short by the stop of the service.
var errStopped = errors.New("service stopping")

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
		// The service is stopping: the job runs again.
		return errStopped
	default:
	}
	// The outcome is recorded even if the stop comes right now.
	ctx = context.WithoutCancel(ctx)
	schedule, periodic := r.periods[job.Kind]

	switch {
	case err == nil && periodic:
		return r.queue.RescheduleJob(ctx, job.ID, schedule.next(r.now()), 0, "")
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
		return r.queue.RescheduleJob(ctx, job.ID, schedule.next(r.now()), 0, err.Error())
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
