package app

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
)

// EventStore is the port to the persisted history.
type EventStore interface {
	// FindEvents returns at most limit events the selection keeps, the
	// latest first, older than beforeID (0: from the latest).
	FindEvents(ctx context.Context, selection core.ActivitySelection, beforeID int64, limit int) ([]core.Event, error)
	// CountEventKinds returns how many events each kind holds under the
	// selection, whatever kinds its criteria ask for.
	CountEventKinds(ctx context.Context, selection core.ActivitySelection) (map[core.EventKind]int, error)
	// DeleteEvents removes events for good and returns how many there were.
	DeleteEvents(ctx context.Context, ids []int64) (int, error)
}

// EventQuery says which events to list: of one media or, for MediaID 0, of
// all, that meet the criteria (ADR 0045).
type EventQuery struct {
	MediaID int64
	// UnitID keeps one film, season or episode of MediaID; for an episode,
	// with its season (ADR 0046). 0: every unit.
	UnitID   int64
	Criteria core.ActivityCriteria
	// BeforeID is the NextBeforeID of the previous page; 0 for the first.
	BeforeID int64
	// Limit 0 means DefaultGrabPageSize.
	Limit int
}

// EventPage is one page of the history, the latest first.
type EventPage struct {
	Items []core.Event
	// NextBeforeID is what to pass to get the next page; 0 when this is
	// the last one.
	NextBeforeID int64
	// Counted is true on the first page, the only one that carries Total
	// and Kinds.
	Counted bool
	// Total is how many events the criteria keep.
	Total int
	// Kinds is how many events each kind would keep with the other criteria
	// as they are; a kind with none is absent.
	Kinds map[core.EventKind]int
}

// History is the use case around what happened to the media of the library
// (EF-41). Events are recorded by the use cases they come from.
type History struct {
	store EventStore
	now   func() time.Time
}

// NewHistory wires the history use case to its port and to the clock that
// reads the last days of the criteria.
func NewHistory(store EventStore, now func() time.Time) *History {
	return &History{store: store, now: now}
}

// List returns a page of the history the query keeps, with its counts on
// the first page.
func (h *History) List(ctx context.Context, query EventQuery) (EventPage, error) {
	limit := query.Limit
	if limit == 0 {
		limit = DefaultGrabPageSize
	}
	if limit < 1 || limit > MaxGrabPageSize || query.MediaID < 0 || query.UnitID < 0 || query.BeforeID < 0 {
		return EventPage{}, fmt.Errorf("%w: a page of history holds 1 to %d events", core.ErrInvalid, MaxGrabPageSize)
	}
	if err := query.Criteria.ValidateFor(core.ActivityHistory); err != nil {
		return EventPage{}, err
	}
	selection := core.ActivitySelection{MediaID: query.MediaID, UnitID: query.UnitID, Criteria: query.Criteria.At(h.now())}

	// One more than asked tells whether another page follows.
	events, err := h.store.FindEvents(ctx, selection, query.BeforeID, limit+1)
	if err != nil {
		return EventPage{}, fmt.Errorf("list events: %w", err)
	}
	page := EventPage{Items: events}
	if len(events) > limit {
		page.Items = events[:limit]
		page.NextBeforeID = page.Items[limit-1].ID
	}
	if query.BeforeID == 0 {
		kinds, err := h.store.CountEventKinds(ctx, selection)
		if err != nil {
			return EventPage{}, fmt.Errorf("count events: %w", err)
		}
		page.Counted, page.Kinds, page.Total = true, kinds, countOf(kinds, selection.Criteria.EventKinds)
	}

	return page, nil
}

// countOf is how many rows the counts hold for the values asked, or for
// all of them when none is.
func countOf[K comparable](counts map[K]int, asked []K) int {
	total := 0
	for value, count := range counts {
		if len(asked) == 0 || slices.Contains(asked, value) {
			total += count
		}
	}

	return total
}

// Delete removes events from the history for good and returns how many there
// were (ADR 0039). An event a webhook was not told of yet is never told.
func (h *History) Delete(ctx context.Context, ids []int64) (int, error) {
	if len(ids) == 0 || len(ids) > MaxBatch {
		return 0, fmt.Errorf("%w: a batch holds 1 to %d events", core.ErrInvalid, MaxBatch)
	}
	deleted, err := h.store.DeleteEvents(ctx, ids)
	if err != nil {
		return 0, fmt.Errorf("delete events: %w", err)
	}

	return deleted, nil
}
