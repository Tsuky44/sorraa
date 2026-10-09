package store_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/store"
)

func TestJobsComeOutWhenDueOldestFirst(t *testing.T) {
	t.Parallel()
	s := open(t, filepath.Join(t.TempDir(), "sorraa.db"))
	ctx := context.Background()
	noon := time.Date(2026, 10, 9, 12, 0, 0, 0, time.UTC)

	for _, job := range []struct {
		key   string
		runAt time.Time
	}{{"late", noon.Add(time.Hour)}, {"second", noon}, {"first", noon.Add(-time.Minute)}} {
		if err := s.EnqueueJob(ctx, "media.refresh", job.key, job.runAt); err != nil {
			t.Fatalf("EnqueueJob() error = %v", err)
		}
	}
	// Work that is already queued is not queued twice, nor moved.
	if err := s.EnqueueJob(ctx, "media.refresh", "late", noon.Add(-time.Hour)); err != nil {
		t.Fatalf("EnqueueJob() of queued work error = %v", err)
	}

	var got []string
	for {
		job, err := s.NextDueJob(ctx, noon)
		if errors.Is(err, store.ErrNoJob) {
			break
		}
		if err != nil {
			t.Fatalf("NextDueJob() error = %v", err)
		}
		if job.Kind != "media.refresh" || job.Attempts != 0 {
			t.Errorf("NextDueJob() = %+v", job)
		}
		got = append(got, job.Key)
		if err := s.DeleteJob(ctx, job.ID); err != nil {
			t.Fatalf("DeleteJob() error = %v", err)
		}
	}
	if len(got) != 2 || got[0] != "first" || got[1] != "second" {
		t.Errorf("due jobs = %v, want [first second]", got)
	}

	if job, err := s.NextDueJob(ctx, noon.Add(time.Hour)); err != nil || job.Key != "late" || !job.RunAt.Equal(noon.Add(time.Hour)) {
		t.Errorf("NextDueJob() an hour later = %+v, %v; want the late job at its first time", job, err)
	}
}

func TestRescheduleJobKeepsItForLater(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "sorraa.db")
	s := open(t, path)
	ctx := context.Background()
	noon := time.Date(2026, 10, 9, 12, 0, 0, 0, time.UTC)

	if err := s.EnqueueJob(ctx, "media.refresh", "7", noon); err != nil {
		t.Fatal(err)
	}
	job, err := s.NextDueJob(ctx, noon)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.RescheduleJob(ctx, job.ID, noon.Add(time.Minute), 1, "metadata source unavailable"); err != nil {
		t.Fatalf("RescheduleJob() error = %v", err)
	}
	if _, err := s.NextDueJob(ctx, noon); !errors.Is(err, store.ErrNoJob) {
		t.Errorf("NextDueJob() before the retry error = %v, want %v", err, store.ErrNoJob)
	}

	// The queue is what survives a restart.
	reopened := open(t, path)
	got, err := reopened.NextDueJob(ctx, noon.Add(time.Minute))
	if err != nil {
		t.Fatalf("NextDueJob() after reopening error = %v", err)
	}
	if got.ID != job.ID || got.Attempts != 1 || got.LastError != "metadata source unavailable" {
		t.Errorf("NextDueJob() after reopening = %+v, want the job with its failure", got)
	}
}
