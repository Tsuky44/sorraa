package fileops_test

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
	"github.com/Tsuky44/sorraa/internal/fileops"
)

func TestDeleteFreesTheRoomAndTakesTheFolderLeftWithoutAVideo(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	files, j, _, library := newFiles(t)
	write(t, filepath.Join(library, "Show", "Season 1", "S01E01.mkv"), "one")
	write(t, filepath.Join(library, "Show", "Season 1", "S01E01.nfo"), "nfo")
	write(t, filepath.Join(library, "Show", "Season 2", "S02E01.mkv"), "two")

	if err := files.Delete(ctx, library, "Show/Season 1/S01E01.mkv"); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}
	if _, err := os.Stat(filepath.Join(library, "Show", "Season 1")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the season folder stays with its .nfo: %v", err)
	}
	if got := read(t, filepath.Join(library, "Show", "Season 2", "S02E01.mkv")); got != "two" {
		t.Errorf("the other season holds %q, want it kept", got)
	}
	if _, err := os.Stat(filepath.Join(library, fileops.TrashFolder)); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a removal went to the trash: %v", err)
	}

	if err := files.Delete(ctx, library, "Show/Season 2/S02E01.mkv"); err != nil {
		t.Fatalf("Delete() of the last video error = %v", err)
	}
	if _, err := os.Stat(filepath.Join(library, "Show")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the show folder stays without a video: %v", err)
	}
	if _, err := os.Stat(library); err != nil {
		t.Fatalf("the root folder is gone: %v", err)
	}

	if err := files.Delete(ctx, library, "Show/Season 2/S02E01.mkv"); err != nil {
		t.Errorf("Delete() of a file that is gone error = %v, want nothing to do", err)
	}
	if err := files.Delete(ctx, library, "../Show.mkv"); !errors.Is(err, fileops.ErrOutsideRoot) {
		t.Errorf("Delete() outside the root error = %v, want %v", err, fileops.ErrOutsideRoot)
	}
	if got := j.kinds(); len(got) != 0 {
		t.Errorf("journal = %v, want nothing: an unlink has nothing to recover", got)
	}
}

func TestEmptyTrashKeepsOnlyTheDayUnderWay(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	files, _, _, library := newFiles(t)
	trash := filepath.Join(library, fileops.TrashFolder)
	write(t, filepath.Join(trash, "2026-10-08", "Old.mkv"), "old")
	write(t, filepath.Join(trash, "2026-10-09", "Today.mkv"), "today")
	write(t, filepath.Join(trash, "notes", "kept.txt"), "by hand")

	if held, err := files.TrashContents(ctx, library); err != nil || held != (core.TrashContents{Files: 2, Bytes: 8}) {
		t.Fatalf("TrashContents() = %+v, %v; want the two days, not the folder put there by hand", held, err)
	}

	midnight := time.Date(2026, 10, 9, 0, 0, 0, 0, time.UTC)
	freed, err := files.EmptyTrash(ctx, library, midnight)
	if err != nil || freed != (core.TrashContents{Files: 1, Bytes: 3}) {
		t.Fatalf("EmptyTrash() = %+v, %v; want the day before gone", freed, err)
	}
	if _, err := os.Stat(filepath.Join(trash, "2026-10-08")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the day before stays: %v", err)
	}
	if got := read(t, filepath.Join(trash, "2026-10-09", "Today.mkv")); got != "today" {
		t.Errorf("the day under way holds %q, want it kept for a restore", got)
	}
	if got := read(t, filepath.Join(trash, "notes", "kept.txt")); got != "by hand" {
		t.Errorf("a folder put there by hand holds %q, want it left alone", got)
	}

	if err := os.RemoveAll(filepath.Join(trash, "notes")); err != nil {
		t.Fatal(err)
	}
	// Asked by a person: the day under way goes too.
	if freed, err := files.EmptyTrash(ctx, library, midnight.AddDate(0, 0, 1)); err != nil || freed.Files != 1 {
		t.Fatalf("EmptyTrash() of everything = %+v, %v", freed, err)
	}
	if _, err := os.Stat(trash); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the empty trash folder stays: %v", err)
	}
	if freed, err := files.EmptyTrash(ctx, library, midnight); err != nil || freed.Files != 0 {
		t.Errorf("EmptyTrash() without a trash = %+v, %v; want nothing to do", freed, err)
	}
}

func TestDeleteDirRefusesFoldersHoldingVideos(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	files, _, _, library := newFiles(t)
	write(t, filepath.Join(library, "EmptySidecars", "movie.nfo"), "nfo")
	write(t, filepath.Join(library, "HasVideo", "film.mkv"), "video")

	if err := files.DeleteDir(ctx, library, "EmptySidecars"); err != nil {
		t.Fatalf("DeleteDir(EmptySidecars) error = %v", err)
	}
	if _, err := os.Stat(filepath.Join(library, "EmptySidecars")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("EmptySidecars still exists: %v", err)
	}
	if err := files.DeleteDir(ctx, library, "HasVideo"); err == nil {
		t.Error("DeleteDir(HasVideo) error = nil, want refusal when a video is inside")
	}
	if err := files.DeleteDir(ctx, library, "."); err == nil {
		t.Error("DeleteDir(.) error = nil, want refusal on root")
	}
}

func TestPruneEmptyDirsLeavesNonEmptyOnesAlone(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	files, _, _, library := newFiles(t)
	if err := os.MkdirAll(filepath.Join(library, "Old", "Season 01"), 0o750); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(library, "Keep", "note.txt"), "hi")
	if err := os.MkdirAll(filepath.Join(library, "Keep", "EmptySub"), 0o750); err != nil {
		t.Fatal(err)
	}

	if err := files.PruneEmptyDirs(ctx, library, "Old/Season 01/ep.mkv"); err != nil {
		t.Fatalf("PruneEmptyDirs(Old) error = %v", err)
	}
	if _, err := os.Stat(filepath.Join(library, "Old")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Old still exists: %v", err)
	}

	if err := files.PruneEmptyDirs(ctx, library, "Keep/EmptySub/ep.mkv"); err != nil {
		t.Fatalf("PruneEmptyDirs(Keep) error = %v", err)
	}
	if _, err := os.Stat(filepath.Join(library, "Keep", "EmptySub")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Keep/EmptySub still exists: %v", err)
	}
	if _, err := os.Stat(filepath.Join(library, "Keep", "note.txt")); err != nil {
		t.Errorf("Keep/note.txt was removed: %v", err)
	}
}
