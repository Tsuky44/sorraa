package store_test

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
	"github.com/Tsuky44/sorraa/internal/store"
)

func open(t *testing.T, path string) *store.Store {
	t.Helper()

	s, err := store.Open(context.Background(), path)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Errorf("Close() error = %v", err)
		}
	})

	return s
}

func movie(t *testing.T, tmdbID int64, title string) core.Media {
	t.Helper()

	media, err := core.NewMovie(
		core.MovieMetadata{TMDBID: tmdbID, Title: title, ReleaseDate: time.Date(1999, 3, 31, 0, 0, 0, 0, time.UTC)},
		time.Date(2026, 10, 9, 10, 0, 0, 0, time.UTC),
	)
	if err != nil {
		t.Fatal(err)
	}

	return media
}

func TestCreateMediaRoundTrips(t *testing.T) {
	t.Parallel()
	s := open(t, filepath.Join(t.TempDir(), "sorraa.db"))
	ctx := context.Background()

	created, err := s.CreateMedia(ctx, movie(t, 603, "The Matrix"))
	if err != nil {
		t.Fatalf("CreateMedia() error = %v", err)
	}
	if created.ID == 0 || created.Units[0].ID == 0 || created.Versions[0].ID == 0 {
		t.Fatalf("CreateMedia() left an identifier unset: %+v", created)
	}

	got, err := s.Media(ctx, created.ID)
	if err != nil {
		t.Fatalf("Media() error = %v", err)
	}
	if !reflect.DeepEqual(got, created) {
		t.Errorf("Media() =\n%+v\nwant\n%+v", got, created)
	}
}

func TestCreateMediaRefusesADuplicateAndKeepsNothingOfIt(t *testing.T) {
	t.Parallel()
	s := open(t, filepath.Join(t.TempDir(), "sorraa.db"))
	ctx := context.Background()

	if _, err := s.CreateMedia(ctx, movie(t, 603, "The Matrix")); err != nil {
		t.Fatal(err)
	}
	_, err := s.CreateMedia(ctx, movie(t, 603, "The Matrix"))
	if !errors.Is(err, core.ErrMediaExists) {
		t.Fatalf("CreateMedia() error = %v, want %v", err, core.ErrMediaExists)
	}

	all, err := s.ListMedia(ctx, 0, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 1 || len(all[0].Units) != 1 || len(all[0].Versions) != 1 {
		t.Errorf("library after a refused duplicate = %+v, want the first film only", all)
	}
}

func TestMediaNotFound(t *testing.T) {
	t.Parallel()
	s := open(t, filepath.Join(t.TempDir(), "sorraa.db"))

	if _, err := s.Media(context.Background(), 42); !errors.Is(err, core.ErrMediaNotFound) {
		t.Errorf("Media() error = %v, want %v", err, core.ErrMediaNotFound)
	}
}

func TestListMediaPagesById(t *testing.T) {
	t.Parallel()
	s := open(t, filepath.Join(t.TempDir(), "sorraa.db"))
	ctx := context.Background()
	for i, title := range []string{"The Matrix", "The Matrix Reloaded", "The Matrix Revolutions"} {
		if _, err := s.CreateMedia(ctx, movie(t, int64(603+i), title)); err != nil {
			t.Fatal(err)
		}
	}

	page, err := s.ListMedia(ctx, 1, 1)
	if err != nil {
		t.Fatalf("ListMedia() error = %v", err)
	}
	if len(page) != 1 || page[0].Title != "The Matrix Reloaded" {
		t.Errorf("ListMedia(after 1, limit 1) = %+v, want the second film", page)
	}
}

func TestOpenTwiceKeepsDataAndAppliesMigrationsOnce(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "sorraa.db")
	ctx := context.Background()

	first, err := store.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := first.CreateMedia(ctx, movie(t, 603, "The Matrix")); err != nil {
		t.Fatal(err)
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}

	second := open(t, path)
	all, err := second.ListMedia(ctx, 0, 10)
	if err != nil {
		t.Fatalf("ListMedia() error = %v", err)
	}
	if len(all) != 1 {
		t.Errorf("library after reopening holds %d media, want 1", len(all))
	}
}
