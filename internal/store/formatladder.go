package store

import (
	"context"
	"database/sql"
	"fmt"
	"slices"

	"github.com/Tsuky44/sorraa/internal/core"
	"github.com/Tsuky44/sorraa/internal/store/sqlcgen"
)

// maxFormatLadders bounds the list of format ladders.
const maxFormatLadders = 200

// FormatLadders returns the format ladders, by name. Their tiers are among
// the custom formats.
func (s *Store) FormatLadders(ctx context.Context) ([]core.FormatLadder, error) {
	rows, err := s.reader().ListFormatLadders(ctx, maxFormatLadders)
	if err != nil {
		return nil, fmt.Errorf("select format ladders: %w", err)
	}

	ladders := make([]core.FormatLadder, 0, len(rows))
	for _, row := range rows {
		ladders = append(ladders, core.FormatLadder{ID: row.ID, Name: row.Name, PerEpisode: row.PerEpisode != 0})
	}

	return ladders, nil
}

// SaveFormatLadder stores a ladder and its tiers, in their order. A ladder
// without an identifier is created. For one that exists, a tier that names
// one of its formats keeps it, and the scores profiles give it; a tier
// without an identifier is created; the tiers left out are removed, with
// their scores. It returns the ladder and its tiers as stored.
func (s *Store) SaveFormatLadder(ctx context.Context, ladder core.FormatLadder, tiers []core.CustomFormat) (core.FormatLadder, []core.CustomFormat, error) {
	stored := slices.Clone(tiers)
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		q := sqlcgen.New(tx)

		kept, err := saveLadderRow(ctx, q, &ladder)
		if err != nil {
			return err
		}
		for position := range stored {
			tier := &stored[position]
			tier.LadderID, tier.Position = ladder.ID, position
			tier.LadderName, tier.PerEpisode = ladder.Name, ladder.PerEpisode
			if err := saveTier(ctx, q, tier, kept); err != nil {
				return err
			}
		}
		for _, id := range kept {
			if !slices.ContainsFunc(stored, func(tier core.CustomFormat) bool { return tier.ID == id }) {
				if err := q.DeleteLadderTier(ctx, sqlcgen.DeleteLadderTierParams{ID: id, LadderID: sql.NullInt64{Int64: ladder.ID, Valid: true}}); err != nil {
					return fmt.Errorf("delete tier %d of ladder %d: %w", id, ladder.ID, err)
				}
			}
		}

		return nil
	})
	if err != nil {
		return core.FormatLadder{}, nil, err
	}

	return ladder, stored, nil
}

// saveLadderRow creates or renames the ladder and returns the identifiers of
// the tiers it had.
func saveLadderRow(ctx context.Context, q *sqlcgen.Queries, ladder *core.FormatLadder) ([]int64, error) {
	if ladder.ID == 0 {
		id, err := q.InsertFormatLadder(ctx, sqlcgen.InsertFormatLadderParams{Name: ladder.Name, PerEpisode: boolToInt(ladder.PerEpisode)})
		if isUniqueViolation(err) {
			return nil, core.ErrFormatLadderExists
		}
		if err != nil {
			return nil, fmt.Errorf("insert format ladder: %w", err)
		}
		ladder.ID = id

		return nil, nil
	}

	changed, err := q.UpdateFormatLadder(ctx, sqlcgen.UpdateFormatLadderParams{
		Name: ladder.Name, PerEpisode: boolToInt(ladder.PerEpisode), ID: ladder.ID,
	})
	if isUniqueViolation(err) {
		return nil, core.ErrFormatLadderExists
	}
	if err != nil {
		return nil, fmt.Errorf("update format ladder %d: %w", ladder.ID, err)
	}
	if changed == 0 {
		return nil, core.ErrFormatLadderNotFound
	}
	kept, err := q.ListLadderTierIDs(ctx, sql.NullInt64{Int64: ladder.ID, Valid: true})
	if err != nil {
		return nil, fmt.Errorf("select tiers of ladder %d: %w", ladder.ID, err)
	}

	return kept, nil
}

// saveTier creates a tier, or rewrites one of those the ladder had.
func saveTier(ctx context.Context, q *sqlcgen.Queries, tier *core.CustomFormat, had []int64) error {
	ladderID := sql.NullInt64{Int64: tier.LadderID, Valid: true}
	if tier.ID == 0 {
		id, err := q.InsertCustomFormat(ctx, sqlcgen.InsertCustomFormatParams{
			Name: tier.Name, LadderID: ladderID, Position: int64(tier.Position), InFilename: boolToInt(tier.InFilename),
		})
		if isUniqueViolation(err) {
			return fmt.Errorf("%w: %q", core.ErrCustomFormatExists, tier.Name)
		}
		if err != nil {
			return fmt.Errorf("insert tier %q: %w", tier.Name, err)
		}
		tier.ID = id

		return insertConditions(ctx, q, *tier)
	}

	if !slices.Contains(had, tier.ID) {
		return fmt.Errorf("%w: tier %d is not of ladder %d", core.ErrCustomFormatNotFound, tier.ID, tier.LadderID)
	}
	_, err := q.UpdateLadderTier(ctx, sqlcgen.UpdateLadderTierParams{
		Name: tier.Name, Position: int64(tier.Position), InFilename: boolToInt(tier.InFilename), ID: tier.ID, LadderID: ladderID,
	})
	if isUniqueViolation(err) {
		return fmt.Errorf("%w: %q", core.ErrCustomFormatExists, tier.Name)
	}
	if err != nil {
		return fmt.Errorf("update tier %d: %w", tier.ID, err)
	}
	if err := q.DeleteCustomFormatConditions(ctx, tier.ID); err != nil {
		return fmt.Errorf("clear conditions of tier %d: %w", tier.ID, err)
	}

	return insertConditions(ctx, q, *tier)
}

// DeleteFormatLadder forgets a ladder, its tiers and the scores profiles
// gave them.
func (s *Store) DeleteFormatLadder(ctx context.Context, id int64) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		deleted, err := sqlcgen.New(tx).DeleteFormatLadder(ctx, id)
		if err != nil {
			return fmt.Errorf("delete format ladder %d: %w", id, err)
		}
		if deleted == 0 {
			return core.ErrFormatLadderNotFound
		}

		return nil
	})
}
