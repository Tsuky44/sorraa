package store_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
)

func TestTidyIgnoresAreKeptPagedAndRemoved(t *testing.T) {
	t.Parallel()
	s := open(t, filepath.Join(t.TempDir(), "sorraa.db"))
	ctx := context.Background()

	films, err := s.CreateRootFolder(ctx, core.RootFolder{Path: filepath.Join(t.TempDir(), "films")})
	if err != nil {
		t.Fatal(err)
	}
	series, err := s.CreateRootFolder(ctx, core.RootFolder{Path: filepath.Join(t.TempDir(), "series")})
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 11, 27, 10, 12, 0, 0, time.UTC)
	added, err := s.IgnoreTidyFindings(ctx, []core.TidyIgnore{
		{RootFolderID: films.ID, Path: "Marvel/Avengers (2012).mkv", Category: "duplicate", MediaTitle: "Marvel", KeptPath: "Marvel (1969).mkv", IgnoredAt: at},
		{RootFolderID: series.ID, Path: "H/Saison 4/Bonus/Making-Of.mkv", Category: "extra", IgnoredAt: at.Add(time.Minute)},
		{RootFolderID: series.ID, Path: "H/Saison 4/Bonus", IsDir: true, Category: "empty_dir", IgnoredAt: at.Add(2 * time.Minute)},
	})
	if err != nil || added != 3 {
		t.Fatalf("IgnoreTidyFindings() = %d, %v; want 3", added, err)
	}

	// The same finding again is no new one; a file and a folder at one path are two.
	again, err := s.IgnoreTidyFindings(ctx, []core.TidyIgnore{
		{RootFolderID: films.ID, Path: "Marvel/Avengers (2012).mkv", Category: "orphan", IgnoredAt: at.Add(time.Hour)},
	})
	if err != nil || again != 0 {
		t.Fatalf("IgnoreTidyFindings(again) = %d, %v; want 0", again, err)
	}
	if _, err := s.IgnoreTidyFindings(ctx, []core.TidyIgnore{{RootFolderID: 999, Path: "x.mkv", Category: "orphan", IgnoredAt: at}}); !errors.Is(err, core.ErrRootFolderNotFound) {
		t.Fatalf("IgnoreTidyFindings(unknown root) error = %v, want ErrRootFolderNotFound", err)
	}

	page, total, err := s.TidyIgnores(ctx, 0, 2)
	if err != nil {
		t.Fatal(err)
	}
	if total != 3 || len(page) != 2 || page[0].Path != "H/Saison 4/Bonus" || !page[0].IsDir || page[1].Path != "H/Saison 4/Bonus/Making-Of.mkv" {
		t.Fatalf("TidyIgnores(first page) = %+v, total %d", page, total)
	}
	if page[0].RootPath != series.Path {
		t.Errorf("RootPath = %q, want %q", page[0].RootPath, series.Path)
	}
	rest, _, err := s.TidyIgnores(ctx, page[1].ID, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(rest) != 1 || rest[0].Category != "duplicate" || rest[0].MediaTitle != "Marvel" || rest[0].KeptPath != "Marvel (1969).mkv" || !rest[0].IgnoredAt.Equal(at) {
		t.Fatalf("TidyIgnores(second page) = %+v", rest)
	}

	keys, err := s.TidyIgnoreKeys(ctx, 0, 10)
	if err != nil || len(keys) != 3 || keys[0].Path != "Marvel/Avengers (2012).mkv" {
		t.Fatalf("TidyIgnoreKeys() = %+v, %v", keys, err)
	}

	if err := s.DeleteTidyIgnore(ctx, rest[0].ID); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteTidyIgnore(ctx, rest[0].ID); !errors.Is(err, core.ErrTidyIgnoreNotFound) {
		t.Fatalf("DeleteTidyIgnore(gone) error = %v, want ErrTidyIgnoreNotFound", err)
	}

	// Removing a root folder removes what was ignored in it.
	if err := s.DeleteRootFolder(ctx, series.ID); err != nil {
		t.Fatal(err)
	}
	if _, total, err := s.TidyIgnores(ctx, 0, 10); err != nil || total != 0 {
		t.Fatalf("after the root folder is removed: total %d, %v; want 0", total, err)
	}

	if _, err := s.IgnoreTidyFindings(ctx, []core.TidyIgnore{{RootFolderID: films.ID, Path: "a.mkv", Category: "orphan", IgnoredAt: at}}); err != nil {
		t.Fatal(err)
	}
	if err := s.ClearTidyIgnores(ctx); err != nil {
		t.Fatal(err)
	}
	if _, total, err := s.TidyIgnores(ctx, 0, 10); err != nil || total != 0 {
		t.Fatalf("after ClearTidyIgnores: total %d, %v; want 0", total, err)
	}
}
