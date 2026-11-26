package app_test

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
	"github.com/Tsuky44/sorraa/internal/fileops"
	"github.com/Tsuky44/sorraa/internal/store"
)

func openAppTestDB(t *testing.T) *store.Store {
	t.Helper()
	db, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "sorraa.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("close store: %v", err)
		}
	})

	return db
}

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func TestLibraryTidyDetectsDuplicatesSamplesExtrasOrphansAndEmptyDirs(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	db := openAppTestDB(t)
	rootDir := t.TempDir()

	root, err := db.CreateRootFolder(ctx, core.RootFolder{Path: rootDir, DefaultFor: []core.MediaKind{core.MediaKindMovie, core.MediaKindSeries}})
	if err != nil {
		t.Fatal(err)
	}

	movieMeta := core.TitleMetadata{
		Kind: core.MediaKindMovie, TMDBID: 603, Title: "The Matrix", OriginalTitle: "The Matrix",
		ReleaseDate: time.Date(1999, 3, 31, 0, 0, 0, 0, time.UTC),
	}
	movie, err := core.NewMedia(movieMeta, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	movie.Versions[0].RootFolderID = root.ID
	movie, err = db.CreateMedia(ctx, movie)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.SaveMediaFile(ctx, core.MediaFile{
		MediaID: movie.ID, UnitID: movie.Units[0].ID, VersionID: movie.Versions[0].ID,
		RootFolderID: root.ID, Path: "The Matrix (1999)/The Matrix (1999) Bluray-1080p.mkv",
		Size: 10000, Quality: core.QualityBluray1080p, ImportedAt: time.Now(),
	}); err != nil {
		t.Fatal(err)
	}

	seriesMeta := core.TitleMetadata{
		Kind: core.MediaKindSeries, TMDBID: 1396, Title: "Breaking Bad", OriginalTitle: "Breaking Bad",
		ReleaseDate: time.Date(2008, 1, 20, 0, 0, 0, 0, time.UTC),
		Seasons: []core.SeasonMetadata{{
			Number:   1,
			Episodes: []core.EpisodeMetadata{{Number: 1, Title: "Pilot"}},
		}},
	}
	series, err := core.NewMedia(seriesMeta, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	series.Versions[0].RootFolderID = root.ID
	series, err = db.CreateMedia(ctx, series)
	if err != nil {
		t.Fatal(err)
	}
	ep1 := series.Units[1]
	if _, err := db.SaveMediaFile(ctx, core.MediaFile{
		MediaID: series.ID, UnitID: ep1.ID, VersionID: series.Versions[0].ID,
		RootFolderID: root.ID, Path: "Breaking Bad (2008)/Season 01/Breaking Bad - S01E01 - Pilot.mkv",
		Size: 5000, Quality: core.QualityWebDL1080p, ImportedAt: time.Now(),
	}); err != nil {
		t.Fatal(err)
	}

	writeDisk := func(rel string, size int) {
		t.Helper()
		full := filepath.Join(rootDir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, make([]byte, size), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	// Held files.
	writeDisk("The Matrix (1999)/The Matrix (1999) Bluray-1080p.mkv", 10000)
	writeDisk("Breaking Bad (2008)/Season 01/Breaking Bad - S01E01 - Pilot.mkv", 5000)
	// Movie duplicate (same folder) + movie duplicate (another file matching title & year).
	writeDisk("The Matrix (1999)/The.Matrix.1999.720p.avi", 2000)
	writeDisk("The.Matrix.1999.DVDRip.mp4", 1500)
	// Series episode duplicate.
	writeDisk("Breaking Bad (2008)/Breaking.Bad.S01E01.HDTV.avi", 1200)
	// Sample & Extra.
	writeDisk("The Matrix (1999)/The.Matrix.1999.sample.mkv", 100)
	writeDisk("The Matrix (1999)/Extras/Making Of.mkv", 800)
	// Unlinked orphan pair (two untracked files for Inception: bigger kept as orphan, smaller as duplicate).
	writeDisk("Inception.2010.1080p.mkv", 9000)
	writeDisk("Inception.2010.720p.mkv", 3000)
	// Empty / video-less dir.
	writeDisk("Old Movie (2015)/movie.nfo", 50)

	files := fileops.New(db, time.Now)
	invalidated := false
	tidy := app.NewLibraryTidy(db, db, fileops.Dirs{}, files, func() { invalidated = true })

	report, err := tidy.Scan(ctx)
	if err != nil {
		t.Fatalf("Scan() error = %v", err)
	}

	byPath := map[string]app.TidyItem{}
	for _, item := range report.Items {
		byPath[item.Path] = item
	}

	assertCat := func(path string, want app.TidyCategory) {
		t.Helper()
		got, ok := byPath[path]
		if !ok {
			t.Fatalf("missing tidy item %q in %+v", path, report.Items)
		}
		if got.Category != want {
			t.Errorf("%q category = %q, want %q", path, got.Category, want)
		}
	}
	assertCat("The Matrix (1999)/The.Matrix.1999.720p.avi", app.TidyDuplicate)
	assertCat("The.Matrix.1999.DVDRip.mp4", app.TidyDuplicate)
	assertCat("Breaking Bad (2008)/Breaking.Bad.S01E01.HDTV.avi", app.TidyDuplicate)
	assertCat("The Matrix (1999)/The.Matrix.1999.sample.mkv", app.TidySample)
	assertCat("The Matrix (1999)/Extras/Making Of.mkv", app.TidyExtra)
	assertCat("Inception.2010.720p.mkv", app.TidyDuplicate)
	assertCat("Inception.2010.1080p.mkv", app.TidyOrphan)
	assertCat("Old Movie (2015)", app.TidyEmptyDir)

	if dup := byPath["The Matrix (1999)/The.Matrix.1999.720p.avi"]; dup.KeptPath != "The Matrix (1999)/The Matrix (1999) Bluray-1080p.mkv" || dup.MediaID != movie.ID {
		t.Errorf("movie duplicate metadata = %+v", dup)
	}
	if _, trackedListed := byPath["The Matrix (1999)/The Matrix (1999) Bluray-1080p.mkv"]; trackedListed {
		t.Error("tracked file must never appear in tidy items")
	}

	// Safety: refusing to delete a held file when MediaFileID is 0.
	badDel, err := tidy.Delete(ctx, app.TidyDeleteRequest{
		Items: []app.TidyDeleteItem{{RootFolderID: root.ID, Path: "The Matrix (1999)/The Matrix (1999) Bluray-1080p.mkv"}},
	})
	if err != nil {
		t.Fatalf("Delete() error = %v", err)
	}
	if len(badDel.Failed) != 1 || badDel.Deleted != 0 {
		t.Errorf("Delete(held) = %+v, want 1 failure and 0 deleted", badDel)
	}

	// Trash deletion for a duplicate & delete for an empty dir.
	del, err := tidy.Delete(ctx, app.TidyDeleteRequest{
		Permanent: false,
		Items: []app.TidyDeleteItem{
			{RootFolderID: root.ID, Path: "The.Matrix.1999.DVDRip.mp4"},
			{RootFolderID: root.ID, Path: "Old Movie (2015)", IsDir: true},
		},
	})
	if err != nil {
		t.Fatalf("Delete() error = %v", err)
	}
	if del.Deleted != 2 || len(del.Failed) != 0 || del.BytesFreed != 1550 || !invalidated {
		t.Errorf("Delete() = %+v, invalidated=%v", del, invalidated)
	}
	if _, err := os.Stat(filepath.Join(rootDir, "The.Matrix.1999.DVDRip.mp4")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("trashed duplicate still exists: %v", err)
	}
	if _, err := os.Stat(filepath.Join(rootDir, "Old Movie (2015)")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("deleted empty dir still exists: %v", err)
	}
}

func TestLibraryTidyDetectsIdenticalQualityAcrossVersions(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	db := openAppTestDB(t)
	rootDir := t.TempDir()

	root, err := db.CreateRootFolder(ctx, core.RootFolder{Path: rootDir, DefaultFor: []core.MediaKind{core.MediaKindMovie}})
	if err != nil {
		t.Fatal(err)
	}

	movie, err := core.NewMedia(core.TitleMetadata{
		Kind: core.MediaKindMovie, TMDBID: 550, Title: "Fight Club",
		ReleaseDate: time.Date(1999, 10, 15, 0, 0, 0, 0, time.UTC),
	}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	movie.Versions = []core.Version{
		{Name: "Default", RootFolderID: root.ID},
		{Name: "Copy", RootFolderID: root.ID},
	}
	movie, err = db.CreateMedia(ctx, movie)
	if err != nil {
		t.Fatal(err)
	}

	for _, pair := range []struct {
		vIdx int
		path string
		size int64
	}{
		{0, "Fight Club (1999) Bluray-1080p.mkv", 10000},
		{1, "Fight Club (1999) Copy Bluray-1080p.mkv", 8000},
	} {
		full := filepath.Join(rootDir, pair.path)
		if err := os.WriteFile(full, make([]byte, pair.size), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := db.SaveMediaFile(ctx, core.MediaFile{
			MediaID: movie.ID, UnitID: movie.Units[0].ID, VersionID: movie.Versions[pair.vIdx].ID,
			RootFolderID: root.ID, Path: pair.path, Size: pair.size, Quality: core.QualityBluray1080p, ImportedAt: time.Now(),
		}); err != nil {
			t.Fatal(err)
		}
	}

	tidy := app.NewLibraryTidy(db, db, fileops.Dirs{}, fileops.New(db, time.Now), nil)
	report, err := tidy.Scan(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Items) != 1 || report.Items[0].Category != app.TidyIdenticalVersion || report.Items[0].MediaFileID == 0 {
		t.Fatalf("Scan() = %+v, want 1 identical_quality item with MediaFileID", report.Items)
	}

	del, err := tidy.Delete(ctx, app.TidyDeleteRequest{
		Permanent: true,
		Items:     []app.TidyDeleteItem{{RootFolderID: root.ID, Path: report.Items[0].Path, MediaFileID: report.Items[0].MediaFileID}},
	})
	if err != nil || del.Deleted != 1 {
		t.Fatalf("Delete(identical_quality) = %+v, %v", del, err)
	}
	updated, err := db.Media(ctx, movie.ID)
	if err != nil || len(updated.Files) != 1 {
		t.Fatalf("media files after delete = %d, err=%v; want 1", len(updated.Files), err)
	}
}
