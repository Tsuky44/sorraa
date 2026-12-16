package core

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

// libraryRenameFailuresNamed is how many titles whose files failed a summary
// names.
const libraryRenameFailuresNamed = 5

// LibraryRenameSummary is how far a rename of the library has come, or what
// it came to (ADR 0075): the files renamed and failed, the films and series
// they belong to and the episodes they hold.
type LibraryRenameSummary struct {
	// StartedAt tells one rename from another.
	StartedAt time.Time
	// Running is a rename that goes on; Stopped one stopped when asked.
	Running bool
	Stopped bool
	// Done and Total are the files gone through out of those to rename.
	Done  int
	Total int
	// Renamed and Failed count files; Movies and Series the media whose
	// files were renamed, Episodes the episodes their files hold.
	Renamed  int
	Failed   int
	Movies   int
	Series   int
	Episodes int
	// Elapsed is how long it has run, or ran; Left how long it should still
	// take, 0 when unknown.
	Elapsed time.Duration
	Left    time.Duration
	// Failures names the first titles whose files failed.
	Failures []string
}

// AddFailure names a title whose file failed, once and up to a few.
func (s *LibraryRenameSummary) AddFailure(title string) {
	if len(s.Failures) < libraryRenameFailuresNamed && !slices.Contains(s.Failures, title) {
		s.Failures = append(s.Failures, title)
	}
}

// LibraryRenameNotification is the one message a person is told a rename of
// the library by: while it runs, how far it is with a bar, then what it
// came to. A service that can change a message changes it as the rename
// goes (ADR 0075).
func LibraryRenameNotification(summary LibraryRenameSummary, language string) NotificationMessage {
	language = languageOf(language)
	w := messageWords[language]
	message := NotificationMessage{
		Event:    EventLibraryRenamed,
		Language: language,
		Tone:     ToneRename,
		LiveKey:  "rename-" + strconv.FormatInt(summary.StartedAt.UnixNano(), 10),
	}
	count := func(n int) string { return strconv.Itoa(n) }
	switch {
	case summary.Running:
		share := 0.0
		if summary.Total > 0 {
			share = float64(summary.Done) / float64(summary.Total)
		}
		message.Headline = fmt.Sprintf(w["library.renaming"], percentOf(share))
		parts := []string{progressBar(share), fmt.Sprintf(w["library.files"], count(summary.Done), count(summary.Total))}
		if summary.Left > 0 {
			parts = append(parts, fmt.Sprintf(w["progress.left"], formatDuration(w, summary.Left)))
		}
		message.Progress = strings.Join(parts, " · ")
	case summary.Stopped:
		message.Headline = w["library.stopped"]
	default:
		message.Headline = w["library.renamed"]
	}
	if !summary.Running {
		message.Body = fmt.Sprintf(w["files.renamed"], summary.Renamed)
		if summary.Failed > 0 {
			message.Body = fmt.Sprintf(w["library.failed"], summary.Renamed, summary.Failed)
		}
	}
	message.Fields = []MessageField{
		{Name: w["library.movies"], Value: count(summary.Movies)},
		{Name: w["library.series"], Value: count(summary.Series)},
		{Name: w["library.episodes"], Value: count(summary.Episodes)},
	}
	if summary.Failed > 0 {
		failures := count(summary.Failed)
		if len(summary.Failures) > 0 {
			failures += " (" + strings.Join(summary.Failures, ", ") + ")"
		}
		message.Fields = append(message.Fields, MessageField{Name: w["library.failures"], Value: failures})
	}
	if !summary.Running && summary.Elapsed > 0 {
		message.Fields = append(message.Fields, MessageField{Name: w["took"], Value: formatTook(summary.Elapsed)})
	}

	return message
}
