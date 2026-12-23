package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
)

// The bounds of a page of grabs.
const (
	DefaultGrabPageSize = 50
	MaxGrabPageSize     = 200
)

// FoundReleases is the port to the releases searches find.
type FoundReleases interface {
	// Found returns core.ErrReleaseExpired for a release that is not, or
	// no longer, known.
	Found(id string) (FoundRelease, error)
	// Search asks the indexers and decides on each release, the one to
	// prefer first.
	Search(ctx context.Context, request ReleaseSearchRequest) (ReleaseSearch, error)
	// Recent reads the feeds of the indexers and returns the releases
	// worth taking, the one to prefer first.
	Recent(ctx context.Context) ([]FoundRelease, error)
}

// TorrentFetcher is the port to what a torrent release is downloaded from.
type TorrentFetcher interface {
	FetchTorrent(ctx context.Context, address string) (core.ReleaseFile, error)
}

// DownloadSender is the port to the download clients.
type DownloadSender interface {
	// For returns core.ErrNoDownloadClient when no enabled client speaks
	// the protocol.
	For(ctx context.Context, protocol core.DownloadProtocol) (core.DownloadClient, error)
	Send(ctx context.Context, client core.DownloadClient, download core.Download) error
	// Client returns core.ErrDownloadClientNotFound for a client that was
	// removed.
	Client(ctx context.Context, id int64) (core.DownloadClient, error)
	States(ctx context.Context, client core.DownloadClient, ids []string) (map[string]core.DownloadState, error)
}

// GrabStore is the port to the persisted grabs.
type GrabStore interface {
	CreateGrab(ctx context.Context, grab core.Grab) (core.Grab, error)
	// Grabs returns at most limit grabs, the latest first, older than
	// beforeID (0: from the latest), of one media or, for 0, of all;
	// activeOnly keeps those still followed in their download client.
	Grabs(ctx context.Context, mediaID, beforeID int64, activeOnly bool, limit int) ([]core.Grab, error)
	// FindGrabs returns at most limit grabs the selection keeps, the
	// latest first, older than beforeID (0: from the latest).
	FindGrabs(ctx context.Context, selection core.ActivitySelection, beforeID int64, limit int) ([]core.Grab, error)
	// CountGrabStatuses returns how many grabs each status holds under the
	// selection, whatever statuses its criteria ask for.
	CountGrabStatuses(ctx context.Context, selection core.ActivitySelection) (map[core.GrabStatus]int, error)
	UpdateGrabState(ctx context.Context, grab core.Grab) error
	// UpdateGrabStates is UpdateGrabState for several grabs, in one
	// transaction.
	UpdateGrabStates(ctx context.Context, grabs []core.Grab) error
	// Grab returns core.ErrGrabNotFound for an unknown grab.
	Grab(ctx context.Context, id int64) (core.Grab, error)
	// BlockRelease puts a release on the blocklist of its media, once.
	BlockRelease(ctx context.Context, blocked core.BlockedRelease) error
	// PauseUpgrade makes a unit rest after an upgrade went wrong.
	PauseUpgrade(ctx context.Context, pause core.UpgradePause) error
	// RecordEvent adds an event to the history of its media (EF-41).
	RecordEvent(ctx context.Context, event core.Event) error
	// UnitSearches and SaveUnitSearch keep what the active search
	// remembers of the units of a media (EF-10).
	UnitSearches(ctx context.Context, mediaID int64) (map[int64]core.UnitSearch, error)
	SaveUnitSearch(ctx context.Context, search core.UnitSearch) error
	// RelaunchGrab records that the user of a stuck grab asked for another
	// release (ADR 0066); core.ErrGrabNotFound for an unknown grab.
	RelaunchGrab(ctx context.Context, id int64, at time.Time) error
	// ForgetGrab removes a grab; core.ErrGrabNotFound for an unknown one.
	ForgetGrab(ctx context.Context, id int64) error
	// UnblockGrab takes off the blocklist what a failed grab put there and
	// returns how many entries went.
	UnblockGrab(ctx context.Context, grab core.Grab) (int, error)
	// QueuedJobs returns at most limit jobs of a kind waiting in the queue,
	// in the order they were queued.
	QueuedJobs(ctx context.Context, kind string, limit int) ([]core.QueuedJob, error)
	// DownloadsUnderWay counts the downloads a client has under way, and
	// DownloadLoads those of each enabled client with a limit (ADR 0055).
	DownloadsUnderWay(ctx context.Context, clientID int64) (int, error)
	DownloadLoads(ctx context.Context) ([]core.DownloadLoad, error)
	WaitingRequests
}

// ImportWatch is the port to the imports under way.
type ImportWatch interface {
	// Importing returns the grabs being imported now.
	Importing() []int64
	// ImportRun returns where the import of a grab stands, and whether it
	// runs.
	ImportRun(grabID int64) (core.ImportRun, bool)
}

// JobRetryGrab looks for another release after the grab whose identifier
// is the key failed (EF-23).
const JobRetryGrab = "grab.retry"

// JobStuckGrab looks for another release past the grab whose identifier is
// the key, stuck (ADR 0066).
const JobStuckGrab = "grab.stuck"

// failedByUser is the message of a grab its user gave up on.
const failedByUser = string(core.ReasonFailedByUser)

// The download clients are asked about the grabs under way (EF-23).
const (
	// JobTrackDownloads follows every active grab in its download client.
	JobTrackDownloads = "downloads.track"
	// TrackInterval is how often it runs (ADR 0050). Each pass asks a client
	// only about the grabs due at the pace of their status
	// (core.Grab.FollowDue): those that download every 10 s, those that wait
	// or stall every 2 min. The progress bars of the interface and of the
	// tools that read the grabs draw from what this records. The client is
	// asked for the torrents of those grabs only (by info hash), never for the
	// whole of its list, and what it says is recorded in one transaction.
	TrackInterval = 5 * time.Second

	// firstSilence is how long a client that did not answer is left alone
	// before it is asked again; each pass it still does not answer doubles
	// it, up to lastSilence.
	firstSilence = 30 * time.Second
	lastSilence  = 5 * time.Minute

	// maxTracked bounds the grabs followed in one pass.
	maxTracked = 1000

	// WatchFor is how long a grab read with a watch is asked about at every
	// pass, whatever the pace of its status; maxWatched bounds the grabs
	// watched at once (ADR 0054).
	WatchFor   = time.Minute
	maxWatched = 20
)

