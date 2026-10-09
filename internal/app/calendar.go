package app

import (
	"context"
	"fmt"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
)

// How far the calendar file calendar applications subscribe to reaches.
const (
	feedDaysBefore = 30
	feedDaysAfter  = 335
	// maxCalendarEntries bounds what one reading of the calendar returns.
	maxCalendarEntries = 5000
)

// CalendarStore is the port to the units by the day they come out.
type CalendarStore interface {
	// Calendar returns the films and episodes that come out from one day
	// to another, both included, by day. Their status is "downloaded"
	// when a file is held, empty otherwise.
	Calendar(ctx context.Context, from, to time.Time, limit int) ([]core.CalendarEntry, error)
}

// CalendarSpan is what comes out from one day to another, both included.
type CalendarSpan struct {
	From    time.Time
	To      time.Time
	Entries []core.CalendarEntry
}

// Calendar is the use case around what comes out when (EF-40): films and
// series on one calendar.
type Calendar struct {
	store CalendarStore
	now   func() time.Time
}

// NewCalendar wires the calendar use case to its port.
func NewCalendar(store CalendarStore, now func() time.Time) *Calendar {
	return &Calendar{store: store, now: now}
}

// Between returns the films and episodes that come out from one day to
// another, both included, at most a year apart. A zero from is a week ago;
// a zero to is four weeks after from.
func (c *Calendar) Between(ctx context.Context, from, to time.Time) (CalendarSpan, error) {
	today := day(c.now())
	if from.IsZero() {
		from = today.AddDate(0, 0, -7)
	}
	if to.IsZero() {
		to = from.AddDate(0, 0, 28)
	}
	from, to = day(from), day(to)
	if to.Before(from) || to.Sub(from) > core.MaxCalendarDays*24*time.Hour {
		return CalendarSpan{}, fmt.Errorf("%w: a calendar goes from a day to a later one, at most %d days apart", core.ErrInvalid, core.MaxCalendarDays)
	}

	entries, err := c.store.Calendar(ctx, from, to, maxCalendarEntries)
	if err != nil {
		return CalendarSpan{}, fmt.Errorf("calendar: %w", err)
	}
	for i, entry := range entries {
		switch {
		case entry.Status != "":
		case entry.Date.After(c.now()):
			entries[i].Status = core.UnitStatusUpcoming
		default:
			entries[i].Status = core.UnitStatusMissing
		}
	}

	return CalendarSpan{From: from, To: to, Entries: entries}, nil
}

// Feed returns the calendar as an iCalendar file: the monitored films and
// episodes of the last month and of the eleven to come.
func (c *Calendar) Feed(ctx context.Context) (string, error) {
	today := day(c.now())
	span, err := c.Between(ctx, today.AddDate(0, 0, -feedDaysBefore), today.AddDate(0, 0, feedDaysAfter))
	if err != nil {
		return "", err
	}

	monitored := span.Entries[:0]
	for _, entry := range span.Entries {
		if entry.Monitored {
			monitored = append(monitored, entry)
		}
	}

	return core.ICalendar(monitored, c.now()), nil
}

// day returns the day of a moment, in UTC, at midnight.
func day(at time.Time) time.Time {
	at = at.UTC()

	return time.Date(at.Year(), at.Month(), at.Day(), 0, 0, 0, 0, time.UTC)
}
