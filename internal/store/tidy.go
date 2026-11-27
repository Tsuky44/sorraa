package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
	"github.com/Tsuky44/sorraa/internal/store/sqlcgen"
)

// IgnoreTidyFindings records findings the tidy scans leave out from now on
// (ADR 0052), and returns how many were not ignored before. It returns
// core.ErrRootFolderNotFound when a root folder does not exist; nothing is
// recorded then.
func (s *Store) IgnoreTidyFindings(ctx context.Context, ignores []core.TidyIgnore) (int, error) {
	added := 0
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		queries := sqlcgen.New(tx)
		for _, ignore := range ignores {
			rows, err := queries.InsertTidyIgnore(ctx, sqlcgen.InsertTidyIgnoreParams{
				RootFolderID: ignore.RootFolderID, Path: ignore.Path, IsDir: boolToInt(ignore.IsDir),
				Category: ignore.Category, MediaTitle: ignore.MediaTitle, KeptPath: ignore.KeptPath,
				IgnoredAt: ignore.IgnoredAt.Unix(),
			})
			if isForeignKeyViolation(err) {
				return core.ErrRootFolderNotFound
			}
			if err != nil {
				return fmt.Errorf("insert tidy ignore: %w", err)
			}
			added += int(rows)
		}

		return nil
	})
	if err != nil {
		return 0, err
	}

	return added, nil
}

// TidyIgnores returns up to limit ignored findings, the latest first, below
// beforeID (0 for the latest), and how many there are in all.
func (s *Store) TidyIgnores(ctx context.Context, beforeID int64, limit int) ([]core.TidyIgnore, int, error) {
	rows, err := s.reader().ListTidyIgnores(ctx, sqlcgen.ListTidyIgnoresParams{BeforeID: beforeID, PageSize: int64(limit)})
	if err != nil {
		return nil, 0, fmt.Errorf("select tidy ignores: %w", err)
	}
	total, err := s.reader().CountTidyIgnores(ctx)
	if err != nil {
		return nil, 0, fmt.Errorf("count tidy ignores: %w", err)
	}

	ignores := make([]core.TidyIgnore, 0, len(rows))
	for _, row := range rows {
		ignores = append(ignores, core.TidyIgnore{
			ID: row.ID, RootFolderID: row.RootFolderID, RootPath: row.RootPath, Path: row.Path, IsDir: row.IsDir != 0,
			Category: row.Category, MediaTitle: row.MediaTitle, KeptPath: row.KeptPath,
			IgnoredAt: time.Unix(row.IgnoredAt, 0).UTC(),
		})
	}

	return ignores, int(total), nil
}

// TidyIgnoreKeys returns up to limit ignored findings above afterID, in the
// order they were ignored, with only where they are.
func (s *Store) TidyIgnoreKeys(ctx context.Context, afterID int64, limit int) ([]core.TidyIgnore, error) {
	rows, err := s.reader().ListTidyIgnoreKeys(ctx, sqlcgen.ListTidyIgnoreKeysParams{AfterID: afterID, PageSize: int64(limit)})
	if err != nil {
		return nil, fmt.Errorf("select tidy ignore keys: %w", err)
	}

	ignores := make([]core.TidyIgnore, 0, len(rows))
	for _, row := range rows {
		ignores = append(ignores, core.TidyIgnore{ID: row.ID, RootFolderID: row.RootFolderID, Path: row.Path, IsDir: row.IsDir != 0})
	}

	return ignores, nil
}

// DeleteTidyIgnore stops ignoring a finding. It returns
// core.ErrTidyIgnoreNotFound when there is none of that id.
func (s *Store) DeleteTidyIgnore(ctx context.Context, id int64) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		rows, err := sqlcgen.New(tx).DeleteTidyIgnore(ctx, id)
		if err != nil {
			return fmt.Errorf("delete tidy ignore: %w", err)
		}
		if rows == 0 {
			return core.ErrTidyIgnoreNotFound
		}

		return nil
	})
}

// ClearTidyIgnores stops ignoring every finding.
func (s *Store) ClearTidyIgnores(ctx context.Context) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		if err := sqlcgen.New(tx).DeleteTidyIgnores(ctx); err != nil {
			return fmt.Errorf("delete tidy ignores: %w", err)
		}

		return nil
	})
}
