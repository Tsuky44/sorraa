package core

import (
	"slices"
	"strconv"
	"strings"
	"time"
)

// DecisionOutcome says how the last automatic search of a unit ended.
type DecisionOutcome string

// The outcomes of a search.
const (
	// OutcomeAccepted: the engine accepted a release and took it.
	OutcomeAccepted DecisionOutcome = "accepted"
	// OutcomeRejected: releases were found and the engine refused them all.
	OutcomeRejected DecisionOutcome = "rejected"
	// OutcomeNothingFound: no indexer offered a release.
	OutcomeNothingFound DecisionOutcome = "nothing_found"
)

// Valid reports whether o is an outcome the engine records.
func (o DecisionOutcome) Valid() bool {
	return o == OutcomeAccepted || o == OutcomeRejected || o == OutcomeNothingFound
}

// Candidate is the release that came closest to being taken in a search,
// with what the engine concluded of it.
type Candidate struct {
	ReleaseName string
	Indexer     string
	Decision    Decision
}

// UnitDecision is what the engine concluded the last time a unit was looked
// for: the answer to "why is it not here?". MediaID and UnitID name what was
// searched; UnitID is 0 for the whole media.
type UnitDecision struct {
	MediaID    int64
	UnitID     int64
	SearchedAt time.Time
	Outcome    DecisionOutcome
	// Releases is how many releases were weighed.
	Releases int
	// Candidate is the release closest to being taken; nil when none was
	// found.
	Candidate *Candidate
}

// identityWeight makes a rejection that says the release is not the wanted
// title or part count for more than any other reason: such a release is not
// close to being taken, whatever else is right with it.
const identityWeight = 10

// Distance measures how far a decision is from acceptance: the more reasons
// to reject, the farther, and a release for another title or unit is far
// whatever else it gets right. An accepted release is at 0.
func (d Decision) Distance() int {
	distance := 0
	for _, rejection := range d.Rejections {
		switch rejection.Reason {
		case RejectWrongTitle, RejectWrongYear, RejectWrongUnit:
			distance += identityWeight
		default:
			distance++
		}
	}

	return distance
}

// HealthCode names a problem of the installation. The values are stable:
// the API and the webhooks expose them as they are.
type HealthCode string

// The problems the health check looks for.
const (
	// HealthIndexerFailing: an enabled indexer did not answer its last
	// search as its protocol says.
	HealthIndexerFailing HealthCode = "indexer_failing"
	// HealthIndexerPaused: an enabled indexer is left alone for a while, its
	// call limit being reached; information only.
	HealthIndexerPaused HealthCode = "indexer_paused"
	// HealthNoIndexer: no indexer is enabled, nothing can be searched.
	HealthNoIndexer HealthCode = "no_indexer_enabled"
	// HealthDownloadClientUnreachable: an enabled download client refused
	// the login or did not answer.
	HealthDownloadClientUnreachable HealthCode = "download_client_unreachable"
	// HealthNoDownloadClient: no download client is enabled, nothing can be
	// taken.
	HealthNoDownloadClient HealthCode = "no_download_client_enabled"
	// HealthDownloadsStopped: a download client stopped downloads on an
	// error of its own; they wait to be resumed there (ADR 0058).
	HealthDownloadsStopped HealthCode = "downloads_stopped_on_error"
	// HealthRootFolderUnreachable: a root folder is not a directory sorraa
	// can read.
	HealthRootFolderUnreachable HealthCode = "root_folder_unreachable"
	// HealthRootFolderLowSpace: the disk of a root folder is nearly full.
	HealthRootFolderLowSpace HealthCode = "root_folder_low_space"
	// HealthFilesMissing: files the library holds are gone from disk.
	HealthFilesMissing HealthCode = "files_missing"
	// HealthFilesOrphaned: video files under a root folder belong to no
	// media of the library.
	HealthFilesOrphaned HealthCode = "files_orphaned"
)

// HealthSeverity says how much a problem matters.
type HealthSeverity string

// The severities. A problem of severity info is shown but does not make the
// installation degraded.
const (
	HealthError   HealthSeverity = "error"
	HealthWarning HealthSeverity = "warning"
	HealthInfo    HealthSeverity = "info"
)

// Valid reports whether s is a severity.
func (s HealthSeverity) Valid() bool {
	return s == HealthError || s == HealthWarning || s == HealthInfo
}

// The kinds of subject a problem is about.
const (
	SubjectIndexer        = "indexer"
	SubjectDownloadClient = "download_client"
	SubjectRootFolder     = "root_folder"
)

// HealthSubject is what a problem is about.
type HealthSubject struct {
	// Kind is one of the Subject constants; empty when the problem is about
	// none in particular.
	Kind string
	ID   int64
	Name string
}