// GrabQuery says which grabs to list.
type GrabQuery struct {
	// MediaID keeps the grabs of one media; 0 means of all.
	MediaID int64
	// ActiveOnly keeps the grabs still followed in their download client,
	// EndedOnly the others; not both. Tab keeps the grabs of a tab of the
	// activity (ADR 0054); not with either.
	ActiveOnly bool
	EndedOnly  bool
	Tab        core.ActivityTab
	// Criteria narrow the grabs further (ADR 0045).
	Criteria core.ActivityCriteria
	// BeforeID is the NextBeforeID of the previous page; 0 for the first.
	BeforeID int64
	// Limit 0 means DefaultGrabPageSize.
	Limit int
}

// GrabPage is one page of the grabs, the latest first.
type GrabPage struct {
	Items []core.Grab
	// NextBeforeID is what to pass to get the next page; 0 when this is
	// the last one.
	NextBeforeID int64
	// Counted is true on the first page, the only one that carries Total
	// and Statuses.
	Counted bool
	// Total is how many grabs the query keeps.
	Total int
	// Statuses is how many grabs each status would keep with the other
	// criteria as they are; a status with none is absent.
	Statuses map[core.GrabStatus]int
	// Next says, by grab, what each waits for next (ADR 0054); Imports, on
	// the first page, how the imports stand.
	Next    map[int64]GrabNext
	Imports ImportLoad
	// Downloads is, on the first page, how full each client with a limit is
	// (ADR 0055).
	Downloads []core.DownloadLoad
}

// GrabNext is what a grab waits for next, read at the time it is listed
// (ADR 0054).
type GrabNext struct {
	// CheckAt is, for a grab followed in its client, when the client is next
	// asked about it; zero for the others.
	CheckAt time.Time
	// Import is where the import of a downloaded grab stands while it is not
	// done; nil when none is planned.
	Import *ImportJob
	// Run says how far the import is, while it runs (ADR 0062).
	Run *core.ImportRun
}

// ImportJobState says where an import that is not done stands.
type ImportJobState string

// Where an import stands.
const (
	// ImportRunning: the importer is placing the files.
	ImportRunning ImportJobState = "running"
	// ImportWaiting: its job waits for a place among the imports.
	ImportWaiting ImportJobState = "waiting"
	// ImportRetrying: the last try stopped on an unexpected error; the job
	// waits to be tried again.
	ImportRetrying ImportJobState = "retrying"
)

// ImportJob is where the import of a downloaded grab stands, as the job
// queue and the importer say.
type ImportJob struct {
	State ImportJobState
	// Attempts counts the tries that stopped on an unexpected error.
	Attempts int
	// NextTryAt and LastError are, while retrying, when the next try starts
	// and the error the last one stopped on.
	NextTryAt time.Time
	LastError string
}

// ImportLoad is how many imports run, how many wait for a place, and how
// many run at once.
type ImportLoad struct {
	Running, Waiting, AtOnce int
}

// Grabs is the use cases around taking releases (ADR 0015).
type Grabs struct {
	found   FoundReleases
	fetcher TorrentFetcher
	clients DownloadSender
	store   GrabStore
	queue   JobQueue
	media   MediaReader
	now     func() time.Time
	logger  *slog.Logger
	space   *SpaceGuard
	imports ImportWatch

	// silent holds, by download client, the clients that did not answer
	// the last time they were asked. It is only a pace: a restart asks them
	// at once. watched holds, by grab, until when a grab read with a watch
	// is asked about at every pass.
	mu      sync.Mutex
	silent  map[int64]silence
	watched map[int64]time.Time
}

// silence is how long a download client has not answered.
type silence struct {
	// misses counts the passes in a row it did not answer; until is when it
	// is asked again.
	misses int
	until  time.Time
}

// WithSpaceGuard makes the grabs refuse a release the root folder of its
// version has no room for.
func (g *Grabs) WithSpaceGuard(space *SpaceGuard) *Grabs {
	g.space = space

	return g
}

// WithImports makes the grabs say which of their imports run (ADR 0054).
func (g *Grabs) WithImports(imports ImportWatch) *Grabs {
	g.imports = imports

	return g
}

// NewGrabs wires the grab use cases to their ports.
func NewGrabs(
	found FoundReleases, fetcher TorrentFetcher, clients DownloadSender, store GrabStore, queue JobQueue, media MediaReader,
	now func() time.Time, logger *slog.Logger,
) *Grabs {
	return &Grabs{
		found: found, fetcher: fetcher, clients: clients, store: store, queue: queue, media: media, now: now, logger: logger,
		silent: map[int64]silence{}, watched: map[int64]time.Time{},
	}
}

// Grab takes a release a search found: downloads what it is fetched from,
// hands it to the download client of its protocol, filed under the
// category of the kind of media, and records the grab.
//
// Whether the engine accepted the release is not looked at: taking one by
// hand is the user's decision.
func (g *Grabs) Grab(ctx context.Context, releaseID string) (core.Grab, error) {
	found, err := g.found.Found(releaseID)
	if err != nil {
		return core.Grab{}, fmt.Errorf("grab release: %w", err)
	}

	grab, err := g.take(ctx, found, choiceFor(core.TriggerManual, found, nil))
	if errors.Is(err, errUnderWay) {
		// Taken already: the grab it is under way with is what was asked.
		return grab, nil
	}

	return grab, err
}

// errUnderWay is what take says of a release already under way: no grab is
// made, the one it is under way with is returned along with it.
var errUnderWay = errors.New("release already under way")

