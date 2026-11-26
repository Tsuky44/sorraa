package app

import (
	"context"
	"fmt"

	"github.com/Tsuky44/sorraa/internal/core"
)

// BlocklistStore is the port to the persisted blocklist.
type BlocklistStore interface {
	// BlockedReleases returns at most limit blocked releases, the latest
	// first, older than beforeID (0: from the latest), of one media or,
	// for 0, of all.
	BlockedReleases(ctx context.Context, mediaID, beforeID int64, limit int) ([]core.BlockedRelease, error)
	// UnblockRelease returns core.ErrBlockedReleaseNotFound for a release
	// that is not on the blocklist.
	UnblockRelease(ctx context.Context, id int64) error
	// UnblockReleases takes releases off the blocklist and returns how many
	// there were.
	UnblockReleases(ctx context.Context, ids []int64) (int, error)
}

// BlocklistPage is one page of the blocklist, the latest first.
type BlocklistPage struct {
	Items []core.BlockedRelease
	// NextBeforeID is what to pass to get the next page; 0 when this is
	// the last one.
	NextBeforeID int64
}

// Blocklist is the use cases around the releases that are not to be taken
// again (EF-15). Releases get there when their download fails.
type Blocklist struct {
	store BlocklistStore
}

// NewBlocklist wires the blocklist use cases to their port.
func NewBlocklist(store BlocklistStore) *Blocklist {
	return &Blocklist{store: store}
}

// List returns a page of the blocklist: of one media or, for mediaID 0, of
// all. limit 0 means DefaultGrabPageSize.
func (b *Blocklist) List(ctx context.Context, mediaID, beforeID int64, limit int) (BlocklistPage, error) {
	if limit == 0 {
		limit = DefaultGrabPageSize
	}
	if limit < 1 || limit > MaxGrabPageSize || mediaID < 0 || beforeID < 0 {
		return BlocklistPage{}, fmt.Errorf("%w: a page of the blocklist holds 1 to %d releases", core.ErrInvalid, MaxGrabPageSize)
	}

	// One more than asked tells whether another page follows.
	blocked, err := b.store.BlockedReleases(ctx, mediaID, beforeID, limit+1)
	if err != nil {
		return BlocklistPage{}, fmt.Errorf("list blocked releases: %w", err)
	}
	page := BlocklistPage{Items: blocked}
	if len(blocked) > limit {
		page.Items = blocked[:limit]
		page.NextBeforeID = page.Items[limit-1].ID
	}

	return page, nil
}

// Remove takes a release off the blocklist: it may be taken again.
func (b *Blocklist) Remove(ctx context.Context, id int64) error {
	if err := b.store.UnblockRelease(ctx, id); err != nil {
		return fmt.Errorf("unblock release %d: %w", id, err)
	}

	return nil
}

// RemoveMany takes releases off the blocklist and returns how many there
// were; an unknown one is passed over.
func (b *Blocklist) RemoveMany(ctx context.Context, ids []int64) (int, error) {
	if len(ids) == 0 || len(ids) > MaxBatch {
		return 0, fmt.Errorf("%w: a batch holds 1 to %d releases", core.ErrInvalid, MaxBatch)
	}
	deleted, err := b.store.UnblockReleases(ctx, ids)
	if err != nil {
		return 0, fmt.Errorf("unblock releases: %w", err)
	}

	return deleted, nil
}
