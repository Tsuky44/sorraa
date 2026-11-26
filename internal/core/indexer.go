package core

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"
)

// IndexerProtocol is the protocol an indexer speaks.
type IndexerProtocol string

// The indexer protocols (EF-20).
const (
	IndexerNewznab IndexerProtocol = "newznab"
	IndexerTorznab IndexerProtocol = "torznab"
)

// DownloadProtocol is how a release is fetched.
type DownloadProtocol string

// The download protocols.
const (
	DownloadUsenet  DownloadProtocol = "usenet"
	DownloadTorrent DownloadProtocol = "torrent"
)

// The bounds of what an indexer can be set to.
const (
	// DefaultIndexerPriority is the priority of an indexer that states none.
	DefaultIndexerPriority = 25
	// MaxIndexerPriority is the last priority: 1 is asked first.
	MaxIndexerPriority = 50
	// MaxIndexerDailyLimit bounds the calls allowed per day.
	MaxIndexerDailyLimit = 100_000
	// MaxIndexerInterval bounds the pause between two calls.
	MaxIndexerInterval = time.Hour

	maxIndexerNameLength = 100
	maxServiceURLLength  = 500
	// indexerWindow is the period the daily limit counts calls over.
	indexerWindow = 24 * time.Hour
)

// Indexer is a source of releases: a Newznab or Torznab service (EF-20).
type Indexer struct {
	ID       int64
	Name     string
	Protocol IndexerProtocol
	// URL is the address of the service, without its /api endpoint.
	URL string
	// APIKey is a secret (NF-05): sealed wherever it is kept, in clear only
	// in the value handed to the connector. Empty when the indexer needs none.
	APIKey  string
	Enabled bool
	// Priority orders the indexers: 1 is asked first, MaxIndexerPriority last.
	Priority int
	// DailyLimit is the most calls made in 24 hours; 0 sets no limit.
	DailyLimit int
	// MinInterval is the least time between two calls; 0 sets none.
	MinInterval time.Duration
	// MultiLanguages lists the languages, ISO 639-1 codes, that a release
	// of this indexer saying MULTi holds: French on a French tracker.
	// Empty, MULTi guarantees no language (ADR 0032).
	MultiLanguages []string
	Usage          IndexerUsage
}

// IndexerUsage is what the call limits of an indexer are checked against.
type IndexerUsage struct {
	// WindowStart is when the calls started being counted; the count starts
	// over 24 hours later.
	WindowStart time.Time
	Calls       int
	LastCall    time.Time
	// BlockedUntil is when an indexer that asked to be left alone may be
	// called again.
	BlockedUntil time.Time
}

// IndexerDraft is the settings of an indexer as its administrator states
// them.
type IndexerDraft struct {
	Name     string
	Protocol IndexerProtocol
	URL      string
	APIKey   string
	Enabled  bool
	// Priority 0 means DefaultIndexerPriority.
	Priority    int
	DailyLimit  int
	MinInterval time.Duration
	// MultiLanguages lists what MULTi holds on the indexer.
	MultiLanguages []string
}

