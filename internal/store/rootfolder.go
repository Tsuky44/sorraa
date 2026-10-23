package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/Tsuky44/sorraa/internal/core"
	"github.com/Tsuky44/sorraa/internal/store/sqlcgen"
)

// maxRootFolders bounds the list of root folders: an installation has a
// handful of them.
const maxRootFolders = 200

// CreateRootFolder stores a root folder and makes it the default of its
// kinds, taking them over from any other folder.
func (s *Store) CreateRootFolder(ctx context.Context, folder core.RootFolder) (core.RootFolder, error) {
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		q := sqlcgen.New(tx)

		id, err := q.InsertRootFolder(ctx, folder.Path)
		if isUniqueViolation(err) {
			return core.ErrRootFolderExists
		}
		if err != nil {
			return fmt.Errorf("insert root folder: %w", err)
		}
		folder.ID = id

		return setDefaults(ctx, q, id, folder.DefaultFor)
	})
	if err != nil {
		return core.RootFolder{}, err
	}

	return folder, nil
}

// RootFolder returns one root folder, or core.ErrRootFolderNotFound.
func (s *Store) RootFolder(ctx context.Context, id int64) (core.RootFolder, error) {
	q := s.reader()

	row, err := q.GetRootFolder(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return core.RootFolder{}, core.ErrRootFolderNotFound
	}
	if err != nil {
		return core.RootFolder{}, fmt.Errorf("select root folder %d: %w", id, err)
	}
	defaults, err := defaultsByFolder(ctx, q)
	if err != nil {
		return core.RootFolder{}, err
	}

	return toRootFolder(row, defaults), nil
}

// RootFolders returns the root folders, by path.
func (s *Store) RootFolders(ctx context.Context) ([]core.RootFolder, error) {
	q := s.reader()

	rows, err := q.ListRootFolders(ctx, maxRootFolders)
	if err != nil {
		return nil, fmt.Errorf("select root folders: %w", err)
	}
	defaults, err := defaultsByFolder(ctx, q)
	if err != nil {
		return nil, err
	}

	folders := make([]core.RootFolder, 0, len(rows))
	for _, row := range rows {
		folders = append(folders, toRootFolder(row, defaults))
	}

	return folders, nil
}

// SetRootFolderDefaults makes a root folder the default of exactly the given
// kinds: it takes them over from other folders and gives up the others.
func (s *Store) SetRootFolderDefaults(ctx context.Context, id int64, kinds []core.MediaKind) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		q := sqlcgen.New(tx)

		if _, err := q.GetRootFolder(ctx, id); errors.Is(err, sql.ErrNoRows) {
			return core.ErrRootFolderNotFound
		} else if err != nil {
			return fmt.Errorf("select root folder %d: %w", id, err)
		}

		return setDefaults(ctx, q, id, kinds)
	})
}

// DeleteRootFolder forgets a root folder. The versions kept in it are left
// without a root folder and the files the library held there are forgotten;
// nothing on disk is touched.
func (s *Store) DeleteRootFolder(ctx context.Context, id int64) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		q := sqlcgen.New(tx)
		if err := q.DeleteRootFolderFiles(ctx, id); err != nil {
			return fmt.Errorf("forget files of root folder %d: %w", id, err)
		}
		if err := q.DetachRootFolderVersions(ctx, sql.NullInt64{Int64: id, Valid: true}); err != nil {
			return fmt.Errorf("detach versions of root folder %d: %w", id, err)
		}
		deleted, err := q.DeleteRootFolder(ctx, id)
		if err != nil {
			return fmt.Errorf("delete root folder %d: %w", id, err)
		}
		if deleted == 0 {
			return core.ErrRootFolderNotFound
		}

		return nil
	})
}

func setDefaults(ctx context.Context, q *sqlcgen.Queries, id int64, kinds []core.MediaKind) error {
	if err := q.DeleteRootFolderDefaults(ctx, id); err != nil {
		return fmt.Errorf("clear defaults of root folder %d: %w", id, err)
	}
	for _, kind := range kinds {
		err := q.UpsertRootFolderDefault(ctx, sqlcgen.UpsertRootFolderDefaultParams{Kind: string(kind), RootFolderID: id})
		if err != nil {
			return fmt.Errorf("set root folder %d as default for %s: %w", id, kind, err)
		}
	}

	return nil
}

// defaultsByFolder returns, for each root folder, the kinds it is the
// default for, sorted.
func defaultsByFolder(ctx context.Context, q *sqlcgen.Queries) (map[int64][]core.MediaKind, error) {
	rows, err := q.ListRootFolderDefaults(ctx)
	if err != nil {
		return nil, fmt.Errorf("select root folder defaults: %w", err)
	}
	defaults := make(map[int64][]core.MediaKind, len(rows))
	for _, row := range rows {
		defaults[row.RootFolderID] = append(defaults[row.RootFolderID], core.MediaKind(row.Kind))
	}

	return defaults, nil
}

func toRootFolder(row sqlcgen.RootFolder, defaults map[int64][]core.MediaKind) core.RootFolder {
	folder := core.RootFolder{ID: row.ID, Path: row.Path, DefaultFor: defaults[row.ID]}
	if folder.DefaultFor == nil {
		folder.DefaultFor = []core.MediaKind{}
	}

	return folder
}