// HealthIssue is one problem of the installation.
type HealthIssue struct {
	Code     HealthCode
	Severity HealthSeverity
	Subject  HealthSubject
	// Detail says what is wrong, for a person.
	Detail string
	// Since is when the problem was first seen.
	Since time.Time
}

// Key identifies a problem across checks: the same code about the same
// subject is the same problem.
func (i HealthIssue) Key() string {
	return string(i.Code) + ":" + i.Subject.Kind + ":" + strconv.FormatInt(i.Subject.ID, 10)
}

// Degrades reports whether the problem makes the installation degraded.
func (i HealthIssue) Degrades() bool {
	return i.Severity != HealthInfo
}

// HealthStatus is the verdict on the installation.
type HealthStatus string

// The verdicts.
const (
	HealthOK       HealthStatus = "healthy"
	HealthDegraded HealthStatus = "degraded"
)

// Health is the state of the installation at a moment.
type Health struct {
	Status    HealthStatus
	CheckedAt time.Time
	// Issues lists the problems, the most severe first.
	Issues []HealthIssue
}

// NewHealth sums problems into a verdict: degraded as soon as one is more
// than informative.
func NewHealth(issues []HealthIssue, at time.Time) Health {
	rank := func(severity HealthSeverity) int {
		switch severity {
		case HealthError:
			return 0
		case HealthWarning:
			return 1
		default:
			return 2
		}
	}
	sorted := slices.Clone(issues)
	slices.SortStableFunc(sorted, func(a, b HealthIssue) int {
		if d := rank(a.Severity) - rank(b.Severity); d != 0 {
			return d
		}

		return strings.Compare(a.Key(), b.Key())
	})

	health := Health{Status: HealthOK, CheckedAt: at, Issues: sorted}
	if health.Issues == nil {
		health.Issues = []HealthIssue{}
	}
	for _, issue := range sorted {
		if issue.Degrades() {
			health.Status = HealthDegraded

			break
		}
	}

	return health
}

// HealthChange is what a check changed in the state of the installation.
type HealthChange struct {
	// Opened lists the problems that were not there before and degrade.
	Opened []HealthIssue
	// Restored tells that the installation was degraded and no longer is.
	Restored bool
}

// DiffHealth compares the problems of the last check with those of this one.
func DiffHealth(previous, current []HealthIssue) HealthChange {
	known := make(map[string]bool, len(previous))
	wasDegraded := false
	for _, issue := range previous {
		known[issue.Key()] = true
		wasDegraded = wasDegraded || issue.Degrades()
	}

	var change HealthChange
	isDegraded := false
	for _, issue := range current {
		isDegraded = isDegraded || issue.Degrades()
		if issue.Degrades() && !known[issue.Key()] {
			change.Opened = append(change.Opened, issue)
		}
	}
	change.Restored = wasDegraded && !isDegraded

	return change
}

// LowSpaceBytes is the room under which a root folder is nearly full.
const LowSpaceBytes = 5 << 30

// LowDiskSpace reports whether a volume with free bytes available is nearly
// full: under 5 GiB.
func LowDiskSpace(free int64) bool {
	return free < LowSpaceBytes
}

// Events recording the health of the installation in the history. They are
// about no media: their MediaID is 0.
const (
	// EventHealthDegraded: a problem appeared; Message names the problems.
	EventHealthDegraded EventKind = "health_degraded"
	// EventHealthRestored: the installation is healthy again.
	EventHealthRestored EventKind = "health_restored"
)

// WantedFilter keeps some of the units a wanted list holds. The zero value
// keeps everything.
type WantedFilter struct {
	Kind      MediaKind
	MediaID   int64
	ProfileID int64
	// From and To bound the release date of the unit, both included; the
	// zero time sets no bound.
	From time.Time
	To   time.Time
}

// WantedUnit is a film or an episode a list of wanted units holds, for one
// version of its media.
type WantedUnit struct {
	MediaID    int64
	MediaTitle string
	MediaKind  MediaKind
	UnitID     int64
	UnitKind   UnitKind
	// SeasonNumber and EpisodeNumber are meaningful for episodes only.
	SeasonNumber  int
	EpisodeNumber int
	// Title is the title of the episode; empty for a film.
	Title       string
	ReleaseDate time.Time

	VersionID        int64
	VersionName      string
	QualityProfileID int64

	// Held is the quality of the file the version holds, and Cutoff the
	// one the profile wants; empty in the list of missing units.
	Held   Quality
	Cutoff Quality
	// UpgradesAllowed tells whether the profile lets the file be replaced.
	UpgradesAllowed bool

	// LastSearchAt and LastOutcome tell the last automatic search of the
	// unit; the zero time when none ran.
	LastSearchAt time.Time
	LastOutcome  DecisionOutcome
}

// HeldUnit is a wanted unit that a file is held for, as the store lists it
// before the cutoff of its profile is looked at.
type HeldUnit struct {
	WantedUnit
	// FileID is the file held; lists of held units go by it.
	FileID int64
}