// NewIndexer validates a draft. It returns an error wrapping ErrInvalid.
func NewIndexer(draft IndexerDraft) (Indexer, error) {
	name := strings.TrimSpace(draft.Name)
	if name == "" || len(name) > maxIndexerNameLength {
		return Indexer{}, fmt.Errorf("%w: an indexer needs a name of at most %d characters", ErrInvalid, maxIndexerNameLength)
	}
	if draft.Protocol != IndexerNewznab && draft.Protocol != IndexerTorznab {
		return Indexer{}, fmt.Errorf("%w: unknown indexer protocol %q", ErrInvalid, draft.Protocol)
	}
	address, err := serviceURL("an indexer", draft.URL)
	if err != nil {
		return Indexer{}, err
	}

	priority := draft.Priority
	if priority == 0 {
		priority = DefaultIndexerPriority
	}
	if priority < 1 || priority > MaxIndexerPriority {
		return Indexer{}, fmt.Errorf("%w: priority %d is not between 1 and %d", ErrInvalid, priority, MaxIndexerPriority)
	}
	if draft.DailyLimit < 0 || draft.DailyLimit > MaxIndexerDailyLimit {
		return Indexer{}, fmt.Errorf("%w: daily limit %d is not between 0 and %d", ErrInvalid, draft.DailyLimit, MaxIndexerDailyLimit)
	}
	if draft.MinInterval < 0 || draft.MinInterval > MaxIndexerInterval {
		return Indexer{}, fmt.Errorf("%w: the pause between calls is not between 0 and %s", ErrInvalid, MaxIndexerInterval)
	}
	multi, err := NormalizeLanguages("what MULTi holds", draft.MultiLanguages)
	if err != nil {
		return Indexer{}, err
	}

	return Indexer{
		Name:        name,
		Protocol:    draft.Protocol,
		URL:         address,
		APIKey:      strings.TrimSpace(draft.APIKey),
		Enabled:     draft.Enabled,
		Priority:    priority,
		DailyLimit:  draft.DailyLimit,
		MinInterval: draft.MinInterval,

		MultiLanguages: multi,
	}, nil
}

// serviceURL checks the address of a service sorraa calls (what names it:
// "an indexer") and returns it without the trailing slash. The address is
// never quoted in an error: administrators paste URLs that hold their key.
func serviceURL(what, raw string) (string, error) {
	// What follows a "#" is the route of a web interface, as in the address
	// copied from a browser ("/#/"): no server ever receives it, and kept it
	// would swallow the path of the API.
	raw, _, _ = strings.Cut(strings.TrimSpace(raw), "#")
	raw = strings.TrimRight(raw, "/")
	if raw == "" || len(raw) > maxServiceURLLength {
		return "", fmt.Errorf("%w: %s needs a URL of at most %d characters", ErrInvalid, what, maxServiceURLLength)
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return "", fmt.Errorf("%w: the URL of %s starts with http:// or https:// and names a host", ErrInvalid, what)
	}
	if parsed.User != nil || parsed.RawQuery != "" {
		return "", fmt.Errorf("%w: the URL of %s carries no credentials or query: they have their own fields", ErrInvalid, what)
	}

	return raw, nil
}

// DownloadProtocol returns how the releases of the indexer are fetched.
func (i Indexer) DownloadProtocol() DownloadProtocol {
	if i.Protocol == IndexerTorznab {
		return DownloadTorrent
	}

	return DownloadUsenet
}

// NextCall returns when the indexer may be called: now when its limits
// allow a call right away, a later time otherwise.
func (i Indexer) NextCall(now time.Time) time.Time {
	next := now
	if i.Usage.BlockedUntil.After(next) {
		next = i.Usage.BlockedUntil
	}
	if i.MinInterval > 0 && !i.Usage.LastCall.IsZero() {
		if spaced := i.Usage.LastCall.Add(i.MinInterval); spaced.After(next) {
			next = spaced
		}
	}
	if i.DailyLimit > 0 && i.Usage.windowOpen(now) && i.Usage.Calls >= i.DailyLimit {
		if reopened := i.Usage.WindowStart.Add(indexerWindow); reopened.After(next) {
			next = reopened
		}
	}

	return next
}

// CallsInWindow returns the calls counted against the daily limit at now.
func (u IndexerUsage) CallsInWindow(now time.Time) int {
	if !u.windowOpen(now) {
		return 0
	}

	return u.Calls
}

// Counted returns the usage after a call made at now.
func (u IndexerUsage) Counted(now time.Time) IndexerUsage {
	if !u.windowOpen(now) {
		u.WindowStart = now
		u.Calls = 0
	}
	u.Calls++
	u.LastCall = now

	return u
}

func (u IndexerUsage) windowOpen(now time.Time) bool {
	return !u.WindowStart.IsZero() && now.Before(u.WindowStart.Add(indexerWindow))
}

