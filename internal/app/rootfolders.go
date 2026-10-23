package app

import (
	"context"
	"fmt"
	"slices"

	"github.com/Tsuky44/sorraa/internal/core"
)

// RootFolderStore is the port to the persisted root folders.
type RootFolderStore interface {
	// CreateRootFolder returns core.ErrRootFolderExists for a path already
	// declared.
	CreateRootFolder(ctx context.Context, folder core.RootFolder) (core.RootFolder, error)
	RootFolders(ctx context.Context) ([]core.RootFolder, error)
	RootFolder(ctx context.Context, id int64) (core.RootFolder, error)
	// SetRootFolderDefaults makes a folder the default of exactly these
	// kinds, taking them over from the other folders.
	SetRootFolderDefaults(ctx context.Context, id int64, kinds []core.MediaKind) error
	// DeleteRootFolder returns core.ErrRootFolderInUse while a version is
	// kept in the folder.
	DeleteRootFolder(ctx context.Context, id int64) error
}

// Directories is the port to the file system, for what the use cases need to
// know about it.
type Directories interface {
	IsDir(path string) (bool, error)
}

// RootFolders is the use cases around the directories the library keeps its
// media under (EF-04).
type RootFolders struct {
	store RootFolderStore
	dirs  Directories
}

// NewRootFolders wires the root folder use cases to their ports.
func NewRootFolders(store RootFolderStore, dirs Directories) *RootFolders {
	return &RootFolders{store: store, dirs: dirs}
}

// Add declares an existing directory as a root folder, the default for the
// given kinds of media.
func (r *RootFolders) Add(ctx context.Context, path string, defaultFor []core.MediaKind) (core.RootFolder, error) {
	folder, err := core.NewRootFolder(path, defaultFor)
	if err != nil {
		return core.RootFolder{}, fmt.Errorf("add root folder: %w", err)
	}
	// Looking at the disk happens before, never inside, the write transaction.
	isDir, err := r.dirs.IsDir(folder.Path)
	if err != nil {
		return core.RootFolder{}, fmt.Errorf("add root folder %s: %w", folder.Path, err)
	}
	if !isDir {
		return core.RootFolder{}, fmt.Errorf("add root folder: %w: %s", core.ErrFolderNotFound, folder.Path)
	}

	created, err := r.store.CreateRootFolder(ctx, folder)
	if err != nil {
		return core.RootFolder{}, fmt.Errorf("add root folder %s: %w", folder.Path, err)
	}

	return created, nil
}

// List returns the root folders.
func (r *RootFolders) List(ctx context.Context) ([]core.RootFolder, error) {
	folders, err := r.store.RootFolders(ctx)
	if err != nil {
		return nil, fmt.Errorf("list root folders: %w", err)
	}

	return folders, nil
}

// SetDefaults makes a root folder the default of exactly the given kinds.
func (r *RootFolders) SetDefaults(ctx context.Context, id int64, kinds []core.MediaKind) (core.RootFolder, error) {
	kinds, err := core.NormalizeKinds(kinds)
	if err != nil {
		return core.RootFolder{}, fmt.Errorf("set defaults of root folder %d: %w", id, err)
	}
	if err := r.store.SetRootFolderDefaults(ctx, id, kinds); err != nil {
		return core.RootFolder{}, fmt.Errorf("set defaults of root folder %d: %w", id, err)
	}
	folder, err := r.store.RootFolder(ctx, id)
	if err != nil {
		return core.RootFolder{}, fmt.Errorf("root folder %d: %w", id, err)
	}

	return folder, nil
}

// Remove forgets a root folder, whatever the library keeps in it. The
// directory and what it contains stay on disk.
func (r *RootFolders) Remove(ctx context.Context, id int64) error {
	if err := r.store.DeleteRootFolder(ctx, id); err != nil {
		return fmt.Errorf("remove root folder %d: %w", id, err)
	}

	return nil
}

// Choose returns the root folder a new media of this kind goes to: the one
// asked for when requested is not 0, else the default of the kind, else 0
// when the kind has none.
func (r *RootFolders) Choose(ctx context.Context, kind core.MediaKind, requested int64) (int64, error) {
	if requested != 0 {
		folder, err := r.store.RootFolder(ctx, requested)
		if err != nil {
			return 0, fmt.Errorf("root folder %d: %w", requested, err)
		}

		return folder.ID, nil
	}

	folders, err := r.store.RootFolders(ctx)
	if err != nil {
		return 0, fmt.Errorf("default root folder for %s: %w", kind, err)
	}
	for _, folder := range folders {
		if slices.Contains(folder.DefaultFor, kind) {
			return folder.ID, nil
		}
	}

	return 0, nil
}
