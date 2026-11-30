package store_test

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/Tsuky44/sorraa/internal/core"
)

// A file recorded has a score that counts its size; one recorded before
// (ADR 0059) is given what its size is worth once.
func TestTheSizeOfAFileIsScoredOnce(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "sorraa.db")
	s := open(t, path)
	ctx := context.Background()

	film, err := s.CreateMedia(ctx, movie(t, 603, "The Matrix"))
	if err != nil {
		t.Fatal(err)
	}
	file, err := s.SaveMediaFile(ctx, core.MediaFile{
		MediaID: film.ID, UnitID: film.Units[0].ID, VersionID: film.Versions[0].ID, RootFolderID: 7,
		Path: "The Matrix (1999).mkv", Size: 7000, Quality: core.QualityBluray1080p, FormatScore: 500,
	})
	if err != nil {
		t.Fatal(err)
	}
	left := func() []core.MediaFile {
		t.Helper()

		files, err := s.MediaFilesSizeNotScored(ctx, 0)
		if err != nil {
			t.Fatal(err)
		}

		return files
	}
	score := func() int {
		t.Helper()

		media, err := s.Media(ctx, film.ID)
		if err != nil {
			t.Fatal(err)
		}

		return media.Files[0].FormatScore
	}
	if files := left(); len(files) != 0 {
		t.Fatalf("a file just recorded is left to score: %+v", files)
	}

	// As a file recorded before the migration is.
	raw, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = raw.Close() }()
	before := func() {
		t.Helper()

		if _, err := raw.ExecContext(ctx, `UPDATE media_files SET size_scored = 0 WHERE id = ?`, file.ID); err != nil {
			t.Fatal(err)
		}
	}
	before()
	if files := left(); len(files) != 1 || files[0].ID != file.ID || files[0].Size != 7000 {
		t.Fatalf("MediaFilesSizeNotScored() = %+v; want the file", files)
	}
	if files, err := s.MediaFilesSizeNotScored(ctx, file.ID); err != nil || len(files) != 0 {
		t.Errorf("MediaFilesSizeNotScored(after the file) = %+v, %v; want none", files, err)
	}

	// Its size is worth 150: added once, whatever is asked again.
	for range 2 {
		if err := s.ScoreMediaFileSize(ctx, file.ID, 150); err != nil {
			t.Fatal(err)
		}
	}
	if got := score(); got != 650 || len(left()) != 0 {
		t.Errorf("score = %d, %d files left; want 650 and none", got, len(left()))
	}

	// A name read again gives a score that counts the size.
	before()
	file.FormatScore = 700
	if err := s.SaveMediaFileReading(ctx, file); err != nil {
		t.Fatal(err)
	}
	if got := score(); got != 700 || len(left()) != 0 {
		t.Errorf("after a reading: score = %d, %d files left; want 700 and none", got, len(left()))
	}

	// So does the file that takes its place.
	before()
	file.FormatScore = 900
	if _, err := s.SaveMediaFile(ctx, file); err != nil {
		t.Fatal(err)
	}
	if got := score(); got != 900 || len(left()) != 0 {
		t.Errorf("after a replacement: score = %d, %d files left; want 900 and none", got, len(left()))
	}
}
