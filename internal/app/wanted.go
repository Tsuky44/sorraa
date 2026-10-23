package app

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
)

// The bounds of a page of wanted units.
const (
	DefaultWantedPageSize = 50
	MaxWantedPageSize     = 200

	// heldBatch is how many files are looked at in one read when the
	// cutoff is looked for, and maxHeldScans how many reads one page may
	// take: a library where almost every file reaches its cutoff answers
	// with an empty page and the cursor to go on from.
	heldBatch    = 500
	maxHeldScans = 20
)

// WantedStore is the port to the units the library is short of.
type WantedStore interface {
	// MissingUnits returns the monitored films and episodes out at today
	// that a version holds no file of, by unit then version, after the
	// pair given.
	MissingUnits(
		ctx context.Context, filter core.WantedFilter, today time.Time, afterUnitID, afterVersionID int64, limit int,
	) ([]core.WantedUnit, error)
	// HeldUnits returns the files held of monitored films and episodes,
	// by file, after the file given.
	HeldUnits(ctx context.Context, filter core.WantedFilter, afterFileID int64, limit int) ([]core.HeldUnit, error)
}

// WantedProfiles is the port to the quality profiles.
type WantedProfiles interface {
	List(ctx context.Context) ([]core.QualityProfile, error)
}

// WantedQuery says which wanted units to list.
type WantedQuery struct {
	Filter core.WantedFilter
	// After is the Next of the previous page; empty for the first.
	After string
	// Limit 0 means DefaultWantedPageSize.
	Limit int
}

// WantedPage is one page of wanted units.
type WantedPage struct {
	Items []core.WantedUnit
	// Next is what to pass to get the next page; empty when this is the
	// last one. It means nothing to the caller but to be passed back.
	Next string
}

// Wanted is the use case around what the library is short of (EF-10): the
// units it holds no file of, and those whose file is below the cutoff of its
// profile.
type Wanted struct {
	store    WantedStore
	profiles WantedProfiles
	now      func() time.Time
}

// NewWanted wires the wanted lists to their ports.
func NewWanted(store WantedStore, profiles WantedProfiles, now func() time.Time) *Wanted {
	return &Wanted{store: store, profiles: profiles, now: now}
}

// Missing returns a page of the monitored films and episodes already out
// that a version holds no file of. A wrong cursor is core.ErrInvalid.
func (w *Wanted) Missing(ctx context.Context, query WantedQuery) (WantedPage, error) {
	limit, err := wantedLimit(query)
	if err != nil {
		return WantedPage{}, err
	}
	unitID, versionID, err := parseCursor(query.After)
	if err != nil {
		return WantedPage{}, err
	}

	// One more than asked tells whether another page follows.
	units, err := w.store.MissingUnits(ctx, query.Filter, w.now(), unitID, versionID, limit+1)
	if err != nil {
		return WantedPage{}, fmt.Errorf("list missing units: %w", err)
	}
	page := WantedPage{Items: units}
	if len(units) > limit {
		page.Items = units[:limit]
		last := page.Items[limit-1]
		page.Next = formatCursor(last.UnitID, last.VersionID)
	}

	return page, nil
}

// CutoffUnmet returns a page of the monitored films and episodes whose file
// is below the cutoff of the profile of its version. The page can hold
// fewer than asked and still have a next one: the files that reach their
// cutoff are skipped, a bounded number per call.
func (w *Wanted) CutoffUnmet(ctx context.Context, query WantedQuery) (WantedPage, error) {
	limit, err := wantedLimit(query)
	if err != nil {
		return WantedPage{}, err
	}
	after, _, err := parseCursor(query.After)
	if err != nil {
		return WantedPage{}, err
	}
	profiles, err := w.profiles.List(ctx)
	if err != nil {
		return WantedPage{}, fmt.Errorf("list cutoff unmet: %w", err)
	}
	byID := make(map[int64]core.QualityProfile, len(profiles))
	for _, profile := range profiles {
		byID[profile.ID] = profile
	}

	page := WantedPage{Items: []core.WantedUnit{}}
	for range maxHeldScans {
		held, err := w.store.HeldUnits(ctx, query.Filter, after, heldBatch)
		if err != nil {
			return WantedPage{}, fmt.Errorf("list cutoff unmet: %w", err)
		}
		for _, unit := range held {
			after = unit.FileID
			profile, known := byID[unit.QualityProfileID]
			if !known || profile.CutoffMet(unit.Held) {
				continue
			}
			unit.Cutoff, unit.UpgradesAllowed = profile.Cutoff, profile.UpgradesAllowed
			page.Items = append(page.Items, unit.WantedUnit)
			if len(page.Items) == limit {
				page.Next = formatCursor(after, 0)

				return page, nil
			}
		}
		if len(held) < heldBatch {
			return page, nil
		}
	}
	// Scanned as much as one call may: the rest is for the next one.
	page.Next = formatCursor(after, 0)

	return page, nil
}

func wantedLimit(query WantedQuery) (int, error) {
	limit := query.Limit
	if limit == 0 {
		limit = DefaultWantedPageSize
	}
	if limit < 1 || limit > MaxWantedPageSize {
		return 0, fmt.Errorf("%w: a page of wanted units holds 1 to %d units", core.ErrInvalid, MaxWantedPageSize)
	}

	return limit, nil
}

func formatCursor(first, second int64) string {
	return strconv.FormatInt(first, 10) + "." + strconv.FormatInt(second, 10)
}

func parseCursor(cursor string) (first, second int64, err error) {
	if cursor == "" {
		return 0, 0, nil
	}
	left, right, found := strings.Cut(cursor, ".")
	if !found {
		return 0, 0, fmt.Errorf("%w: unknown page cursor", core.ErrInvalid)
	}
	first, errFirst := strconv.ParseInt(left, 10, 64)
	second, errSecond := strconv.ParseInt(right, 10, 64)
	if errFirst != nil || errSecond != nil || first < 0 || second < 0 {
		return 0, 0, fmt.Errorf("%w: unknown page cursor", core.ErrInvalid)
	}

	return first, second, nil
}
