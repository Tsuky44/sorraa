package app

import (
	"cmp"
	"context"
	"fmt"
	"slices"

	"github.com/Tsuky44/sorraa/internal/core"
)

// FormatLadderStore is the port to the persisted format ladders.
type FormatLadderStore interface {
	FormatLadders(ctx context.Context) ([]core.FormatLadder, error)
	// CustomFormats returns every custom format, the tiers of the ladders
	// among them.
	CustomFormats(ctx context.Context) ([]core.CustomFormat, error)
	// SaveFormatLadder creates a ladder without an identifier, and replaces
	// the tiers of one that has it: those it names are kept with their
	// scores, the others are created or removed.
	SaveFormatLadder(ctx context.Context, ladder core.FormatLadder, tiers []core.CustomFormat) (core.FormatLadder, []core.CustomFormat, error)
	DeleteFormatLadder(ctx context.Context, id int64) error
}

// FormatLadderTierDraft is what a user says of one tier of a ladder.
type FormatLadderTierDraft struct {
	// ID names the tier to keep, with its scores; 0 for a new tier.
	ID int64
	CustomFormatDraft
}

// FormatLadderDraft is what a user says of a format ladder: its tiers, in
// the order a release is tried against them.
type FormatLadderDraft struct {
	Name       string
	PerEpisode bool
	Tiers      []FormatLadderTierDraft
}

// LadderWithTiers is a format ladder and its tiers, in order.
type LadderWithTiers struct {
	Ladder core.FormatLadder
	Tiers  []core.CustomFormat
}

// FormatLadders is the use cases around format ladders (EF-12, ADR 0038):
// ordered lists of custom formats of which a release has one at most.
type FormatLadders struct {
	store FormatLadderStore
}

// NewFormatLadders wires the format ladder use cases to their port.
func NewFormatLadders(store FormatLadderStore) *FormatLadders {
	return &FormatLadders{store: store}
}

// List returns the format ladders, by name, each with its tiers in order.
func (f *FormatLadders) List(ctx context.Context) ([]LadderWithTiers, error) {
	ladders, err := f.store.FormatLadders(ctx)
	if err != nil {
		return nil, fmt.Errorf("list format ladders: %w", err)
	}
	formats, err := f.store.CustomFormats(ctx)
	if err != nil {
		return nil, fmt.Errorf("list format ladders: tiers: %w", err)
	}

	listed := make([]LadderWithTiers, 0, len(ladders))
	for _, ladder := range ladders {
		entry := LadderWithTiers{Ladder: ladder, Tiers: []core.CustomFormat{}}
		for _, format := range formats {
			if format.LadderID == ladder.ID {
				entry.Tiers = append(entry.Tiers, format)
			}
		}
		slices.SortFunc(entry.Tiers, func(a, b core.CustomFormat) int { return cmp.Compare(a.Position, b.Position) })
		listed = append(listed, entry)
	}

	return listed, nil
}

// Add creates a format ladder with its tiers.
func (f *FormatLadders) Add(ctx context.Context, draft FormatLadderDraft) (LadderWithTiers, error) {
	saved, err := f.save(ctx, 0, draft)
	if err != nil {
		return LadderWithTiers{}, fmt.Errorf("add format ladder: %w", err)
	}

	return saved, nil
}

// Replace makes a format ladder say exactly what the draft says. The tiers
// the draft names keep the scores profiles give them; those it leaves out
// are removed with theirs.
func (f *FormatLadders) Replace(ctx context.Context, id int64, draft FormatLadderDraft) (LadderWithTiers, error) {
	saved, err := f.save(ctx, id, draft)
	if err != nil {
		return LadderWithTiers{}, fmt.Errorf("replace format ladder %d: %w", id, err)
	}

	return saved, nil
}

func (f *FormatLadders) save(ctx context.Context, id int64, draft FormatLadderDraft) (LadderWithTiers, error) {
	tiers := make([]core.CustomFormat, 0, len(draft.Tiers))
	for _, tier := range draft.Tiers {
		format, err := tier.format()
		if err != nil {
			return LadderWithTiers{}, err
		}
		format.ID = tier.ID
		tiers = append(tiers, format)
	}
	ladder, err := core.NewFormatLadder(draft.Name, draft.PerEpisode, tiers)
	if err != nil {
		return LadderWithTiers{}, err
	}
	ladder.ID = id

	stored, storedTiers, err := f.store.SaveFormatLadder(ctx, ladder, tiers)
	if err != nil {
		return LadderWithTiers{}, err
	}

	return LadderWithTiers{Ladder: stored, Tiers: storedTiers}, nil
}

// Remove forgets a format ladder, its tiers and the scores profiles gave
// them.
func (f *FormatLadders) Remove(ctx context.Context, id int64) error {
	if err := f.store.DeleteFormatLadder(ctx, id); err != nil {
		return fmt.Errorf("remove format ladder %d: %w", id, err)
	}

	return nil
}