// take hands a found release to a download client and records the grab,
// with why it was taken. A release already under way for the same version,
// by its name or its torrent, is not taken again: take returns its grab and
// errUnderWay.
func (g *Grabs) take(ctx context.Context, found FoundRelease, choice core.Choice) (core.Grab, error) {
	release := found.Release

	underWay, err := g.underWay(ctx, found)
	if err != nil {
		return core.Grab{}, fmt.Errorf("grab %q: %w", release.Name, err)
	}
	if grab, taken := sameRelease(underWay, release.Name, ""); taken {
		return grab, g.kept(ctx, grab)
	}
	if err := g.checkRoom(ctx, found); err != nil {
		return core.Grab{}, fmt.Errorf("grab %q: %w", release.Name, err)
	}
	client, err := g.clients.For(ctx, release.Protocol)
	if err != nil {
		return core.Grab{}, fmt.Errorf("grab %q: %w", release.Name, err)
	}
	if release.Protocol != core.DownloadTorrent {
		return core.Grab{}, fmt.Errorf("grab %q: %w: %s", release.Name, core.ErrNoDownloadClient, release.Protocol)
	}
	if choice.Trigger != core.TriggerManual {
		if err := g.checkLoad(ctx, client); err != nil {
			return core.Grab{}, fmt.Errorf("grab %q: %w", release.Name, err)
		}
	}

	file, err := g.fetcher.FetchTorrent(ctx, release.DownloadURL)
	if err != nil {
		return core.Grab{}, fmt.Errorf("grab %q: %w", release.Name, err)
	}
	hash, err := file.InfoHash()
	if err != nil {
		return core.Grab{}, fmt.Errorf("grab %q: %w: %w", release.Name, core.ErrIndexerInvalidResponse, err)
	}
	if grab, taken := sameRelease(underWay, "", hash); taken {
		return grab, g.kept(ctx, grab)
	}

	download := core.Download{Name: release.Name, File: file, Category: client.CategoryFor(found.MediaKind)}
	if err := g.clients.Send(ctx, client, download); err != nil {
		return core.Grab{}, fmt.Errorf("grab %q: %w", release.Name, err)
	}

	// The client has the release from here on: a grab that cannot be
	// recorded is reported, the download goes on.
	taken := g.now()
	grab, err := g.store.CreateGrab(ctx, core.Grab{
		MediaID:          found.MediaID,
		UnitID:           found.UnitID,
		VersionID:        found.VersionID,
		IndexerID:        release.IndexerID,
		Indexer:          found.Indexer,
		DownloadClientID: client.ID,
		DownloadClient:   client.Name,
		ReleaseName:      release.Name,
		GUID:             release.GUID,
		Protocol:         release.Protocol,
		Size:             release.Size,
		DownloadID:       hash,
		Status:           core.GrabSent,
		GrabbedAt:        taken,
		RequestedAt:      g.requestedAt(ctx, found, choice, taken),
		Choice:           &choice,
	})
	if err != nil {
		return core.Grab{}, fmt.Errorf("record the grab of %q: %w", release.Name, err)
	}
	event := grab.Event(core.EventGrabbed, "", grab.GrabbedAt)
	event.Quality = found.Info.Quality()
	g.record(ctx, event)

	return grab, nil
}

// requestedAt returns when what a release brings was asked for, zero when
// nobody waits for it: nothing asked for it, or it improves a file held. The
// time is only told: failing to read it does not stop the grab.
func (g *Grabs) requestedAt(ctx context.Context, found FoundRelease, choice core.Choice, at time.Time) time.Time {
	if choice.Held != nil {
		return time.Time{}
	}
	media, err := g.media.Media(ctx, found.MediaID)
	if err == nil {
		var waiting []core.Request
		if waiting, err = waitingRequests(ctx, g.store, media, math.MaxInt64, at); err == nil {
			return core.AskedAt(media, found.UnitID, waiting, 0)
		}
	}
	g.logger.WarnContext(ctx, "time of the request not read", "media_id", found.MediaID, "error", err)

	return time.Time{}
}

// underWay returns the grabs of the version a release is found for whose
// download is under way or done and waiting for its import.
func (g *Grabs) underWay(ctx context.Context, found FoundRelease) ([]core.Grab, error) {
	grabs, err := g.store.Grabs(ctx, found.MediaID, 0, false, maxTracked)
	if err != nil {
		return nil, err
	}

	return slices.DeleteFunc(grabs, func(grab core.Grab) bool {
		return grab.VersionID != found.VersionID || !grab.Status.Active() && grab.Status != core.GrabCompleted
	}), nil
}

// sameRelease returns the grab among those under way whose release has the
// name (whatever its case) or the torrent given; an empty one is not looked at.
func sameRelease(underWay []core.Grab, name, downloadID string) (core.Grab, bool) {
	for _, grab := range underWay {
		if name != "" && strings.EqualFold(grab.ReleaseName, name) || downloadID != "" && strings.EqualFold(grab.DownloadID, downloadID) {
			return grab, true
		}
	}

	return core.Grab{}, false
}

// kept says that a release was not taken again, as the grab it is under way
// with, and returns errUnderWay.
func (g *Grabs) kept(ctx context.Context, grab core.Grab) error {
	g.logger.InfoContext(ctx, "release already under way, not taken again", "grab_id", grab.ID, "unit_id", grab.UnitID, "release", grab.ReleaseName)

	return fmt.Errorf("grab %q: %w", grab.ReleaseName, errUnderWay)
}

// choiceFor is why a found release is taken (ADR 0039), among the releases
// weighed with it for the same unit, the one to prefer first; weighed holds
// the release taken, and is empty for a release taken by hand.
func choiceFor(trigger core.GrabTrigger, found FoundRelease, weighed []FoundRelease) core.Choice {
	target := found.Weighed
	choice := core.Choice{
		Trigger: trigger, Decision: found.Decision, Profile: target.Profile.Terms(), Held: target.Held, Weighed: len(weighed),
	}
	if target.Held != nil {
		choice.Gains = target.Profile.Gains(*target.Held, core.HeldFile{
			Quality: found.Decision.Quality, Revision: found.Info.Revision, Languages: found.Info.Languages,
			// What the file will score, not what its indexer adds (ADR 0060).
			SubtitleLanguages: found.Info.SubtitleLanguages, FormatScore: found.Decision.FileFormatScore,
		}, target.OriginalLanguage)
	}
	var others []core.Contender
	for i := range weighed {
		if weighed[i].Decision.Accepted {
			choice.Accepted++
		}
		if weighed[i].ID == found.ID {
			continue
		}
		others = append(others, contenderOf(weighed[i]))
	}
	choice.Others = core.Alternatives(contenderOf(found), others)

	return choice
}

// contenderOf is a found release as a choice weighs it.
func contenderOf(found FoundRelease) core.Contender {
	return core.Contender{
		ReleaseName: found.Release.Name, Indexer: found.Indexer, Size: found.Release.Size, Seeders: found.Release.Seeders,
		Published: found.Release.PublishedAt.Unix(), Decision: found.Decision,
	}
}

// checkRoom refuses a release that does not fit in the root folder of the
// version it is taken for. Where the room cannot be told, it goes through.
func (g *Grabs) checkRoom(ctx context.Context, found FoundRelease) error {
	if g.space == nil || found.Release.Size <= 0 {
		return nil
	}
	media, err := g.media.Media(ctx, found.MediaID)
	if err != nil {
		return nil //nolint:nilerr // the grab fails on its own account if the media is gone
	}

	return g.space.checkRoot(ctx, media, found.VersionID, found.Release.Size)
}

// checkLoad refuses, with core.ErrDownloadClientFull, to hand a client a
// download by itself once it has as many under way as its limit allows
// (ADR 0055). A release taken by hand does not ask.
func (g *Grabs) checkLoad(ctx context.Context, client core.DownloadClient) error {
	if client.MaxActiveDownloads <= 0 {
		return nil
	}
	underWay, err := g.store.DownloadsUnderWay(ctx, client.ID)
	if err != nil {
		return err
	}
	if load := (core.DownloadLoad{ClientID: client.ID, Client: client.Name, UnderWay: underWay, Limit: client.MaxActiveDownloads}); load.Full() {
		return fmt.Errorf("%w: %s has %d of %d", core.ErrDownloadClientFull, client.Name, underWay, client.MaxActiveDownloads)
	}

	return nil
}

