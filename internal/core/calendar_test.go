package core_test

import (
	"strings"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
)

func TestCalendarEntrySummary(t *testing.T) {
	t.Parallel()

	tests := map[string]core.CalendarEntry{
		"The Matrix":                           {MediaTitle: "The Matrix", UnitKind: core.UnitKindMovie},
		"Breaking Bad - S01E02 - Cat's in Bag": {MediaTitle: "Breaking Bad", UnitKind: core.UnitKindEpisode, SeasonNumber: 1, EpisodeNumber: 2, Title: "Cat's in Bag"},
		"Breaking Bad - S12E104":               {MediaTitle: "Breaking Bad", UnitKind: core.UnitKindEpisode, SeasonNumber: 12, EpisodeNumber: 104},
	}
	for want, entry := range tests {
		if got := entry.Summary(); got != want {
			t.Errorf("Summary() = %q, want %q", got, want)
		}
	}
}

func TestICalendar(t *testing.T) {
	t.Parallel()

	day := func(d int) time.Time { return time.Date(2026, 10, d, 0, 0, 0, 0, time.UTC) }
	entries := []core.CalendarEntry{
		{MediaID: 1, MediaTitle: "The Matrix", UnitID: 10, UnitKind: core.UnitKindMovie, Date: day(9)},
		{
			MediaID: 2, MediaTitle: `Law & Order; "SVU", again`, UnitID: 21, UnitKind: core.UnitKindEpisode, SeasonNumber: 1, EpisodeNumber: 2,
			Title: "A very long title that goes on and on, far beyond what one line of an iCalendar file may hold, é", Date: day(31),
		},
	}
	now := time.Date(2026, 10, 9, 12, 30, 0, 0, time.UTC)

	got := core.ICalendar(entries, now)
	if !strings.HasPrefix(got, "BEGIN:VCALENDAR\r\nVERSION:2.0\r\n") || !strings.HasSuffix(got, "END:VCALENDAR\r\n") {
		t.Fatalf("ICalendar() does not open and close a calendar:\n%s", got)
	}
	for _, want := range []string{
		"PRODID:-//sorraa//calendar//EN\r\n",
		"BEGIN:VEVENT\r\nUID:unit-10@sorraa\r\nDTSTAMP:20261009T123000Z\r\nDTSTART;VALUE=DATE:20261009\r\nDTEND;VALUE=DATE:20261010\r\nSUMMARY:The Matrix\r\nEND:VEVENT\r\n",
		"UID:unit-21@sorraa\r\n",
		// The end of an all-day event is the day after, across a month.
		"DTSTART;VALUE=DATE:20261031\r\nDTEND;VALUE=DATE:20261101\r\n",
		// Commas, semicolons and backslashes are escaped; quotes are not.
		`SUMMARY:Law & Order\; "SVU"\, again - S01E02 - A very long title that goes`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("ICalendar() lacks %q:\n%s", want, got)
		}
	}
	// No line is longer than 75 bytes; a long one continues on lines that
	// start with a space, never cut inside a character.
	unfolded := strings.ReplaceAll(got, "\r\n ", "")
	if !strings.Contains(unfolded, "far beyond what one line of an iCalendar file may hold\\, é\r\n") {
		t.Errorf("ICalendar() does not unfold to the whole summary:\n%s", unfolded)
	}
	for _, line := range strings.Split(got, "\r\n") {
		if len(line) > 75 {
			t.Errorf("line of %d bytes, want at most 75: %q", len(line), line)
		}
		if !strings.Contains(line, "\ufffd") && strings.ToValidUTF8(line, "\ufffd") != line {
			t.Errorf("line cut inside a character: %q", line)
		}
	}

	if empty := core.ICalendar(nil, now); !strings.Contains(empty, "BEGIN:VCALENDAR") || strings.Contains(empty, "VEVENT") {
		t.Errorf("ICalendar(nothing) = %q, want an empty calendar", empty)
	}
}
