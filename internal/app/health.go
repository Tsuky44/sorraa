package app

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
)

// The health of the installation is checked by itself (ADR 0024).
const (
	// JobCheckHealth looks at everything that can go wrong.
	JobCheckHealth = "health.check"
	// HealthInterval is how often it runs.
	HealthInterval = 5 * time.Minute
)

// HealthStore is the port to the problems the last check left and to the
// history a change of health is written to.
type HealthStore interface {
	HealthIssues(ctx context.Context) ([]core.HealthIssue, error)
	// ReplaceHealthIssues makes the stored problems exactly the given ones.
	ReplaceHealthIssues(ctx context.Context, issues []core.HealthIssue) error
	// RecordEvent adds an event to the history; one with MediaID 0 is
	// about no media.
	RecordEvent(ctx context.Context, event core.Event) error
}

// HealthCheck looks at one kind of problem. previous holds the problems of
// the last check by key, for a check that cannot tell now what it saw
// before.
type HealthCheck interface {
	Check(ctx context.Context, previous map[string]core.HealthIssue) ([]core.HealthIssue, error)
}

// Health is the use case around the state of the installation: what is
// wrong with it, and telling when it gets worse or better.
type Health struct {
	store  HealthStore
	checks []HealthCheck
	now    func() time.Time
	logger *slog.Logger

	// run serialises the checks; checkedAt is when the last one ended.
	run       sync.Mutex
	mu        sync.Mutex
	checkedAt time.Time
}

// NewHealth wires the health use case to the checks it runs.
func NewHealth(store HealthStore, checks []HealthCheck, now func() time.Time, logger *slog.Logger) *Health {
	return &Health{store: store, checks: checks, now: now, logger: logger}
}

// Current returns the state the last check left, without looking again.
func (h *Health) Current(ctx context.Context) (core.Health, error) {
	issues, err := h.store.HealthIssues(ctx)
	if err != nil {
		return core.Health{}, fmt.Errorf("read health: %w", err)
	}
	h.mu.Lock()
	checkedAt := h.checkedAt
	h.mu.Unlock()

	return core.NewHealth(issues, checkedAt), nil
}

// Check looks at everything, keeps what it finds and writes to the history
// the problems that appeared and the return to health, which is what the
// webhooks tell. A check that cannot run leaves the state as it was.
func (h *Health) Check(ctx context.Context) (core.Health, error) {
	h.run.Lock()
	defer h.run.Unlock()

	stored, err := h.store.HealthIssues(ctx)
	if err != nil {
		return core.Health{}, fmt.Errorf("check health: %w", err)
	}
	previous := make(map[string]core.HealthIssue, len(stored))
	for _, issue := range stored {
		previous[issue.Key()] = issue
	}

	now := h.now().UTC()
	var found []core.HealthIssue
	for _, check := range h.checks {
		issues, err := check.Check(ctx, previous)
		if err != nil {
			return core.Health{}, fmt.Errorf("check health: %w", err)
		}
		for _, issue := range issues {
			// A problem that lasts keeps the day it was first seen.
			if before, lasting := previous[issue.Key()]; lasting {
				issue.Since = before.Since
			} else {
				issue.Since = now
			}
			found = append(found, issue)
		}
	}

	change := core.DiffHealth(stored, found)
	if len(change.Opened) > 0 {
		h.record(ctx, core.Event{Kind: core.EventHealthDegraded, Message: describeIssues(change.Opened), At: now})
	}
	if change.Restored {
		h.record(ctx, core.Event{Kind: core.EventHealthRestored, Message: "no problem is left", At: now})
	}
	if err := h.store.ReplaceHealthIssues(ctx, found); err != nil {
		return core.Health{}, fmt.Errorf("check health: %w", err)
	}

	h.mu.Lock()
	h.checkedAt = now
	h.mu.Unlock()

	return core.NewHealth(found, now), nil
}

// CheckJob is the handler of JobCheckHealth.
func (h *Health) CheckJob(ctx context.Context, _ string) error {
	_, err := h.Check(ctx)

	return err
}

// record writes an event of the history; the check goes on without it.
func (h *Health) record(ctx context.Context, event core.Event) {
	if err := h.store.RecordEvent(ctx, event); err != nil {
		h.logger.WarnContext(ctx, "health event not recorded", "kind", event.Kind, "error", err)
	}
}

// describeIssues names problems in a line a receiver of a webhook can
// show: code and subject, separated by semicolons.
func describeIssues(issues []core.HealthIssue) string {
	parts := make([]string, 0, len(issues))
	for _, issue := range issues {
		part := string(issue.Code)
		if issue.Subject.Name != "" {
			part += " (" + issue.Subject.Name + ")"
		}
		parts = append(parts, part)
	}

	return strings.Join(parts, "; ")
}