// Full reports whether the client that takes torrents has as many downloads
// under way as its limit allows: an automatic search would take nothing, it
// is not worth asking the indexers (ADR 0055). Without such a client, take
// says so on its own.
func (g *Grabs) Full(ctx context.Context) (bool, error) {
	client, err := g.clients.For(ctx, core.DownloadTorrent)
	if errors.Is(err, core.ErrNoDownloadClient) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	err = g.checkLoad(ctx, client)
	if errors.Is(err, core.ErrDownloadClientFull) {
		return true, nil
	}

	return false, err
}

// record adds an event to the history. The history is an account of what
// happened: failing to write it never undoes what happened.
func (g *Grabs) record(ctx context.Context, event core.Event) {
	if err := g.store.RecordEvent(ctx, event); err != nil {
		g.logger.WarnContext(ctx, "event not recorded", "media_id", event.MediaID, "kind", string(event.Kind), "error", err)
	}
}

// List returns a page of grabs, the latest first, with its counts on the
// first page.
func (g *Grabs) List(ctx context.Context, query GrabQuery) (GrabPage, error) {
	limit := query.Limit
	if limit == 0 {
		limit = DefaultGrabPageSize
	}
	if limit < 1 || limit > MaxGrabPageSize || query.MediaID < 0 || query.BeforeID < 0 {
		return GrabPage{}, fmt.Errorf("%w: a page of grabs holds 1 to %d of them", core.ErrInvalid, MaxGrabPageSize)
	}
	if query.ActiveOnly && query.EndedOnly {
		return GrabPage{}, fmt.Errorf("%w: a grab is either still followed or ended", core.ErrInvalid)
	}
	if query.Tab != "" && (query.ActiveOnly || query.EndedOnly || (query.Tab != core.ActivityQueue && query.Tab != core.ActivityEnded)) {
		return GrabPage{}, fmt.Errorf("%w: the grabs are of the queue or of the ended ones, and a tab goes without active or ended", core.ErrInvalid)
	}
	tab := core.ActivityQueue
	if query.EndedOnly || query.Tab == core.ActivityEnded {
		tab = core.ActivityEnded
	}
	if err := query.Criteria.ValidateFor(tab); err != nil {
		return GrabPage{}, err
	}
	selection := core.ActivitySelection{
		MediaID: query.MediaID, Active: query.ActiveOnly, Ended: query.EndedOnly, Tab: query.Tab, Criteria: query.Criteria.At(g.now()),
	}

	// One more than asked tells whether another page follows.
	grabs, err := g.store.FindGrabs(ctx, selection, query.BeforeID, limit+1)
	if err != nil {
		return GrabPage{}, fmt.Errorf("list grabs: %w", err)
	}
	page := GrabPage{Items: grabs}
	if len(grabs) > limit {
		page.Items = grabs[:limit]
		page.NextBeforeID = page.Items[limit-1].ID
	}
	if query.BeforeID == 0 {
		statuses, err := g.store.CountGrabStatuses(ctx, selection)
		if err != nil {
			return GrabPage{}, fmt.Errorf("count grabs: %w", err)
		}
		page.Counted, page.Statuses, page.Total = true, statuses, countOf(statuses, selection.Criteria.GrabStatuses)
		if page.Downloads, err = g.store.DownloadLoads(ctx); err != nil {
			return GrabPage{}, fmt.Errorf("list grabs: %w", err)
		}
	}
	page.Next, page.Imports, err = g.nextOf(ctx, page.Items, page.Counted)
	if err != nil {
		return GrabPage{}, fmt.Errorf("list grabs: %w", err)
	}

	return page, nil
}

// Get returns a grab, with what it waits for next. With watch, a grab
// followed in its client is asked about at every pass for WatchFor
// (ADR 0054). It returns core.ErrGrabNotFound for an unknown grab.
func (g *Grabs) Get(ctx context.Context, id int64, watch bool) (core.Grab, GrabNext, error) {
	grab, err := g.store.Grab(ctx, id)
	if err != nil {
		return core.Grab{}, GrabNext{}, fmt.Errorf("read grab %d: %w", id, err)
	}
	if watch && grab.Status.Active() {
		g.watch(grab.ID, g.now())
	}
	next, _, err := g.nextOf(ctx, []core.Grab{grab}, false)
	if err != nil {
		return core.Grab{}, GrabNext{}, fmt.Errorf("read grab %d: %w", id, err)
	}

	return grab, next[grab.ID], nil
}

// watch has the tracking ask about a grab at every pass until WatchFor
// from now; past maxWatched, the grab watched the least long gives way.
func (g *Grabs) watch(id int64, now time.Time) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.watched[id] = now.Add(WatchFor)
	for len(g.watched) > maxWatched {
		oldest, first := int64(0), time.Time{}
		for other, until := range g.watched {
			if first.IsZero() || until.Before(first) {
				oldest, first = other, until
			}
		}
		delete(g.watched, oldest)
	}
}

// watchedAt tells whether a grab is watched at now, and lets go of the
// watches that ran out.
func (g *Grabs) watchedAt(id int64, now time.Time) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	until, known := g.watched[id]
	if known && !now.Before(until) {
		delete(g.watched, id)

		return false
	}

	return known
}

// nextOf says what each grab waits for next: when its client is next asked
// about it, and where its import stands. withLoad adds how the imports stand
// as a whole; the job queue is read only when something needs it.
func (g *Grabs) nextOf(ctx context.Context, grabs []core.Grab, withLoad bool) (map[int64]GrabNext, ImportLoad, error) {
	now := g.now()
	next := make(map[int64]GrabNext, len(grabs))
	importable := withLoad
	for _, grab := range grabs {
		if grab.Status.Active() {
			next[grab.ID] = GrabNext{CheckAt: g.checkAt(grab, now)}
		}
		importable = importable || grab.Status.Importable() && grab.Status.Pending()
	}
	if !importable {
		return next, ImportLoad{}, nil
	}

	queued, err := g.store.QueuedJobs(ctx, JobImportGrab, maxTracked)
	if err != nil {
		return nil, ImportLoad{}, fmt.Errorf("read the imports: %w", err)
	}
	running := map[int64]bool{}
	if g.imports != nil {
		for _, id := range g.imports.Importing() {
			running[id] = true
		}
	}
	jobs := make(map[int64]core.QueuedJob, len(queued))
	load := ImportLoad{Running: len(running), AtOnce: ImportsAtOnce}
	for _, job := range queued {
		id, ok := mediaIDOf(job.Key)
		if !ok {
			continue
		}
		jobs[id] = job
		if !running[id] && job.Attempts == 0 {
			load.Waiting++
		}
	}
	for _, grab := range grabs {
		if grab.Status.Importable() && grab.Status.Pending() {
			next[grab.ID] = GrabNext{Import: importJobOf(jobs[grab.ID], running[grab.ID]), Run: g.importRun(grab.ID, running[grab.ID])}
		}
	}

	return next, load, nil
}

