package core

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

// existingNamed is how many titles, and qualities, the summary of an import
// of existing folders names.
const existingNamed = 5

// NamedCount is a name and how many of it.
type NamedCount struct {
	Name  string
	Count int
}

// ExistingImportSummary is how far an import of existing folders has come,
// or what it came to (ADR 0078): the folders imported one after the other
// from the screen that lists them, the titles they went to, the files they
// brought and their qualities.
type ExistingImportSummary struct {
	// StartedAt tells one import from another.
	StartedAt time.Time
	// Running is an import that may still go on: another folder may follow.
	Running bool
	// Titles counts the titles the files went to, Created those of them
	// the library did not have.
	Titles  int
	Created int
	// Files counts the files brought into the library, Skipped those of the
	// folders left out, Bytes their size.
	Files   int
	Skipped int
	Bytes   int64
	// Elapsed is how long it has run, or ran.
	Elapsed time.Duration
	// Named are the first titles with the files each was given, Qualities
	// the qualities of the files with how many of each.
	Named     []NamedCount
	Qualities []NamedCount
}

// AddTitle counts files given to a title, naming it among the first few.
func (s *ExistingImportSummary) AddTitle(title string, files int) {
	s.Named = countOf(s.Named, title, files, existingNamed)
}

// AddQuality counts a file of a quality.
func (s *ExistingImportSummary) AddQuality(quality Quality) {
	s.Qualities = countOf(s.Qualities, string(quality), 1, 2*existingNamed)
}

// countOf adds n to name in counts, which holds at most limit names.
func countOf(counts []NamedCount, name string, n, limit int) []NamedCount {
	if name == "" {
		return counts
	}
	if at := slices.IndexFunc(counts, func(count NamedCount) bool { return count.Name == name }); at >= 0 {
		counts[at].Count += n

		return counts
	}
	if len(counts) >= limit {
		return counts
	}

	return append(counts, NamedCount{Name: name, Count: n})
}

// ExistingImportNotification is the one message a person is told an import
// of existing folders by: while folders follow one another, what they
// brought so far, then what it came to. A service that can change a message
// changes it as the import goes (ADR 0078).
func ExistingImportNotification(summary ExistingImportSummary, language string) NotificationMessage {
	language = languageOf(language)
	w := messageWords[language]
	message := NotificationMessage{
		Event:    EventExistingImported,
		Language: language,
		Tone:     ToneImport,
		LiveKey:  "existing-" + strconv.FormatInt(summary.StartedAt.UnixNano(), 10),
	}
	count := strconv.Itoa
	if summary.Running {
		message.Headline = w["existing.running"]
		message.Progress = fmt.Sprintf(w["existing.progress"], summary.Titles, summary.Files)
	} else {
		message.Headline = w["existing.done"]
		message.Body = fmt.Sprintf(w["existing.body"], summary.Files, summary.Titles)
	}

	named := make([]string, 0, len(summary.Named))
	for _, title := range summary.Named {
		named = append(named, fmt.Sprintf(w["existing.titleFiles"], title.Name, title.Count))
	}
	if summary.Titles > len(summary.Named) {
		named = append(named, fmt.Sprintf(w["existing.more"], summary.Titles-len(summary.Named)))
	}
	message.Fields = []MessageField{{Name: w["existing.titles"], Value: withNames(count(summary.Titles), named)}}
	if summary.Created > 0 {
		message.Fields = append(message.Fields, MessageField{Name: w["existing.created"], Value: count(summary.Created)})
	}
	message.Fields = append(message.Fields,
		MessageField{Name: w["existing.files"], Value: count(summary.Files)},
		MessageField{Name: w["existing.size"], Value: FormatSize(language, summary.Bytes)},
	)
	if qualities := qualitiesOf(summary.Qualities); qualities != "" {
		message.Fields = append(message.Fields, MessageField{Name: w["existing.qualities"], Value: qualities})
	}
	if summary.Skipped > 0 {
		message.Fields = append(message.Fields, MessageField{Name: w["existing.skipped"], Value: count(summary.Skipped)})
	}
	if !summary.Running && summary.Elapsed > 0 {
		message.Fields = append(message.Fields, MessageField{Name: w["took"], Value: formatTook(summary.Elapsed)})
	}

	return message
}

// qualitiesOf says the qualities most files have, with how many of each.
func qualitiesOf(qualities []NamedCount) string {
	sorted := slices.Clone(qualities)
	slices.SortStableFunc(sorted, func(a, b NamedCount) int { return cmp.Compare(b.Count, a.Count) })
	parts := make([]string, 0, existingNamed)
	for _, quality := range sorted[:min(len(sorted), 3)] {
		parts = append(parts, quality.Name+" ×"+strconv.Itoa(quality.Count))
	}

	return strings.Join(parts, ", ")
}
