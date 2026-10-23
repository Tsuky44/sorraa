package store_test

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/Tsuky44/sorraa/internal/core"
	"github.com/Tsuky44/sorraa/internal/store"
)

func rootFolder(t *testing.T, s *store.Store, name string, defaultFor ...core.MediaKind) core.RootFolder {
	t.Helper()

	folder, err := core.NewRootFolder(filepath.Join(t.TempDir(), name), defaultFor)
	if err != nil {
		t.Fatal(err)
	}
	created, err := s.CreateRootFolder(context.Background(), folder)
	if err != nil {
		t.Fatalf("CreateRootFolder(%s) error = %v", name, err)
	}

	return created
}

func TestRootFoldersRoundTrip(t *testing.T) {
	t.Parallel()
	s := open(t, filepath.Join(t.TempDir(), "sorraa.db"))
	ctx := context.Background()

	films := rootFolder(t, s, "films", core.MediaKindMovie)
	shows := rootFolder(t, s, "series", core.MediaKindSeries)
	if films.ID == 0 || shows.ID == 0 || films.ID == shows.ID {
		t.Fatalf("CreateRootFolder() ids = %d and %d", films.ID, shows.ID)
	}

	got, err := s.RootFolder(ctx, films.ID)
	if err != nil || !reflect.DeepEqual(got, films) {
		t.Errorf("RootFolder() = %+v, %v; want %+v", got, err, films)
	}

	all, err := s.RootFolders(ctx)
	if err != nil {
		t.Fatalf("RootFolders() error = %v", err)
	}
	if len(all) != 2 || !reflect.DeepEqual(findFolder(all, films.ID), films) || !reflect.DeepEqual(findFolder(all, shows.ID), shows) {
		t.Errorf("RootFolders() = %+v, want both folders with their defaults", all)
	}
}

func findFolder(folders []core.RootFolder, id int64) core.RootFolder {
	for _, folder := range folders {
		if folder.ID == id {
			return folder
		}
	}

	return core.RootFolder{}
}

func TestAKindHasOneDefaultRootFolder(t *testing.T) {
	t.Parallel()
	s := open(t, filepath.Join(t.TempDir(), "sorraa.db"))
	ctx := context.Background()
	first := rootFolder(t, s, "first", core.MediaKindMovie, core.MediaKindSeries)
	second := rootFolder(t, s, "second")

	// The second folder takes films over; series stay with the first.
	if err := s.SetRootFolderDefaults(ctx, second.ID, []core.MediaKind{core.MediaKindMovie}); err != nil {
		t.Fatalf("SetRootFolderDefaults() error = %v", err)
	}

	all, err := s.RootFolders(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got := findFolder(all, first.ID).DefaultFor; !reflect.DeepEqual(got, []core.MediaKind{core.MediaKindSeries}) {
		t.Errorf("first folder is the default for %v, want series only", got)
	}
	if got := findFolder(all, second.ID).DefaultFor; !reflect.DeepEqual(got, []core.MediaKind{core.MediaKindMovie}) {
		t.Errorf("second folder is the default for %v, want films only", got)
	}

	// A folder can give its defaults up.
	if err := s.SetRootFolderDefaults(ctx, second.ID, nil); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.RootFolder(ctx, second.ID); len(got.DefaultFor) != 0 {
		t.Errorf("second folder is still the default for %v", got.DefaultFor)
	}
}

func TestRootFolderErrors(t *testing.T) {
	t.Parallel()
	s := open(t, filepath.Join(t.TempDir(), "sorraa.db"))
	ctx := context.Background()
	films := rootFolder(t, s, "films")

	if _, err := s.CreateRootFolder(ctx, core.RootFolder{Path: films.Path}); !errors.Is(err, core.ErrRootFolderExists) {
		t.Errorf("CreateRootFolder(same path) error = %v, want %v", err, core.ErrRootFolderExists)
	}
	if _, err := s.RootFolder(ctx, 42); !errors.Is(err, core.ErrRootFolderNotFound) {
		t.Errorf("RootFolder(unknown) error = %v, want %v", err, core.ErrRootFolderNotFound)
	}
	if err := s.SetRootFolderDefaults(ctx, 42, []core.MediaKind{core.MediaKindMovie}); !errors.Is(err, core.ErrRootFolderNotFound) {
		t.Errorf("SetRootFolderDefaults(unknown) error = %v, want %v", err, core.ErrRootFolderNotFound)
	}
	if err := s.DeleteRootFolder(ctx, 42); !errors.Is(err, core.ErrRootFolderNotFound) {
		t.Errorf("DeleteRootFolder(unknown) error = %v, want %v", err, core.ErrRootFolderNotFound)
	}
}

func TestDeletingARootFolderHoldingAVersionDetachesIt(t *testing.T) {
	t.Parallel()
	s := open(t, filepath.Join(t.TempDir(), "sorraa.db"))
	ctx := context.Background()
	used := rootFolder(t, s, "used", core.MediaKindMovie)
	unused := rootFolder(t, s, "unused")

	film := movie(t, 603, "The Matrix")
	film.Versions[0].RootFolderID = used.ID
	created, err := s.CreateMedia(ctx, film)
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.Media(ctx, created.ID)
	if err != nil || got.Versions[0].RootFolderID != used.ID {
		t.Fatalf("Media() version = %+v, %v; want it in root folder %d", got.Versions, err, used.ID)
	}

	if err := s.DeleteRootFolder(ctx, unused.ID); err != nil {
		t.Errorf("DeleteRootFolder(unused) error = %v", err)
	}
	if err := s.DeleteRootFolder(ctx, used.ID); err != nil {
		t.Errorf("DeleteRootFolder(used) error = %v", err)
	}
	if all, err := s.RootFolders(ctx); err != nil || len(all) != 0 {
		t.Errorf("RootFolders() = %+v, %v; want none left", all, err)
	}
	got, err = s.Media(ctx, created.ID)
	if err != nil || got.Versions[0].RootFolderID != 0 {
		t.Errorf("Media() version = %+v, %v; want it without a root folder", got.Versions, err)
	}
}