// importRun is where the import of a grab stands, nil when it does not run.
func (g *Grabs) importRun(grabID int64, running bool) *core.ImportRun {
	if !running {
		return nil
	}
	run, found := g.imports.ImportRun(grabID)
	if !found {
		return nil
	}

	return &run
}

// importJobOf is where the import of a grab stands: running while the
// importer is on it, waiting or retrying while its job is queued, nil when
// none is.
func importJobOf(job core.QueuedJob, running bool) *ImportJob {
	switch {
	case running:
		return &ImportJob{State: ImportRunning, Attempts: job.Attempts}
	case job.Key == "":
		return nil
	case job.Attempts > 0:
		return &ImportJob{State: ImportRetrying, Attempts: job.Attempts, NextTryAt: job.RunAt, LastError: job.LastError}
	default:
		return &ImportJob{State: ImportWaiting}
	}
}

// checkAt is when the client of a grab followed is next asked about it: at
// the pace of its status, at the next pass while it is watched, and not
// before its client is asked again after a missed answer.
func (g *Grabs) checkAt(grab core.Grab, now time.Time) time.Time {
	at := grab.FollowAt()
	g.mu.Lock()
	defer g.mu.Unlock()
	if until, watched := g.watched[grab.ID]; watched && now.Before(until) {
		if pass := grab.UpdatedAt.Add(TrackInterval); pass.Before(at) {
			at = pass
		}
	}
	if quiet, silent := g.silent[grab.DownloadClientID]; silent && quiet.until.After(at) {
		at = quiet.until
	}

	return at
}

// TrackJob is the handler of JobTrackDownloads.
func (g *Grabs) TrackJob(ctx context.Context, _ string) error {
	return g.Track(ctx)
}

// Track asks each download client about the grabs it was handed that are
// still under way and due at the pace of their status (ADR 0050), and
// records what it says: progress, completion, failure. A client that does
// not answer leaves its grabs as they are and is left alone a while, longer
// each pass it stays silent, before it is asked again; a client that was
// removed leaves them missing.
func (g *Grabs) Track(ctx context.Context) error {
	active, err := g.store.Grabs(ctx, 0, 0, true, maxTracked)
	if err != nil {
		return fmt.Errorf("track downloads: %w", err)
	}

	now := g.now()
	byClient := map[int64][]core.Grab{}
	for _, grab := range active {
		if grab.FollowDue(now) || g.watchedAt(grab.ID, now) {
			byClient[grab.DownloadClientID] = append(byClient[grab.DownloadClientID], grab)
		}
	}
	for clientID, grabs := range byClient {
		if err := g.trackClient(ctx, clientID, grabs); err != nil {
			return fmt.Errorf("track downloads: %w", err)
		}
	}

	return nil
}

func (g *Grabs) trackClient(ctx context.Context, clientID int64, grabs []core.Grab) error {
	now := g.now()

	client, err := g.clients.Client(ctx, clientID)
	if errors.Is(err, core.ErrDownloadClientNotFound) {
		missing := make([]core.Grab, 0, len(grabs))
		for _, grab := range grabs {
			grab.Status, grab.Speed, grab.ETA, grab.UpdatedAt = core.GrabMissing, 0, 0, now
			grab.Message = core.ReasonClientRemoved.Say()
			missing = append(missing, grab)
		}

		return g.store.UpdateGrabStates(ctx, missing)
	}
	if err != nil {
		return err
	}
	if g.silentAt(clientID, now) {
		return nil
	}

	ids := make([]string, 0, len(grabs))
	for _, grab := range grabs {
		ids = append(ids, grab.DownloadID)
	}
	states, err := g.clients.States(ctx, client, ids)
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		// Not ours to fix, and not a reason to stop following the others;
		// asking a client that drowns again at once would only add to it.
		wait := g.unheard(clientID, now)
		g.logger.WarnContext(ctx, "download client not heard", "download_client_id", clientID, "error", err, "next_try_in", wait.String())

		return nil
	}
	g.heard(ctx, clientID)

	// What changed is recorded at once, then acted on.
	var followed, before []core.Grab
	for _, grab := range grabs {
		state, known := states[grab.DownloadID]
		if next := grab.Followed(state, known, now); next != grab {
			followed, before = append(followed, next), append(before, grab)
		}
	}
	if err := g.store.UpdateGrabStates(ctx, followed); err != nil {
		return err
	}

	for i, grab := range followed {
		if was := before[i].Status; grab.Status != was {
			level := slog.LevelInfo
			if onlyTheFlowChanged(was, grab.Status) {
				level = slog.LevelDebug
			}
			g.logger.Log(ctx, level, "grab changed", "grab_id", grab.ID, "release", grab.ReleaseName,
				"status", string(grab.Status), "previous_status", string(was))
		}
		if grab.BecameStuck(before[i], now) {
			g.logger.InfoContext(ctx, "grab stuck", "grab_id", grab.ID, "release", grab.ReleaseName, "stalled_since", grab.StatusSince)
			if err := g.queue.EnqueueJob(ctx, JobStuckGrab, strconv.FormatInt(grab.ID, 10), now); err != nil {
				return fmt.Errorf("queue the search past stuck grab %d: %w", grab.ID, err)
			}
		}
		if grab.Status == core.GrabFailed {
			if err := g.failed(ctx, grab, GiveUpOptions{Blocklist: true, SearchAgain: true}); err != nil {
				return err
			}
		}
		if grab.Status == core.GrabCompleted {
			if err := g.queue.EnqueueJob(ctx, JobImportGrab, strconv.FormatInt(grab.ID, 10), now); err != nil {
				return fmt.Errorf("queue the import of grab %d: %w", grab.ID, err)
			}
		}
	}

	return nil
}

// onlyTheFlowChanged tells a change between downloading and stalled: the
// client saying whether data arrives right now, which flips back and forth
// on a weak swarm and is worth no line of the log above debug.
func onlyTheFlowChanged(from, to core.GrabStatus) bool {
	flow := func(status core.GrabStatus) bool { return status == core.GrabDownloading || status == core.GrabStalled }

	return flow(from) && flow(to)
}

