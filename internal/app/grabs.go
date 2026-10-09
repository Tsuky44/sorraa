package app

import (
	"context"
	"fmt"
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
}

// GrabStore is the port to the persisted grabs.
type GrabStore interface {
	CreateGrab(ctx context.Context, grab core.Grab) (core.Grab, error)
	// Grabs returns at most limit grabs, the latest first, older than
	// beforeID (0: from the latest), of one media or, for 0, of all.
	Grabs(ctx context.Context, mediaID, beforeID int64, limit int) ([]core.Grab, error)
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
}

// NewGrabs wires the grab use cases to their ports.
func NewGrabs(found FoundReleases, fetcher TorrentFetcher, clients DownloadSender, store GrabStore, now func() time.Time) *Grabs {
	return &Grabs{found: found, fetcher: fetcher, clients: clients, store: store, now: now}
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

// List returns a page of grabs, the latest first: those of one media or,
// for mediaID 0, of all. limit 0 means DefaultGrabPageSize.
func (g *Grabs) List(ctx context.Context, mediaID, beforeID int64, limit int) (GrabPage, error) {
	if limit == 0 {
		limit = DefaultGrabPageSize
	}
	if limit < 1 || limit > MaxGrabPageSize || mediaID < 0 || beforeID < 0 {
		return GrabPage{}, fmt.Errorf("%w: a page of grabs holds 1 to %d of them", core.ErrInvalid, MaxGrabPageSize)
	}

	// One more than asked tells whether another page follows.
	grabs, err := g.store.Grabs(ctx, mediaID, beforeID, limit+1)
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
