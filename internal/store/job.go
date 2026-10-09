package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/Tsuky44/sorraa/internal/store/sqlcgen"
)

// ErrNoJob reports that no job of the queue is due.
var ErrNoJob = errors.New("no job is due")

// Job is one piece of deferred work waiting in the queue (ADR 0013).
type Job struct {
	ID   int64
	Kind string
	// Key is what the job works on, in the vocabulary of its kind.
	Key   string
	RunAt time.Time
	// Attempts counts the runs that failed so far.
	Attempts  int
	LastError string
}

// EnqueueJob queues work to run at runAt. Work of the same kind and key that
// is already queued stays as it is: nothing is added.
func (s *Store) EnqueueJob(ctx context.Context, kind, key string, runAt time.Time) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		if err := sqlcgen.New(tx).InsertJob(ctx, sqlcgen.InsertJobParams{Kind: kind, Key: key, RunAt: runAt.Unix()}); err != nil {
			return fmt.Errorf("insert job %s %q: %w", kind, key, err)
		}

		return nil
	})
}

// NextDueJob returns the job that has been due the longest at now, or
// ErrNoJob.
func (s *Store) NextDueJob(ctx context.Context, now time.Time) (Job, error) {
	row, err := s.reader().NextDueJob(ctx, now.Unix())
	if errors.Is(err, sql.ErrNoRows) {
		return Job{}, ErrNoJob
	}
	if err != nil {
		return Job{}, fmt.Errorf("select due job: %w", err)
	}

	return Job{
		ID:        row.ID,
		Kind:      row.Kind,
		Key:       row.Key,
		RunAt:     time.Unix(row.RunAt, 0).UTC(),
		Attempts:  int(row.Attempts),
		LastError: row.LastError,
	}, nil
}

// RescheduleJob keeps a job in the queue for another run at runAt, with the
// number of failed attempts and the last failure it carries from now on. A
// job that is gone is left gone.
func (s *Store) RescheduleJob(ctx context.Context, id int64, runAt time.Time, attempts int, lastError string) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		err := sqlcgen.New(tx).RescheduleJob(ctx, sqlcgen.RescheduleJobParams{
			RunAt:     runAt.Unix(),
			Attempts:  int64(attempts),
			LastError: lastError,
			ID:        id,
		})
		if err != nil {
			return fmt.Errorf("update job %d: %w", id, err)
		}

		return nil
	})
}

// DeleteJob takes a job out of the queue: it is done, or given up.
func (s *Store) DeleteJob(ctx context.Context, id int64) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		if err := sqlcgen.New(tx).DeleteJob(ctx, id); err != nil {
			return fmt.Errorf("delete job %d: %w", id, err)
		}

		return nil
	})
}