// IndexerCaps is what an indexer says about itself.
type IndexerCaps struct {
	// Server is the name the service gives itself; often empty.
	Server string
	// MovieSearch and TVSearch tell whether the indexer has the search
	// made for films and the one made for series.
	MovieSearch bool
	TVSearch    bool
	// MovieParams and TVParams list, in lower case, what each of these
	// searches accepts besides the text: imdbid, tmdbid, tvdbid, season…
	MovieParams []string
	TVParams    []string
}

// ReleaseQuery is what is asked of an indexer.
type ReleaseQuery struct {
	// Recent asks for the latest releases of films and series, whatever
	// they are: the feed of the indexer. Nothing else is looked at then.
	Recent bool
	Kind   MediaKind
	// Text is the title looked for.
	Text string
	// Season and Episode narrow a search for a series; nil asks for any.
	Season  *int
	Episode *int
	// IMDBID, TMDBID and TVDBID are the numbers of the title, when known:
	// an indexer that accepts one is asked by it first (ADR 0033).
	IMDBID string
	TMDBID int64
	TVDBID int64
	// OtherTexts are the other titles to ask for when nothing answers to
	// Text: the original title, the alternative ones.
	OtherTexts []string
}

// Release is a release an indexer offers.
type Release struct {
	IndexerID int64
	Protocol  DownloadProtocol
	// Name is the release name, the text the parser reads.
	Name string
	// GUID identifies the release at its indexer.
	GUID string
	// DownloadURL is where the NZB or the torrent is; it may hold the key
	// of the indexer, and is a secret like it.
	DownloadURL string
	// InfoURL is the page of the release at the indexer, when it has one.
	InfoURL     string
	Size        int64
	PublishedAt time.Time
	// Seeders, Leechers and InfoHash are known for torrents only.
	Seeders  int
	Leechers int
	InfoHash string
	// IMDBID, TMDBID and TVDBID are the numbers of the title the indexer
	// says the release is for; empty and 0 when it says none.
	IMDBID string
	TMDBID int64
	TVDBID int64
	// IndexerName and IndexerPriority are those of the indexer that offers
	// the release, stamped when its answer is read.
	IndexerName     string
	IndexerPriority int
	// Flags lists what the indexer says of the release beyond its name:
	// FlagFreeleech. Empty when it says nothing.
	Flags []string
}

// IndexerFailure is why an indexer could not be asked, or did not answer.
type IndexerFailure string

// The failures of an indexer, as exposed to clients (EA-04).
const (
	IndexerFailureUnreachable   IndexerFailure = "unreachable"
	IndexerFailureUnauthorized  IndexerFailure = "unauthorized"
	IndexerFailureLimited       IndexerFailure = "limited"
	IndexerFailureInvalid       IndexerFailure = "invalid_response"
	IndexerFailureKeyUnreadable IndexerFailure = "key_unreadable"
)

// IndexerLimitedError reports an indexer that asked to be left alone.
type IndexerLimitedError struct {
	// RetryAfter is how long it asked for; 0 when it did not say.
	RetryAfter time.Duration
}

func (e *IndexerLimitedError) Error() string {
	if e.RetryAfter > 0 {
		return fmt.Sprintf("%s for %s", ErrIndexerLimited, e.RetryAfter)
	}

	return ErrIndexerLimited.Error()
}

// Is makes the error match ErrIndexerLimited.
func (e *IndexerLimitedError) Is(target error) bool {
	return target == ErrIndexerLimited
}

// IndexerFailureOf names the failure an error of an indexer stands for, or
// "" when the error is not one.
func IndexerFailureOf(err error) IndexerFailure {
	switch {
	case errors.Is(err, ErrIndexerLimited):
		return IndexerFailureLimited
	case errors.Is(err, ErrIndexerUnauthorized):
		return IndexerFailureUnauthorized
	case errors.Is(err, ErrIndexerUnreachable):
		return IndexerFailureUnreachable
	case errors.Is(err, ErrIndexerInvalidResponse):
		return IndexerFailureInvalid
	case errors.Is(err, ErrIndexerKeyUnreadable):
		return IndexerFailureKeyUnreadable
	default:
		return ""
	}
}
