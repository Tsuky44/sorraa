package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
)

// The bounds of a page of grabs.
const (
	DefaultGrabPageSize = 50
	MaxGrabPageSize     = 200
)

// FoundReleases is the port to the releases a search found a while ago.
type FoundReleases interface {
	// Found returns core.ErrReleaseExpired for a release that is not, or
	// no longer, known.
	Found(id string) (FoundRelease, error)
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
}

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
	now     func() time.Time
	logger  *slog.Logger
}

// NewGrabs wires the grab use cases to their ports.
func NewGrabs(
	found FoundReleases, fetcher TorrentFetcher, clients DownloadSender, store GrabStore, now func() time.Time, logger *slog.Logger,
) *Grabs {
	return &Grabs{found: found, fetcher: fetcher, clients: clients, store: store, now: now, logger: logger}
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
	}

	return nil
}
