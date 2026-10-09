package app_test

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
)

// fakeFolderStore keeps root folders in memory, ids from 1.
type fakeFolderStore struct {
	folders []core.RootFolder
	inUse   map[int64]bool
}

func (f *fakeFolderStore) CreateRootFolder(ctx context.Context, folder core.RootFolder) (core.RootFolder, error) {
	for _, existing := range f.folders {
		if existing.Path == folder.Path {
			return core.RootFolder{}, core.ErrRootFolderExists
		}
	}
	folder.ID = int64(len(f.folders) + 1)
	f.folders = append(f.folders, core.RootFolder{ID: folder.ID, Path: folder.Path, DefaultFor: []core.MediaKind{}})
	if err := f.SetRootFolderDefaults(ctx, folder.ID, folder.DefaultFor); err != nil {
		return core.RootFolder{}, err
	}

	return folder, nil
}

func (f *fakeFolderStore) RootFolders(context.Context) ([]core.RootFolder, error) {
	return slices.Clone(f.folders), nil
}

func (f *fakeFolderStore) RootFolder(_ context.Context, id int64) (core.RootFolder, error) {
	for _, folder := range f.folders {
		if folder.ID == id {
			return folder, nil
		}
	}

	return core.RootFolder{}, core.ErrRootFolderNotFound
}

func (f *fakeFolderStore) SetRootFolderDefaults(_ context.Context, id int64, kinds []core.MediaKind) error {
	found := false
	for i := range f.folders {
		if f.folders[i].ID == id {
			found = true
			f.folders[i].DefaultFor = slices.Clone(kinds)

			continue
		}
		f.folders[i].DefaultFor = slices.DeleteFunc(slices.Clone(f.folders[i].DefaultFor), func(kind core.MediaKind) bool {
			return slices.Contains(kinds, kind)
		})
	}
	if !found {
		return core.ErrRootFolderNotFound
	}

	return nil
}

func (f *fakeFolderStore) DeleteRootFolder(_ context.Context, id int64) error {
	if f.inUse[id] {
		return core.ErrRootFolderInUse
	}
	before := len(f.folders)
	f.folders = slices.DeleteFunc(f.folders, func(folder core.RootFolder) bool { return folder.ID == id })
	if len(f.folders) == before {
		return core.ErrRootFolderNotFound
	}

	return nil
}

// fakeDirs knows which paths are directories.
type fakeDirs map[string]bool

func (f fakeDirs) IsDir(path string) (bool, error) {
	return f[path], nil
}

func newRootFolders(t *testing.T) (folders *app.RootFolders, store *fakeFolderStore, films, shows string) {
	t.Helper()

	films, shows = filepath.Join(t.TempDir(), "films"), filepath.Join(t.TempDir(), "series")
	store = &fakeFolderStore{inUse: map[int64]bool{}}

	return app.NewRootFolders(store, fakeDirs{films: true, shows: true}), store, films, shows
}

func TestRootFoldersAddAndChoose(t *testing.T) {
	t.Parallel()
	folders, _, films, shows := newRootFolders(t)
	ctx := context.Background()

	filmFolder, err := folders.Add(ctx, films, []core.MediaKind{core.MediaKindMovie})
	if err != nil {
		t.Fatalf("Add() error = %v", err)
	}
	showFolder, err := folders.Add(ctx, shows, nil)
	if err != nil {
		t.Fatalf("Add() error = %v", err)
	}

	tests := []struct {
		name      string
		kind      core.MediaKind
		requested int64
		want      int64
		wantErr   error
	}{
		{name: "a film goes to the default folder of films", kind: core.MediaKindMovie, want: filmFolder.ID},
		{name: "a series has no default folder yet", kind: core.MediaKindSeries, want: 0},
		{name: "an asked folder wins over the default", kind: core.MediaKindMovie, requested: showFolder.ID, want: showFolder.ID},
		{name: "an asked folder that does not exist is refused", kind: core.MediaKindMovie, requested: 42, wantErr: core.ErrRootFolderNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := folders.Choose(ctx, tt.kind, tt.requested)
			if !errors.Is(err, tt.wantErr) || got != tt.want {
				t.Errorf("Choose() = %d, %v; want %d, %v", got, err, tt.want, tt.wantErr)
			}
		})
	}
}

func TestRootFoldersSetDefaultsAndRemove(t *testing.T) {
	t.Parallel()
	folders, store, films, shows := newRootFolders(t)
	ctx := context.Background()
	first, _ := folders.Add(ctx, films, []core.MediaKind{core.MediaKindMovie})
	second, _ := folders.Add(ctx, shows, nil)

	got, err := folders.SetDefaults(ctx, second.ID, []core.MediaKind{core.MediaKindSeries, core.MediaKindMovie})
	if err != nil || !slices.Equal(got.DefaultFor, []core.MediaKind{core.MediaKindMovie, core.MediaKindSeries}) {
		t.Errorf("SetDefaults() = %+v, %v; want both kinds, sorted", got, err)
	}
	if all, _ := folders.List(ctx); len(all) != 2 || len(all[0].DefaultFor) != 0 {
		t.Errorf("List() = %+v, want the first folder without any default left", all)
	}
	if _, err := folders.SetDefaults(ctx, second.ID, []core.MediaKind{"book"}); !errors.Is(err, core.ErrInvalid) {
		t.Errorf("SetDefaults(unknown kind) error = %v, want %v", err, core.ErrInvalid)
	}

	store.inUse[second.ID] = true
	if err := folders.Remove(ctx, second.ID); !errors.Is(err, core.ErrRootFolderInUse) {
		t.Errorf("Remove(used) error = %v, want %v", err, core.ErrRootFolderInUse)
	}
	if err := folders.Remove(ctx, first.ID); err != nil {
		t.Errorf("Remove() error = %v", err)
	}
}

func TestRootFoldersAddErrors(t *testing.T) {
	t.Parallel()
	folders, store, films, _ := newRootFolders(t)
	ctx := context.Background()
	if _, err := folders.Add(ctx, films, nil); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name    string
		path    string
		wantErr error
	}{
		{name: "a folder already declared", path: films, wantErr: core.ErrRootFolderExists},
		{name: "a path that is not a directory", path: filepath.Join(films, "absent"), wantErr: core.ErrFolderNotFound},
		{name: "a relative path", path: "films", wantErr: core.ErrInvalid},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := folders.Add(ctx, tt.path, nil)
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("Add() error = %v, want %v", err, tt.wantErr)
			}
			if len(store.folders) != 1 {
				t.Errorf("a refused folder was stored: %+v", store.folders)
			}
		})
	}
}
