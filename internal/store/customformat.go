package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/Tsuky44/sorraa/internal/core"
	"github.com/Tsuky44/sorraa/internal/store/sqlcgen"
)

// maxCustomFormats bounds the list of custom formats.
const maxCustomFormats = 500

// CreateCustomFormat stores a custom format with its conditions.
func (s *Store) CreateCustomFormat(ctx context.Context, format core.CustomFormat) (core.CustomFormat, error) {
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		q := sqlcgen.New(tx)

		id, err := q.InsertCustomFormat(ctx, sqlcgen.InsertCustomFormatParams{Name: format.Name, InFilename: boolToInt(format.InFilename)})
		if isUniqueViolation(err) {
			return core.ErrCustomFormatExists
		}
		if err != nil {
			return fmt.Errorf("insert custom format: %w", err)
		}
		format.ID = id

		return insertConditions(ctx, q, format)
	})
	if err != nil {
		return core.CustomFormat{}, err
	}

	return format, nil
}

// UpdateCustomFormat replaces the name and the conditions of a custom
// format; the scores profiles give it stay.
func (s *Store) UpdateCustomFormat(ctx context.Context, format core.CustomFormat) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		q := sqlcgen.New(tx)

		changed, err := q.UpdateCustomFormat(ctx, sqlcgen.UpdateCustomFormatParams{Name: format.Name, InFilename: boolToInt(format.InFilename), ID: format.ID})
		if isUniqueViolation(err) {
			return core.ErrCustomFormatExists
		}
		if err != nil {
			return fmt.Errorf("update custom format %d: %w", format.ID, err)
		}
		if changed == 0 {
			return core.ErrCustomFormatNotFound
		}
		if err := q.DeleteCustomFormatConditions(ctx, format.ID); err != nil {
			return fmt.Errorf("clear conditions of custom format %d: %w", format.ID, err)
		}

		return insertConditions(ctx, q, format)
	})
}

// CustomFormat returns one custom format, or core.ErrCustomFormatNotFound.
func (s *Store) CustomFormat(ctx context.Context, id int64) (core.CustomFormat, error) {
	q := s.reader()

	row, err := q.GetCustomFormat(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return core.CustomFormat{}, core.ErrCustomFormatNotFound
	}
	if err != nil {
		return core.CustomFormat{}, fmt.Errorf("select custom format %d: %w", id, err)
	}
	formats, err := withConditions(ctx, q, []sqlcgen.CustomFormat{row})
	if err != nil {
		return core.CustomFormat{}, err
	}

	return formats[0], nil
}

// CustomFormats returns the custom formats, by name: those on their own and
// the tiers of the ladders, each with what its ladder says.
func (s *Store) CustomFormats(ctx context.Context) ([]core.CustomFormat, error) {
	q := s.reader()

	rows, err := q.ListCustomFormats(ctx, maxCustomFormats)
	if err != nil {
		return nil, fmt.Errorf("select custom formats: %w", err)
	}

	return withConditions(ctx, q, rows)
}

// DeleteCustomFormat forgets a custom format and the scores profiles gave
// it.
func (s *Store) DeleteCustomFormat(ctx context.Context, id int64) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		deleted, err := sqlcgen.New(tx).DeleteCustomFormat(ctx, id)
		if err != nil {
			return fmt.Errorf("delete custom format %d: %w", id, err)
		}
		if deleted == 0 {
			return core.ErrCustomFormatNotFound
		}

		return nil
	})
}

func insertConditions(ctx context.Context, q *sqlcgen.Queries, format core.CustomFormat) error {
	for position, condition := range format.Conditions {
		err := q.InsertCustomFormatCondition(ctx, sqlcgen.InsertCustomFormatConditionParams{
			FormatID: format.ID,
			Position: int64(position),
			Kind:     string(condition.Kind),
			Value:    condition.Value,
			Negate:   boolToInt(condition.Negate),
			Required: boolToInt(condition.Required),
		})
		if err != nil {
			return fmt.Errorf("insert condition %d of custom format %d: %w", position, format.ID, err)
		}
	}

	return nil
}

func withConditions(ctx context.Context, q *sqlcgen.Queries, rows []sqlcgen.CustomFormat) ([]core.CustomFormat, error) {
	conditions, err := q.ListCustomFormatConditions(ctx)
	if err != nil {
		return nil, fmt.Errorf("select conditions of custom formats: %w", err)
	}

	ladders, err := q.ListFormatLadders(ctx, maxFormatLadders)
	if err != nil {
		return nil, fmt.Errorf("select format ladders: %w", err)
	}

	formats := make([]core.CustomFormat, 0, len(rows))
	for _, row := range rows {
		read := []core.Condition{}
		for _, condition := range conditions {
			if condition.FormatID == row.ID {
				read = append(read, core.Condition{
					Kind:   core.ConditionKind(condition.Kind),
					Value:  condition.Value,
					Negate: condition.Negate != 0, Required: condition.Required != 0,
				})
			}
		}
		// Compiled once here, not at each release weighed.
		format := core.RestoreCustomFormat(row.ID, row.Name, read)
		format.InFilename = row.InFilename != 0
		if row.LadderID.Valid {
			format.LadderID, format.Position = row.LadderID.Int64, int(row.Position)
			for _, ladder := range ladders {
				if ladder.ID == format.LadderID {
					format.LadderName, format.PerEpisode = ladder.Name, ladder.PerEpisode != 0
				}
			}
		}
		formats = append(formats, format)
	}

	return formats, nil
}