// silentAt tells whether a download client that did not answer is still
// left alone at now.
func (g *Grabs) silentAt(clientID int64, now time.Time) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	quiet, known := g.silent[clientID]

	return known && now.Before(quiet.until)
}

// unheard records that a download client did not answer at now, and
// returns how long it is left alone: firstSilence, doubled for each pass in a
// row it stayed silent, up to lastSilence.
func (g *Grabs) unheard(clientID int64, now time.Time) time.Duration {
	g.mu.Lock()
	defer g.mu.Unlock()
	quiet := g.silent[clientID]
	quiet.misses++
	wait := firstSilence
	for range quiet.misses - 1 {
		if wait >= lastSilence {
			break
		}
		wait *= 2
	}
	wait = min(wait, lastSilence)
	quiet.until = now.Add(wait)
	g.silent[clientID] = quiet

	return wait
}

// heard records that a download client answered; one that was silent is
// asked at the pace of its grabs again.
func (g *Grabs) heard(ctx context.Context, clientID int64) {
	g.mu.Lock()
	quiet, was := g.silent[clientID]
	delete(g.silent, clientID)
	g.mu.Unlock()
	if was {
		g.logger.InfoContext(ctx, "download client heard again", "download_client_id", clientID, "missed_passes", quiet.misses)
	}
}

// Fail gives up on a grab that is still under way: its release goes on the
// blocklist of its media and another one is looked for, as when the
// download client reports a failure. The download itself stays in the
// client, for its user to remove.
func (g *Grabs) Fail(ctx context.Context, id int64) (core.Grab, error) {
	return g.GiveUp(ctx, id, GiveUpOptions{Blocklist: true, SearchAgain: true})
}

// GiveUpOptions says what giving up on a grab leads to (ADR 0039).
type GiveUpOptions struct {
	// Blocklist puts its release on the blocklist of its media.
	Blocklist bool
	// SearchAgain looks for another release of what it was for.
	SearchAgain bool
}

// GiveUp is Fail with what it leads to: the release on the blocklist or
// not, another one looked for or not.
func (g *Grabs) GiveUp(ctx context.Context, id int64, options GiveUpOptions) (core.Grab, error) {
	grab, err := g.store.Grab(ctx, id)
	if err != nil {
		return core.Grab{}, fmt.Errorf("fail grab %d: %w", id, err)
	}
	if !grab.Status.Active() {
		return core.Grab{}, fmt.Errorf("fail grab %d: %w: it is %s", id, core.ErrGrabNotActive, grab.Status)
	}

	grab.Status, grab.Message, grab.Speed, grab.ETA, grab.UpdatedAt = core.GrabFailed, failedByUser, 0, 0, g.now()
	if err := g.store.UpdateGrabState(ctx, grab); err != nil {
		return core.Grab{}, fmt.Errorf("fail grab %d: %w", id, err)
	}
	if err := g.failed(ctx, grab, options); err != nil {
		return core.Grab{}, fmt.Errorf("fail grab %d: %w", id, err)
	}

	return grab, nil
}

// failed draws the consequences of a failed grab, as the options say: its
// release is not to be taken again for this media (EF-15), and another one
// is looked for (EF-23).
func (g *Grabs) failed(ctx context.Context, grab core.Grab, options GiveUpOptions) error {
	now := g.now()
	event := grab.Event(core.EventDownloadFailed, grab.Message, now)
	event.Failure = &core.FailureOutcome{Blocklisted: options.Blocklist, SearchedAgain: options.SearchAgain}
	g.record(ctx, event)
	if options.Blocklist {
		err := g.store.BlockRelease(ctx, grab.Blocked(now))
		if errors.Is(err, core.ErrMediaNotFound) {
			// The media left the library meanwhile: nothing to look for.
			return nil
		}
		if err != nil {
			return fmt.Errorf("block release of grab %d: %w", grab.ID, err)
		}
		// The release is at fault: the unit rests before an upgrade is
		// tried again.
		g.pauseFailedUpgrade(ctx, grab, now)
	}
	if !options.SearchAgain {
		return nil
	}
	if err := g.queue.EnqueueJob(ctx, JobRetryGrab, strconv.FormatInt(grab.ID, 10), now); err != nil {
		return fmt.Errorf("queue the retry of grab %d: %w", grab.ID, err)
	}

	return nil
}

// RetryJob is the handler of JobRetryGrab: it searches again what the
// failed grab was for and takes the best release that is accepted. The
// failed release, on the blocklist, is not among them.
func (g *Grabs) RetryJob(ctx context.Context, key string) error {
	grabID, ok := mediaIDOf(key)
	if !ok {
		g.logger.WarnContext(ctx, "retry job without a grab", "job_key", key)

		return nil
	}
	failed, err := g.store.Grab(ctx, grabID)
	if errors.Is(err, core.ErrGrabNotFound) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("retry grab %d: %w", grabID, err)
	}

	full, err := g.Full(ctx)
	if err != nil {
		return fmt.Errorf("retry grab %d: %w", grabID, err)
	}
	if full {
		// The unit is still wanted and was not looked for: the scheduled
		// search takes it once a place frees (ADR 0055).
		g.logger.InfoContext(ctx, "retry left to the scheduled search: download client at its limit", "grab_id", grabID)

		return nil
	}

	request := ReleaseSearchRequest{MediaID: failed.MediaID, UnitID: failed.UnitID, VersionID: failed.VersionID}
	taken, err := g.takeBest(ctx, request, false, core.TriggerRetry, &core.GrabRef{ID: failed.ID, ReleaseName: failed.ReleaseName})
	switch {
	case errors.Is(err, core.ErrMediaNotFound), errors.Is(err, core.ErrUnitNotFound),
		errors.Is(err, core.ErrVersionNotFound), errors.Is(err, core.ErrQualityProfileNotFound):
		// What the grab was for is gone: nothing to try again.
		return nil
	case errors.Is(err, core.ErrNoDownloadClient):
		g.logger.WarnContext(ctx, "no download client to try again with", "grab_id", grabID)

		return nil
	case errors.Is(err, core.ErrDownloadClientFull):
		// The unit is still wanted and was not looked for: the scheduled
		// search takes it once a place frees (ADR 0055).
		g.logger.InfoContext(ctx, "retry left to the scheduled search: download client at its limit", "grab_id", grabID, "error", err)

		return nil
	case err != nil:
		return fmt.Errorf("retry grab %d: %w", grabID, err)
	case taken == nil:
		g.logger.InfoContext(ctx, "no other release to take", "grab_id", grabID, "release", failed.ReleaseName)
	default:
		g.logger.InfoContext(ctx, "another release taken", "grab_id", grabID, "failed", failed.ReleaseName, "release", taken.ReleaseName)
	}

	return nil
}

