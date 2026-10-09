package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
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
	UpdateGrabState(ctx context.Context, grab core.Grab) error
	// Grab returns core.ErrGrabNotFound for an unknown grab.
	Grab(ctx context.Context, id int64) (core.Grab, error)
	// BlockRelease puts a release on the blocklist of its media, once.
	BlockRelease(ctx context.Context, blocked core.BlockedRelease) error
}

// JobRetryGrab looks for another release after the grab whose identifier
// is the key failed (EF-23).
const JobRetryGrab = "grab.retry"

// failedByUser is the message of a grab its user gave up on.
const failedByUser = "marked as failed by the user"

// The download clients are asked about the grabs under way (EF-23).
const (
	// JobTrackDownloads follows every active grab in its download client.
	JobTrackDownloads = "downloads.track"
	// TrackInterval is how often it runs.
	TrackInterval = 20 * time.Second

	// maxTracked bounds the grabs followed in one pass.
	maxTracked = 1000
)

// GrabQuery says which grabs to list.
type GrabQuery struct {
	// MediaID keeps the grabs of one media; 0 means of all.
	MediaID int64
	// ActiveOnly keeps the grabs still followed in their download client:
	// the queue.
	ActiveOnly bool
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
}

// Grabs is the use cases around taking releases (ADR 0015).
type Grabs struct {
	found   FoundReleases
	fetcher TorrentFetcher
	clients DownloadSender
	store   GrabStore
	queue   JobQueue
	now     func() time.Time
	logger  *slog.Logger
}

// NewGrabs wires the grab use cases to their ports.
func NewGrabs(
	found FoundReleases, fetcher TorrentFetcher, clients DownloadSender, store GrabStore, queue JobQueue,
	now func() time.Time, logger *slog.Logger,
) *Grabs {
	return &Grabs{found: found, fetcher: fetcher, clients: clients, store: store, queue: queue, now: now, logger: logger}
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

	return g.take(ctx, found)
}

// take hands a found release to a download client and records the grab.
func (g *Grabs) take(ctx context.Context, found FoundRelease) (core.Grab, error) {
	release := found.Release

	client, err := g.clients.For(ctx, release.Protocol)
	if err != nil {
		return core.Grab{}, fmt.Errorf("grab %q: %w", release.Name, err)
	}
	if release.Protocol != core.DownloadTorrent {
		return core.Grab{}, fmt.Errorf("grab %q: %w: %s", release.Name, core.ErrNoDownloadClient, release.Protocol)
	}

	file, err := g.fetcher.FetchTorrent(ctx, release.DownloadURL)
	if err != nil {
		return core.Grab{}, fmt.Errorf("grab %q: %w", release.Name, err)
	}
	hash, err := file.InfoHash()
	if err != nil {
		return core.Grab{}, fmt.Errorf("grab %q: %w: %w", release.Name, core.ErrIndexerInvalidResponse, err)
	}

	download := core.Download{Name: release.Name, File: file, Category: client.CategoryFor(found.MediaKind)}
	if err := g.clients.Send(ctx, client, download); err != nil {
		return core.Grab{}, fmt.Errorf("grab %q: %w", release.Name, err)
	}

	// The client has the release from here on: a grab that cannot be
	// recorded is reported, the download goes on.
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
		GrabbedAt:        g.now(),
	})
	if err != nil {
		return core.Grab{}, fmt.Errorf("record the grab of %q: %w", release.Name, err)
	}

	return grab, nil
}

// List returns a page of grabs, the latest first.
func (g *Grabs) List(ctx context.Context, query GrabQuery) (GrabPage, error) {
	limit := query.Limit
	if limit == 0 {
		limit = DefaultGrabPageSize
	}
	if limit < 1 || limit > MaxGrabPageSize || query.MediaID < 0 || query.BeforeID < 0 {
		return GrabPage{}, fmt.Errorf("%w: a page of grabs holds 1 to %d of them", core.ErrInvalid, MaxGrabPageSize)
	}

	// One more than asked tells whether another page follows.
	grabs, err := g.store.Grabs(ctx, query.MediaID, query.BeforeID, query.ActiveOnly, limit+1)
	if err != nil {
		return GrabPage{}, fmt.Errorf("list grabs: %w", err)
	}
	page := GrabPage{Items: grabs}
	if len(grabs) > limit {
		page.Items = grabs[:limit]
		page.NextBeforeID = page.Items[limit-1].ID
	}

	return page, nil
}

