package app

import (
	"context"
	"fmt"

	"github.com/Tsuky44/sorraa/internal/core"
)

// EventStore is the port to the persisted history.
type EventStore interface {
	// Events returns at most limit events, the latest first, older than
	// beforeID (0: from the latest), of one media or, for 0, of all.
	Events(ctx context.Context, mediaID, beforeID int64, limit int) ([]core.Event, error)
}

// EventPage is one page of the history, the latest first.
type EventPage struct {
	Items []core.Event
	// NextBeforeID is what to pass to get the next page; 0 when this is
	// the last one.
	NextBeforeID int64
}

// History is the use case around what happened to the media of the library
// (EF-41). Events are recorded by the use cases they come from.
type History struct {
	store EventStore
}

// NewHistory wires the history use case to its port.
func NewHistory(store EventStore) *History {
	return &History{store: store}
}

// List returns a page of the history: of one media or, for mediaID 0, of
// all. limit 0 means DefaultGrabPageSize.
func (h *History) List(ctx context.Context, mediaID, beforeID int64, limit int) (EventPage, error) {
	if limit == 0 {
		limit = DefaultGrabPageSize
	}
	if limit < 1 || limit > MaxGrabPageSize || mediaID < 0 || beforeID < 0 {
		return EventPage{}, fmt.Errorf("%w: a page of history holds 1 to %d events", core.ErrInvalid, MaxGrabPageSize)
	}

	// One more than asked tells whether another page follows.
	events, err := h.store.Events(ctx, mediaID, beforeID, limit+1)
	if err != nil {
		return EventPage{}, fmt.Errorf("list events: %w", err)
	}
	page := EventPage{Items: events}
	if len(events) > limit {
		page.Items = events[:limit]
		page.NextBeforeID = page.Items[limit-1].ID
	}

	return page, nil
}