// TakeBest searches the indexers and takes the release the engine prefers
// among those it accepts; nil when it accepts none, or when that release is
// already under way for the version. With preferPacks, a
// release that holds whole seasons comes before one that holds episodes:
// what a search for a season is after.
func (g *Grabs) TakeBest(ctx context.Context, request ReleaseSearchRequest, preferPacks bool) (*core.Grab, error) {
	return g.takeBest(ctx, request, preferPacks, core.TriggerSearch, nil)
}

// maxStuckSkipped bounds the releases a search tries, past those under way
// with a stuck grab: each costs a torrent file fetched.
const maxStuckSkipped = 5

// takeBest is TakeBest for what started it, and the grab it follows when it
// is a retry.
func (g *Grabs) takeBest(
	ctx context.Context, request ReleaseSearchRequest, preferPacks bool, trigger core.GrabTrigger, retryOf *core.GrabRef,
) (*core.Grab, error) {
	search, err := g.found.Search(ctx, request)
	if err != nil {
		return nil, err
	}

	// The releases come the one to prefer first, the accepted ones before
	// the others; with preferPacks, the packs go first.
	var accepted []FoundRelease
	for _, found := range search.Releases {
		if !found.Decision.Accepted {
			break
		}
		accepted = append(accepted, found)
	}
	if preferPacks {
		slices.SortStableFunc(accepted, func(a, b FoundRelease) int {
			return cmp.Compare(min(len(a.Info.Episodes), 1), min(len(b.Info.Episodes), 1))
		})
	}

	// A release under way with a stuck grab gives way to the next one
	// (ADR 0066): that is what the search is for.
	for i, best := range accepted {
		if i == maxStuckSkipped {
			break
		}
		choice := choiceFor(trigger, best, search.Releases)
		choice.RetryOf = retryOf
		grab, err := g.take(ctx, best, choice)
		switch {
		case errors.Is(err, errUnderWay) && grab.Stuck(g.now()):
			continue
		case errors.Is(err, errUnderWay):
			return nil, nil //nolint:nilnil // no grab made and no error: it is under way already
		case err != nil:
			return nil, err
		}

		return &grab, nil
	}

	return nil, nil //nolint:nilnil // no release and no error: nothing is accepted
}

// JobSearchMedia looks for what the media whose identifier is the key is
// missing (EF-10).
const JobSearchMedia = "media.search"

// maxSearchTargets bounds what one automatic search of a media looks for:
// every target is a call to each indexer.
const maxSearchTargets = 10

// QueueSearch asks for what a media is missing to be looked for, in the
// background. It returns core.ErrMediaNotFound for an unknown media.
func (g *Grabs) QueueSearch(ctx context.Context, mediaID int64) error {
	return g.QueueSeasonsSearch(ctx, mediaID, nil)
}

// QueueSeasonsSearch is QueueSearch for some seasons of a series only: the
// other seasons the library watches do not take the place of those in a search
// that is capped. No season means the whole media.
func (g *Grabs) QueueSeasonsSearch(ctx context.Context, mediaID int64, seasons []int) error {
	if _, err := g.media.Media(ctx, mediaID); err != nil {
		return fmt.Errorf("queue the search of media %d: %w", mediaID, err)
	}
	if err := g.queue.EnqueueJob(ctx, JobSearchMedia, searchKey(mediaID, seasons), g.now()); err != nil {
		return fmt.Errorf("queue the search of media %d: %w", mediaID, err)
	}

	return nil
}

// searchKey is the key of a search job: the media, then, after a colon, the
// seasons when it is for some of them ("12:35,36").
func searchKey(mediaID int64, seasons []int) string {
	key := strconv.FormatInt(mediaID, 10)
	if len(seasons) == 0 {
		return key
	}
	numbers := make([]string, len(seasons))
	for i, season := range seasons {
		numbers[i] = strconv.Itoa(season)
	}

	return key + ":" + strings.Join(numbers, ",")
}

// searchKeyParts is the reverse of searchKey.
func searchKeyParts(key string) (int64, []int, bool) {
	head, tail, hasSeasons := strings.Cut(key, ":")
	mediaID, ok := mediaIDOf(head)
	if !ok {
		return 0, nil, false
	}
	var seasons []int
	if hasSeasons {
		for _, number := range strings.Split(tail, ",") {
			season, err := strconv.Atoi(number)
			if err != nil {
				return 0, nil, false
			}
			seasons = append(seasons, season)
		}
	}

	return mediaID, seasons, true
}

// SearchJob is the handler of JobSearchMedia.
func (g *Grabs) SearchJob(ctx context.Context, key string) error {
	mediaID, seasons, ok := searchKeyParts(key)
	if !ok {
		g.logger.WarnContext(ctx, "search job without a media", "job_key", key)

		return nil
	}

	_, err := g.searchSeasons(ctx, mediaID, seasons)
	if errors.Is(err, core.ErrMediaNotFound) {
		// Removed from the library since the job was queued.
		return nil
	}

	return err
}

// SearchMedia looks for what the first version of a media is missing and
// takes, for each film, season or episode, the best release the engine
// accepts. What a download is already under way for, or waits to be
// imported, is left alone. It returns the grabs it made.
func (g *Grabs) SearchMedia(ctx context.Context, mediaID int64) ([]core.Grab, error) {
	return g.searchSeasons(ctx, mediaID, nil)
}

