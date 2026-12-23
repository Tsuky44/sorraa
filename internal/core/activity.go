package core

import (
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// ActivityTab names a part of the activity (ADR 0045): what it lists, and
// what its criteria may ask.
type ActivityTab string

// The tabs of the activity.
const (
	// ActivityQueue: the grabs not in the library yet and not given up:
	// followed in their download client, downloaded and waiting for their
	// import or under it, or whose import failed (ADR 0054).
	ActivityQueue ActivityTab = "queue"
	// ActivityEnded: the others, imported, failed, missing or unneeded.
	ActivityEnded ActivityTab = "ended"
	// ActivityBlocklist: the releases not to be taken again.
	ActivityBlocklist ActivityTab = "blocklist"
	// ActivityHistory: what happened to the media.
	ActivityHistory ActivityTab = "history"
)

// Valid tells whether the tab is one of the activity.
func (t ActivityTab) Valid() bool {
	switch t {
	case ActivityQueue, ActivityEnded, ActivityBlocklist, ActivityHistory:
		return true
	default:
		return false
	}
}

// historyKinds are the kinds of event the history lists.
var historyKinds = []EventKind{
	EventSearched, EventGrabbed, EventImported, EventUpgraded, EventDownloadFailed, EventDownloadStuck, EventImportFailed, EventRenamed, EventDeleted,
}

// Listed tells whether the history lists the events of the kind.
func (k EventKind) Listed() bool {
	return slices.Contains(historyKinds, k)
}

// Valid tells whether the status is one a grab can be in.
func (s GrabStatus) Valid() bool {
	switch s {
	case GrabSent, GrabQueued, GrabDownloading, GrabPaused, GrabStalled,
		GrabCompleted, GrabFailed, GrabMissing, GrabImported, GrabImportFailed, GrabUnneeded:
		return true
	default:
		return false
	}
}

// ActivityCriteria narrows a listing of the activity: the grabs, the
// blocklist, the history (EF-23, EF-41). A zero field keeps every row; the
// criteria add up, and a row meets a list when it meets one of its values.
type ActivityCriteria struct {
	// Search keeps the rows whose release, title of the media, message,
	// indexer or download client contains it; ASCII letters match whatever
	// their case.
	Search string
	// EventKinds is for the history, GrabStatuses for the grabs.
	EventKinds   []EventKind
	GrabStatuses []GrabStatus
	MediaKind    MediaKind
	// Indexers and DownloadClients are names as the rows kept them, so that
	// a renamed or removed indexer is still found.
	Indexers        []string
	DownloadClients []string
	// Since keeps the rows of that time or later, Until those from before
	// it; zero for no bound.
	Since time.Time
	Until time.Time
	// WithinDays keeps the rows of the last days, 0 for no bound; At turns
	// it into Since.
	WithinDays int
}

// The bounds of the criteria of the activity.
const (
	maxActivityValues    = 50
	maxActivityNameRunes = 200
	maxActivityDays      = 36500
)

// Validate reports criteria that cannot narrow anything, wrapping
// ErrInvalid.
func (c ActivityCriteria) Validate() error {
	var problems []string
	if utf8.RuneCountInString(c.Search) > maxSearchRunes {
		problems = append(problems, fmt.Sprintf("search longer than %d characters", maxSearchRunes))
	}
	for _, kind := range c.EventKinds {
		if !kind.Listed() {
			problems = append(problems, fmt.Sprintf("the history lists no event of kind %q", kind))
		}
	}
	for _, status := range c.GrabStatuses {
		if !status.Valid() {
			problems = append(problems, fmt.Sprintf("unknown status %q", status))
		}
	}
	if c.MediaKind != "" && !c.MediaKind.Valid() {
		problems = append(problems, fmt.Sprintf("unknown kind of media %q", c.MediaKind))
	}
	for _, names := range [][]string{c.Indexers, c.DownloadClients} {
		if len(names) > maxActivityValues {
			problems = append(problems, fmt.Sprintf("more than %d names", maxActivityValues))
		}
		for _, name := range names {
			if !isActivityName(name) {
				problems = append(problems, fmt.Sprintf("name %q is empty, longer than %d characters or holds a control character", name, maxActivityNameRunes))
			}
		}
	}
	if !c.Since.IsZero() && !c.Until.IsZero() && c.Since.After(c.Until) {
		problems = append(problems, "since after until")
	}
	if c.WithinDays < 0 || c.WithinDays > maxActivityDays {
		problems = append(problems, fmt.Sprintf("within 0 to %d days", maxActivityDays))
	}
	if len(problems) > 0 {
		return fmt.Errorf("%w: %s", ErrInvalid, strings.Join(problems, "; "))
	}

	return nil
}

func isActivityName(name string) bool {
	if name == "" || utf8.RuneCountInString(name) > maxActivityNameRunes {
		return false
	}

	return !strings.ContainsFunc(name, unicode.IsControl)
}

// ValidateFor validates the criteria and refuses what the tab has no use
// for: a status in the history, a kind of event among the grabs, a status
// or a download client in the blocklist.
func (c ActivityCriteria) ValidateFor(tab ActivityTab) error {
	if !tab.Valid() {
		return fmt.Errorf("%w: unknown tab %q", ErrInvalid, tab)
	}
	if err := c.Validate(); err != nil {
		return err
	}
	switch {
	case tab == ActivityHistory && len(c.GrabStatuses) > 0:
		return fmt.Errorf("%w: the history keeps kinds of event, not statuses", ErrInvalid)
	case tab != ActivityHistory && len(c.EventKinds) > 0:
		return fmt.Errorf("%w: the %s keeps no kind of event", ErrInvalid, tab)
	case tab == ActivityBlocklist && (len(c.GrabStatuses) > 0 || len(c.DownloadClients) > 0):
		return fmt.Errorf("%w: the blocklist keeps no status and no download client", ErrInvalid)
	}

	return nil
}

// At returns the criteria as they apply at the time now: the last days
// asked for become the time they start from, or the later of it and Since.
func (c ActivityCriteria) At(now time.Time) ActivityCriteria {
	if c.WithinDays > 0 {
		if since := now.AddDate(0, 0, -c.WithinDays); since.After(c.Since) {
			c.Since = since
		}
		c.WithinDays = 0
	}

	return c
}

// ActivitySelection is what a listing of the activity keeps: the rows of
// one media, or of all for MediaID 0, that meet criteria read at a time
// (ActivityCriteria.At). Active keeps the grabs still followed in their
// download client, Ended the others; Tab, the grabs of a tab of the
// activity (ADR 0054). GrabScope says which statuses these keep.
type ActivitySelection struct {
	MediaID int64
	// UnitID, with MediaID, keeps the history of one film, season or
	// episode; for an episode, with that of its season (ADR 0046). 0: every
	// unit.
	UnitID   int64
	Active   bool
	Ended    bool
	Tab      ActivityTab
	Criteria ActivityCriteria
}

// ActivityFilter is criteria of a tab of the activity saved under a name.
type ActivityFilter struct {
	ID       int64
	Tab      ActivityTab
	Name     string
	Criteria ActivityCriteria
}

// NewActivityFilter checks a saved filter before it is kept: a name of 1
// to 100 characters, criteria that fit the tab.
func NewActivityFilter(tab ActivityTab, name string, criteria ActivityCriteria) (ActivityFilter, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > maxLibraryFilterNameRunes {
		return ActivityFilter{}, fmt.Errorf("%w: a filter is named with 1 to %d characters", ErrInvalid, maxLibraryFilterNameRunes)
	}
	if err := criteria.ValidateFor(tab); err != nil {
		return ActivityFilter{}, err
	}

	return ActivityFilter{Tab: tab, Name: name, Criteria: criteria}, nil
}
