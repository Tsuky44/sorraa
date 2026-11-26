package app

import (
	"context"
	"fmt"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
)

// BlocklistStore is the port to the persisted blocklist.
type BlocklistStore interface {
	// FindBlockedReleases returns at most limit blocked releases the
	// selection keeps, the latest first, older than beforeID (0: from the
	// latest).
	FindBlockedReleases(ctx context.Context, selection core.ActivitySelection, beforeID int64, limit int) ([]core.BlockedRelease, error)
	// CountBlockedReleases returns how many blocked releases the selection
	// keeps.
	CountBlockedReleases(ctx context.Context, selection core.ActivitySelection) (int, error)
	// UnblockRelease returns core.ErrBlockedReleaseNotFound for a release
	// that is not on the blocklist.
	UnblockRelease(ctx context.Context, id int64) error
	// UnblockReleases takes releases off the blocklist and returns how many
	// there were.
	UnblockReleases(ctx context.Context, ids []int64) (int, error)
}

// BlocklistQuery says which blocked releases to list: of one media or, for
// MediaID 0, of all, that meet the criteria (ADR 0044).
type BlocklistQuery struct {
	MediaID  int64
	Criteria core.ActivityCriteria
	// BeforeID is the NextBeforeID of the previous page; 0 for the first.
	BeforeID int64
	// Limit 0 means DefaultGrabPageSize.
	Limit int
}

// BlocklistPage is one page of the blocklist, the latest first.
type BlocklistPage struct {
	Items []core.BlockedRelease
	// NextBeforeID is what to pass to get the next page; 0 when this is
	// the last one.
	NextBeforeID int64
	// Counted is true on the first page, the only one that carries Total.
	Counted bool
	// Total is how many blocked releases the query keeps.
	Total int
}

// Blocklist is the use cases around the releases that are not to be taken
// again (EF-15). Releases get there when their download fails.
type Blocklist struct {
	store BlocklistStore
	now   func() time.Time
}

// NewBlocklist wires the blocklist use cases to their port and to the
// clock that reads the last days of the criteria.
func NewBlocklist(store BlocklistStore, now func() time.Time) *Blocklist {
	return &Blocklist{store: store, now: now}
}

// List returns a page of the blocklist the query keeps, with its total on
// the first page.
func (b *Blocklist) List(ctx context.Context, query BlocklistQuery) (BlocklistPage, error) {
	limit := query.Limit
	if limit == 0 {
		limit = DefaultGrabPageSize
	}
	if limit < 1 || limit > MaxGrabPageSize || query.MediaID < 0 || query.BeforeID < 0 {
		return BlocklistPage{}, fmt.Errorf("%w: a page of the blocklist holds 1 to %d releases", core.ErrInvalid, MaxGrabPageSize)
	}
	if err := query.Criteria.ValidateFor(core.ActivityBlocklist); err != nil {
		return BlocklistPage{}, err
	}
	selection := core.ActivitySelection{MediaID: query.MediaID, Criteria: query.Criteria.At(b.now())}

	// One more than asked tells whether another page follows.
	blocked, err := b.store.FindBlockedReleases(ctx, selection, query.BeforeID, limit+1)
	if err != nil {
		return BlocklistPage{}, fmt.Errorf("list blocked releases: %w", err)
	}
	page := BlocklistPage{Items: blocked}
	if len(blocked) > limit {
		page.Items = blocked[:limit]
		page.NextBeforeID = page.Items[limit-1].ID
	}
	if query.BeforeID == 0 {
		total, err := b.store.CountBlockedReleases(ctx, selection)
		if err != nil {
			return BlocklistPage{}, fmt.Errorf("count blocked releases: %w", err)
		}
		page.Counted, page.Total = true, total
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
