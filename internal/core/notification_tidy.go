package core

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

// LibraryTidySummary is how far a removal of tidy findings has come, or what
// it came to (ADR 0076): the items removed, the library files among them
// replaced by the file found, the space freed and the items that failed.
type LibraryTidySummary struct {
	// StartedAt tells one removal from another.
	StartedAt time.Time
	// Running is a removal that goes on; Stopped one stopped when asked.
	Running bool
	Stopped bool
	// Permanent is a removal that deletes for good instead of to the trash.
	Permanent bool
	// Done and Total are the items gone through out of those to remove.
	Done  int
	Total int
	// Deleted counts the items removed, Replaced those of them that were a
	// library file replaced by the file found, Failed the items that failed.
	Deleted    int
	Replaced   int
	Failed     int
	BytesFreed int64
	// Elapsed is how long it has run, or ran; Left how long it should still
	// take, 0 when unknown.
	Elapsed time.Duration
	Left    time.Duration
	// Titles names the first titles whose files were replaced, Failures the
	// first items that failed.
	Titles   []string
	Failures []string
}

// AddTitle names a title whose file was replaced, once and up to a few.
func (s *LibraryTidySummary) AddTitle(title string) {
	s.Titles = namedOnce(s.Titles, title)
}

// AddFailure names an item that failed, once and up to a few.
func (s *LibraryTidySummary) AddFailure(name string) {
	s.Failures = namedOnce(s.Failures, name)
}

// namedOnce adds name to the few names a summary keeps, once.
func namedOnce(names []string, name string) []string {
	if name == "" || len(names) >= libraryRenameFailuresNamed || slices.Contains(names, name) {
		return names
	}

	return append(names, name)
}

// LibraryTidyNotification is the one message a person is told a removal of
// tidy findings by: while it runs, how far it is with a bar, then what it
// came to. A service that can change a message changes it as the removal
// goes (ADR 0076).
func LibraryTidyNotification(summary LibraryTidySummary, language string) NotificationMessage {
	language = languageOf(language)
	w := messageWords[language]
	message := NotificationMessage{
		Event:    EventLibraryTidied,
		Language: language,
		Tone:     ToneDelete,
		LiveKey:  "tidy-" + strconv.FormatInt(summary.StartedAt.UnixNano(), 10),
	}
	count := func(n int) string { return strconv.Itoa(n) }
	freed := FormatSize(language, summary.BytesFreed)
	switch {
	case summary.Running:
		share := 0.0
		if summary.Total > 0 {
			share = float64(summary.Done) / float64(summary.Total)
		}
		message.Headline = fmt.Sprintf(w["tidy.running"], percentOf(share))
		parts := []string{progressBar(share), fmt.Sprintf(w["tidy.items"], count(summary.Done), count(summary.Total))}
		if summary.Left > 0 {
			parts = append(parts, fmt.Sprintf(w["progress.left"], formatDuration(w, summary.Left)))
		}
		message.Progress = strings.Join(parts, " · ")
	case summary.Stopped:
		message.Headline = w["tidy.stopped"]
	default:
		message.Headline = w["tidy.done"]
	}
	if !summary.Running {
		message.Body = fmt.Sprintf(w["tidy.body"], summary.Deleted, freed)
		if summary.Failed > 0 {
			message.Body = fmt.Sprintf(w["tidy.failed"], summary.Deleted, summary.Failed, freed)
		}
	}
	message.Fields = []MessageField{{Name: w["tidy.deleted"], Value: count(summary.Deleted)}}
	if summary.Replaced > 0 {
		message.Fields = append(message.Fields, MessageField{Name: w["tidy.replaced"], Value: withNames(count(summary.Replaced), summary.Titles)})
	}
	message.Fields = append(message.Fields, MessageField{Name: w["tidy.freed"], Value: freed})
	if summary.Failed > 0 {
		message.Fields = append(message.Fields, MessageField{Name: w["library.failures"], Value: withNames(count(summary.Failed), summary.Failures)})
	}
	where := w["tidy.trash"]
	if summary.Permanent {
		where = w["tidy.permanent"]
	}
	message.Fields = append(message.Fields, MessageField{Name: w["tidy.where"], Value: where})
	if !summary.Running && summary.Elapsed > 0 {
		message.Fields = append(message.Fields, MessageField{Name: w["took"], Value: formatTook(summary.Elapsed)})
	}

	return message
}

// withNames is a count followed by the names it holds, between brackets.
func withNames(count string, names []string) string {
	if len(names) == 0 {
		return count
	}

	return count + " (" + strings.Join(names, ", ") + ")"
}