// searchSeasons is SearchMedia limited to some seasons of a series, or to
// none in particular when seasons is empty.
func (g *Grabs) searchSeasons(ctx context.Context, mediaID int64, seasons []int) ([]core.Grab, error) {
	media, err := g.media.Media(ctx, mediaID)
	if err != nil {
		return nil, fmt.Errorf("search media %d: %w", mediaID, err)
	}
	if len(media.Versions) == 0 {
		return nil, nil
	}
	if len(seasons) > 0 {
		// The seasons are those of the order the series follows (ADR 0070).
		media.Units = media.UnitsInSeasons(seasons)
	}
	version := media.Versions[0]

	grabs, err := g.store.Grabs(ctx, mediaID, 0, false, maxTracked)
	if err != nil {
		return nil, fmt.Errorf("search media %d: %w", mediaID, err)
	}
	busy := searchBusyUnitsOf(media, grabs, version.ID, g.now())

	var taken []core.Grab
	targets := media.SearchTargets(version.ID, busy, g.now(), maxSearchTargets)
	g.logger.InfoContext(ctx, "media search started", "media_id", mediaID, "seasons", seasons, "targets", len(targets), "busy_units", busy)
	defer func() {
		g.logger.InfoContext(ctx, "media search done", "media_id", mediaID, "taken", len(taken))
	}()
	for i := 0; i < len(targets); i++ {
		target := targets[i]
		grab, err := g.TakeBest(ctx, ReleaseSearchRequest{MediaID: mediaID, UnitID: target.UnitID, VersionID: version.ID}, target.Season)
		switch {
		case errors.Is(err, core.ErrNoDownloadClient), errors.Is(err, core.ErrQualityProfileNotFound):
			// Nothing can be taken for this media until that is settled.
			g.logger.WarnContext(ctx, "automatic search given up", "media_id", mediaID, "error", err)

			return taken, nil
		case errors.Is(err, core.ErrDownloadClientFull):
			// The rest waits for the scheduled search (ADR 0055).
			g.logger.InfoContext(ctx, "automatic search stopped: download client at its limit", "media_id", mediaID, "error", err)

			return taken, nil
		case ctx.Err() != nil:
			return taken, ctx.Err()
		case err != nil:
			// One release that cannot be taken does not stop the others.
			g.logger.WarnContext(ctx, "release not taken", "media_id", mediaID, "unit_id", target.UnitID, "error", err)
		case grab != nil:
			g.logger.InfoContext(ctx, "release taken", "media_id", mediaID, "unit_id", target.UnitID, "release", grab.ReleaseName)
			taken = append(taken, *grab)
		case target.Season:
			// No release holds the whole season: look for its episodes
			// one by one.
			g.logger.InfoContext(ctx, "no season pack, looking for episodes", "media_id", mediaID, "unit_id", target.UnitID)
			for _, unit := range media.Units {
				if unit.ID == target.UnitID {
					targets = append(targets, media.SeasonEpisodes(unit.SeasonNumber, version.ID, busy, g.now())...)
				}
			}
		default:
			g.logger.InfoContext(ctx, "no release accepted", "media_id", mediaID, "unit_id", target.UnitID)
			g.recordMiss(ctx, mediaID, target.UnitID)
		}
	}

	return taken, nil
}

// recordMiss remembers that a search found nothing for a unit that no search
// had looked for yet, so the scheduled searches know when to try again, and
// says so in the history with the time of the next attempt.
func (g *Grabs) recordMiss(ctx context.Context, mediaID, unitID int64) {
	now := g.now()
	remembered, err := g.store.UnitSearches(ctx, mediaID)
	if err != nil {
		g.logger.WarnContext(ctx, "search memory not read", "media_id", mediaID, "error", err)

		return
	}
	search, known := remembered[unitID]
	if !known || search.Attempts == 0 {
		search = (core.UnitSearch{UnitID: unitID}).Failed(now)
		if err := g.store.SaveUnitSearch(ctx, search); err != nil {
			g.logger.WarnContext(ctx, "search memory not saved", "unit_id", unitID, "error", err)
		}
	}
	g.record(ctx, core.Event{
		MediaID: mediaID, UnitID: unitID, Kind: core.EventSearched, At: now,
		Message: fmt.Sprintf("%s, nouvelle tentative après le %s", releaseUnavailable, search.NextAt.UTC().Format(time.RFC3339)),
	})
}

// The feeds of the indexers are read by themselves (EF-10).
const (
	// JobSyncFeeds reads the feeds and takes what the library wants of
	// them.
	JobSyncFeeds = "feeds.sync"
	// FeedInterval is how often it runs.
	FeedInterval = 15 * time.Minute
)

// SyncFeedsJob is the handler of JobSyncFeeds.
func (g *Grabs) SyncFeedsJob(ctx context.Context, _ string) error {
	_, err := g.SyncFeeds(ctx)

	return err
}

// SyncFeeds reads the feeds of the indexers and takes, for each film,
// season or episode of each version they have something worth taking for,
// the release the engine prefers. It returns the grabs it made.
func (g *Grabs) SyncFeeds(ctx context.Context) ([]core.Grab, error) {
	found, err := g.found.Recent(ctx)
	if err != nil {
		return nil, fmt.Errorf("sync feeds: %w", err)
	}

	type unit struct{ mediaID, unitID, versionID int64 }
	// What a feed offered for each unit of a version, the one to prefer
	// first: what the grab of one of them is chosen among.
	offered := map[unit][]FoundRelease{}
	for _, release := range found {
		key := unit{release.MediaID, release.UnitID, release.VersionID}
		offered[key] = append(offered[key], release)
	}
	done := map[unit]bool{}
	sent := map[string]bool{}
	var taken []core.Grab
	// The releases come the one to prefer first: the first for a unit of a
	// version is the one to take. A release already sent for another
	// version is not sent twice: the next one is.
	for _, release := range found {
		key := unit{release.MediaID, release.UnitID, release.VersionID}
		if done[key] || sent[release.Release.Name] {
			continue
		}
		done[key] = true
		sent[release.Release.Name] = true

		grab, err := g.take(ctx, release, choiceFor(core.TriggerFeed, release, offered[key]))
		switch {
		case errors.Is(err, core.ErrNoDownloadClient):
			g.logger.WarnContext(ctx, "feeds read, nothing taken: no download client", "releases", len(found))

			return taken, nil
		case errors.Is(err, core.ErrDownloadClientFull):
			// What is left is found again by the scheduled search (ADR 0055).
			g.logger.InfoContext(ctx, "feeds read, the rest left: download client at its limit", "taken", len(taken), "error", err)

			return taken, nil
		case ctx.Err() != nil:
			return taken, ctx.Err()
		case errors.Is(err, errUnderWay):
			// Nothing new: take said so.
			continue
		case err != nil:
			g.logger.WarnContext(ctx, "release of a feed not taken", "release", release.Release.Name, "error", err)
		default:
			g.logger.InfoContext(ctx, "release of a feed taken", "media_id", grab.MediaID, "release", grab.ReleaseName)
			taken = append(taken, grab)
		}
	}

	return taken, nil
}

// pauseFailedUpgrade makes the unit of a download that failed rest, when
// the download was an upgrade: another release of the same unit is not
// looked for at once, a failing swarm or indexer would only be hit again.
func (g *Grabs) pauseFailedUpgrade(ctx context.Context, grab core.Grab, now time.Time) {
	media, err := g.media.Media(ctx, grab.MediaID)
	if err != nil || !media.HoldsUnit(grab.UnitID, grab.VersionID) {
		return
	}
	pause := core.UpgradePause{MediaID: grab.MediaID, UnitID: grab.UnitID, VersionID: grab.VersionID, Reason: core.PauseDownloadFailed, PausedAt: now}
	if err := g.store.PauseUpgrade(ctx, pause); err != nil {
		g.logger.WarnContext(ctx, "upgrade pause not recorded", "media_id", grab.MediaID, "unit_id", grab.UnitID, "error", err)
	}
}
