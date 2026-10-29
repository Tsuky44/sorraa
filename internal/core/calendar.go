package core

import (
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// MaxCalendarDays bounds the span a calendar is asked for.
const MaxCalendarDays = 366

// CalendarEntry is a film or an episode on the day it comes out (EF-40).
type CalendarEntry struct {
	MediaID    int64
	MediaTitle string
	MediaKind  MediaKind
	// TMDBID, TVDBID and IMDBID are the numbers of the media at the
	// metadata sources; 0 and empty when unknown.
	TMDBID   int64
	TVDBID   int64
	IMDBID   string
	UnitID   int64
	UnitKind UnitKind
	// SeasonNumber and EpisodeNumber are meaningful for episodes only.
	SeasonNumber  int
	EpisodeNumber int
	// Title is the title of the episode; empty for a film.
	Title string
	// Date is the day the unit comes out.
	Date      time.Time
	Monitored bool
	// Status says where the unit stands on the day the calendar is read.
	Status UnitStatus
}

// Summary names the entry in one line: the film, or the series with the
// number and the title of the episode.
func (e CalendarEntry) Summary() string {
	if e.UnitKind != UnitKindEpisode {
		return e.MediaTitle
	}
	summary := fmt.Sprintf("%s - S%02dE%02d", e.MediaTitle, e.SeasonNumber, e.EpisodeNumber)
	if e.Title != "" {
		summary += " - " + e.Title
	}

	return summary
}

// icalLineLength is the most bytes a line of an iCalendar file holds.
const icalLineLength = 75

// ICalendar writes entries as an iCalendar file (RFC 5545), one all-day
// event each: what a calendar application subscribes to. now stamps the
// events.
func ICalendar(entries []CalendarEntry, now time.Time) string {
	var out strings.Builder
	line := func(text string) {
		// A long line continues on lines that start with a space; it is
		// never cut inside a character.
		for len(text) > icalLineLength {
			cut := icalLineLength
			for cut > 0 && !utf8.RuneStart(text[cut]) {
				cut--
			}
			out.WriteString(text[:cut] + "\r\n")
			text = " " + text[cut:]
		}
		out.WriteString(text + "\r\n")
	}

	line("BEGIN:VCALENDAR")
	line("VERSION:2.0")
	line("PRODID:-//sorraa//calendar//EN")
	line("CALSCALE:GREGORIAN")
	line("X-WR-CALNAME:sorraa")
	stamp := now.UTC().Format("20060102T150405Z")
	for _, entry := range entries {
		line("BEGIN:VEVENT")
		line("UID:unit-" + strconv.FormatInt(entry.UnitID, 10) + "@sorraa")
		line("DTSTAMP:" + stamp)
		line("DTSTART;VALUE=DATE:" + entry.Date.Format("20060102"))
		line("DTEND;VALUE=DATE:" + entry.Date.AddDate(0, 0, 1).Format("20060102"))
		line("SUMMARY:" + icalText(entry.Summary()))
		line("END:VEVENT")
	}
	line("END:VCALENDAR")

	return out.String()
}

// icalText escapes a text value: backslash, semicolon, comma and line
// breaks.
func icalText(text string) string {
	return strings.NewReplacer(`\`, `\\`, ";", `\;`, ",", `\,`, "\r\n", `\n`, "\n", `\n`, "\r", "").Replace(text)
}