// TrackJob is the handler of JobTrackDownloads.
func (g *Grabs) TrackJob(ctx context.Context, _ string) error {
	return g.Track(ctx)
}

// Track asks each download client about the grabs it was handed that are
// still under way, and records what it says: progress, completion, failure.
// A client that does not answer leaves its grabs as they are, to be asked
// about again; a client that was removed leaves them missing.
func (g *Grabs) Track(ctx context.Context) error {
	active, err := g.store.Grabs(ctx, 0, 0, true, maxTracked)
	if err != nil {
		return fmt.Errorf("track downloads: %w", err)
	}

	byClient := map[int64][]core.Grab{}
	for _, grab := range active {
		byClient[grab.DownloadClientID] = append(byClient[grab.DownloadClientID], grab)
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
		for _, grab := range grabs {
			grab.Status, grab.Speed, grab.ETA, grab.UpdatedAt = core.GrabMissing, 0, 0, now
			grab.Message = "its download client was removed"
			if err := g.store.UpdateGrabState(ctx, grab); err != nil {
				return err
			}
		}

		return nil
	}
	if err != nil {
		return err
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
		// Not ours to fix, and not a reason to stop following the others.
		g.logger.WarnContext(ctx, "download client not heard", "download_client_id", clientID, "error", err)

		return nil
	}

	for _, grab := range grabs {
		state, known := states[grab.DownloadID]
		followed := grab.Followed(state, known, now)
		if followed == grab {
			continue
		}
		if err := g.store.UpdateGrabState(ctx, followed); err != nil {
			return err
		}
		if followed.Status != grab.Status {
			g.logger.InfoContext(ctx, "grab changed", "grab_id", grab.ID, "release", grab.ReleaseName, "status", string(followed.Status))
		}
		if followed.Status == core.GrabFailed {
			if err := g.failed(ctx, followed); err != nil {
				return err
			}
		}
		if followed.Status == core.GrabCompleted {
			if err := g.queue.EnqueueJob(ctx, JobImportGrab, strconv.FormatInt(grab.ID, 10), now); err != nil {
				return fmt.Errorf("queue the import of grab %d: %w", grab.ID, err)
			}
		}
	}

	return nil
}

// Fail gives up on a grab that is still under way: its release goes on the
// blocklist of its media and another one is looked for, as when the
// download client reports a failure. The download itself stays in the
// client, for its user to remove.
func (g *Grabs) Fail(ctx context.Context, id int64) (core.Grab, error) {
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
	if err := g.failed(ctx, grab); err != nil {
		return core.Grab{}, fmt.Errorf("fail grab %d: %w", id, err)
	}

	return grab, nil
}

// failed draws the consequences of a failed grab: its release is not to
// be taken again for this media (EF-15), and another one is looked for
// (EF-23).
func (g *Grabs) failed(ctx context.Context, grab core.Grab) error {
	now := g.now()
	err := g.store.BlockRelease(ctx, grab.Blocked(now))
	if errors.Is(err, core.ErrMediaNotFound) {
		// The media left the library meanwhile: nothing to look for.
		return nil
	}
	if err != nil {
		return fmt.Errorf("block release of grab %d: %w", grab.ID, err)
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

	taken, err := g.TakeBest(ctx, ReleaseSearchRequest{MediaID: failed.MediaID, UnitID: failed.UnitID, VersionID: failed.VersionID})
	switch {
	case errors.Is(err, core.ErrMediaNotFound), errors.Is(err, core.ErrUnitNotFound),
		errors.Is(err, core.ErrVersionNotFound), errors.Is(err, core.ErrQualityProfileNotFound):
		// What the grab was for is gone: nothing to try again.
		return nil
	case errors.Is(err, core.ErrNoDownloadClient):
		g.logger.WarnContext(ctx, "no download client to try again with", "grab_id", grabID)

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
// among those it accepts; nil when it accepts none.
func (g *Grabs) TakeBest(ctx context.Context, request ReleaseSearchRequest) (*core.Grab, error) {
	search, err := g.found.Search(ctx, request)
	if err != nil {
		return nil, err
	}
	// The releases come the one to prefer first, the accepted ones before
	// the others.
	if len(search.Releases) == 0 || !search.Releases[0].Decision.Accepted {
		return nil, nil //nolint:nilnil // no release and no error: nothing is accepted
	}

	grab, err := g.take(ctx, search.Releases[0])
	if err != nil {
		return nil, err
	}

	return &grab, nil
}
