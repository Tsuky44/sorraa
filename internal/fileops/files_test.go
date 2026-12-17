package fileops_test

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
	"github.com/Tsuky44/sorraa/internal/fileops"
)

// journal keeps the operations in memory, with how each ended: "planned",
// "done", or its failure.
type journal struct {
	operations []core.FileOperation
	ends       map[int64]string
}

func (j *journal) PlanFileOperation(_ context.Context, operation core.FileOperation, _ time.Time) (int64, error) {
	if j.ends == nil {
		j.ends = map[int64]string{}
	}
	operation.ID = int64(len(j.operations) + 1)
	j.operations = append(j.operations, operation)
	j.ends[operation.ID] = "planned"

	return operation.ID, nil
}

func (j *journal) CloseFileOperation(_ context.Context, id int64, failure string, _ time.Time) error {
	if failure == "" {
		failure = "done"
	}
	j.ends[id] = failure

	return nil
}

func (j *journal) PlannedFileOperations(context.Context) ([]core.FileOperation, error) {
	var planned []core.FileOperation
	for _, operation := range j.operations {
		if j.ends[operation.ID] == "planned" {
			planned = append(planned, operation)
		}
	}

	return planned, nil
}

// kinds lists what the journal holds, as "kind: end".
func (j *journal) kinds() []string {
	out := []string{}
	for _, operation := range j.operations {
		out = append(out, string(operation.Kind)+": "+j.ends[operation.ID])
	}

	return out
}

func write(t *testing.T, path, content string) {
	t.Helper()

	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	return string(data)
}

func newFiles(t *testing.T) (*fileops.Files, *journal, string, string) {
	t.Helper()

	downloads, library := filepath.Join(t.TempDir(), "downloads"), filepath.Join(t.TempDir(), "library")
	if err := os.MkdirAll(library, 0o750); err != nil {
		t.Fatal(err)
	}
	j := &journal{}
	now := func() time.Time { return time.Date(2026, 10, 9, 12, 0, 0, 0, time.UTC) }

	return fileops.New(j, now), j, downloads, library
}

func TestPlaceBringsAFileInEachWay(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	for _, mode := range []core.ImportMode{core.ImportHardlink, core.ImportCopy, core.ImportMove} {
		t.Run(string(mode), func(t *testing.T) {
			t.Parallel()
			files, j, downloads, library := newFiles(t)
			source := filepath.Join(downloads, "release", "film.mkv")
			write(t, source, "the film")

			kind, err := files.Place(ctx, mode, source, library, "The Matrix (1999)/The Matrix (1999).mkv", nil)
			if err != nil {
				t.Fatalf("Place() error = %v", err)
			}
			destination := filepath.Join(library, "The Matrix (1999)", "The Matrix (1999).mkv")
			if got := read(t, destination); got != "the film" {
				t.Errorf("the library holds %q, want the film", got)
			}

			_, sourceErr := os.Stat(source)
			switch mode {
			case core.ImportMove:
				if kind != core.FileOperationMove || !errors.Is(sourceErr, fs.ErrNotExist) {
					t.Errorf("a move was done as %q and left the source (%v)", kind, sourceErr)
				}
			case core.ImportCopy:
				if kind != core.FileOperationCopy || sourceErr != nil {
					t.Errorf("a copy was done as %q, source: %v", kind, sourceErr)
				}
			case core.ImportHardlink:
				// A link where the volume allows it, a copy otherwise:
				// either way the download is whole.
				if sourceErr != nil || (kind != core.FileOperationLink && kind != core.FileOperationCopy) {
					t.Errorf("a hard link was done as %q, source: %v", kind, sourceErr)
				}
			}
			if got := j.kinds(); len(got) != 1 || got[0] != string(kindWanted(mode))+": done" {
				t.Errorf("journal = %v, want the one operation, done", got)
			}

			// Doing it again changes nothing and is no new operation.
			if _, err := files.Place(ctx, mode, source, library, "The Matrix (1999)/The Matrix (1999).mkv", nil); err != nil {
				t.Errorf("Place() again error = %v, want it done already", err)
			}
			if len(j.operations) != 1 {
				t.Errorf("journal holds %d operations after doing it again, want 1", len(j.operations))
			}
			if entries, _ := os.ReadDir(filepath.Dir(destination)); len(entries) != 1 {
				t.Errorf("the folder holds %d files, want the one: nothing half-written is left", len(entries))
			}
		})
	}
}

func kindWanted(mode core.ImportMode) core.FileOperationKind {
	switch mode {
	case core.ImportHardlink:
		return core.FileOperationLink
	case core.ImportMove:
		return core.FileOperationMove
	default:
		return core.FileOperationCopy
	}
}

func TestPlaceNeverOverwritesNorLeavesItsRoot(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	files, j, downloads, library := newFiles(t)
	source := filepath.Join(downloads, "film.mkv")
	write(t, source, "the new film")
	write(t, filepath.Join(library, "Film", "Film.mkv"), "another")

	if _, err := files.Place(ctx, core.ImportCopy, source, library, "Film/Film.mkv", nil); !errors.Is(err, fileops.ErrDestinationExists) {
		t.Errorf("Place() over another file error = %v, want %v", err, fileops.ErrDestinationExists)
	}
	if got := read(t, filepath.Join(library, "Film", "Film.mkv")); got != "another" {
		t.Errorf("the file in place now holds %q, want it untouched", got)
	}

	for _, relative := range []string{"../outside.mkv", "Film/../../outside.mkv", "", "/etc/passwd", `C:\Windows\x.mkv`} {
		if _, err := files.Place(ctx, core.ImportCopy, source, library, relative, nil); !errors.Is(err, fileops.ErrOutsideRoot) {
			t.Errorf("Place(%q) error = %v, want %v", relative, err, fileops.ErrOutsideRoot)
		}
	}
	if _, err := files.Place(ctx, core.ImportCopy, source, "relative/root", "x.mkv", nil); !errors.Is(err, fileops.ErrOutsideRoot) {
		t.Errorf("Place() into a relative root error = %v, want %v", err, fileops.ErrOutsideRoot)
	}
	if len(j.operations) != 0 {
		t.Errorf("journal = %v, want nothing: nothing was attempted", j.kinds())
	}

	// A source that is not there fails, and the journal says so.
	if _, err := files.Place(ctx, core.ImportCopy, filepath.Join(downloads, "missing.mkv"), library, "Other/Other.mkv", nil); err == nil {
		t.Error("Place() of a missing source succeeded")
	}
	if got := j.kinds(); len(got) != 1 || got[0] == "copy: done" || got[0] == "copy: planned" {
		t.Errorf("journal = %v, want the failed copy with its reason", got)
	}
	if _, err := os.Stat(filepath.Join(library, "Other", "Other.mkv"+".sorraa-partial")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a half-written file is left behind: %v", err)
	}
}

func TestACancelledCopyLeavesNothing(t *testing.T) {
	t.Parallel()
	files, _, downloads, library := newFiles(t)
	source := filepath.Join(downloads, "film.mkv")
	write(t, source, "the film")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if _, err := files.Place(ctx, core.ImportCopy, source, library, "Film/Film.mkv", nil); !errors.Is(err, context.Canceled) {
		t.Errorf("Place() cancelled error = %v, want %v", err, context.Canceled)
	}
	if entries, _ := os.ReadDir(filepath.Join(library, "Film")); len(entries) != 0 {
		t.Errorf("the folder holds %d files after a cancelled copy, want none", len(entries))
	}
}

func TestTrashKeepsReplacedFiles(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	files, j, _, library := newFiles(t)
	write(t, filepath.Join(library, "Film", "Film.mkv"), "first")

	trashed, err := files.Trash(ctx, library, "Film/Film.mkv")
	if err != nil || trashed != ".sorraa-trash/2026-10-09/Film.mkv" {
		t.Fatalf("Trash() = %q, %v; want the file in the trash of the day", trashed, err)
	}
	if got := read(t, filepath.Join(library, filepath.FromSlash(trashed))); got != "first" {
		t.Errorf("the trash holds %q, want the file", got)
	}
	if _, err := os.Stat(filepath.Join(library, "Film", "Film.mkv")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the file is still in the library: %v", err)
	}

	// The same name again the same day: both are kept.
	write(t, filepath.Join(library, "Film", "Film.mkv"), "second")
	again, err := files.Trash(ctx, library, "Film/Film.mkv")
	if err != nil || again != ".sorraa-trash/2026-10-09/1-Film.mkv" || read(t, filepath.Join(library, filepath.FromSlash(trashed))) != "first" {
		t.Errorf("Trash() again = %q, %v; want a place of its own, the first file kept", again, err)
	}

	if none, err := files.Trash(ctx, library, "Film/Film.mkv"); err != nil || none != "" {
		t.Errorf("Trash() of a file that is gone = %q, %v; want nothing to do", none, err)
	}
	if _, err := files.Trash(ctx, library, "../Film.mkv"); !errors.Is(err, fileops.ErrOutsideRoot) {
		t.Errorf("Trash() outside the root error = %v, want %v", err, fileops.ErrOutsideRoot)
	}
	if got, want := j.kinds(), []string{"trash: done", "trash: done"}; !reflect.DeepEqual(got, want) {
		t.Errorf("journal = %v, want %v", got, want)
	}
}

func TestRecoverSettlesWhatAStopInterrupted(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	files, j, downloads, library := newFiles(t)

	// A copy the service was stopped in the middle of: planned, and half
	// of it on disk.
	destination := filepath.Join(library, "Film", "Film.mkv")
	if _, err := j.PlanFileOperation(ctx, core.FileOperation{Kind: core.FileOperationCopy, Source: filepath.Join(downloads, "film.mkv"), Destination: destination}, time.Time{}); err != nil {
		t.Fatal(err)
	}
	write(t, destination+".sorraa-partial", "half of the fi")

	if err := files.Recover(ctx); err != nil {
		t.Fatalf("Recover() error = %v", err)
	}
	if _, err := os.Stat(destination + ".sorraa-partial"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the half-written file is still there: %v", err)
	}
	if got := j.kinds(); len(got) != 1 || got[0] == "copy: planned" || got[0] == "copy: done" {
		t.Errorf("journal = %v, want the copy closed as failed", got)
	}
	if err := files.Recover(ctx); err != nil {
		t.Errorf("Recover() with nothing to settle error = %v", err)
	}
}

func TestList(t *testing.T) {
	t.Parallel()
	files, _, downloads, _ := newFiles(t)
	write(t, filepath.Join(downloads, "Release", "film.mkv"), "12345")
	write(t, filepath.Join(downloads, "Release", "Subs", "fr.srt"), "1")

	release := filepath.Join(downloads, "Release")
	got, err := files.List(release)
	want := []core.DownloadedFile{
		{Path: "Subs/fr.srt", Source: filepath.Join(release, "Subs", "fr.srt"), Size: 1},
		{Path: "film.mkv", Source: filepath.Join(release, "film.mkv"), Size: 5},
	}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("List(folder) = %+v, %v; want %+v", got, err, want)
	}
	one, err := files.List(filepath.Join(release, "film.mkv"))
	if err != nil || !reflect.DeepEqual(one, []core.DownloadedFile{{Path: "film.mkv", Source: filepath.Join(release, "film.mkv"), Size: 5}}) {
		t.Errorf("List(file) = %+v, %v; want the file itself", one, err)
	}
	if _, err := files.List(filepath.Join(downloads, "nothing")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("List(nothing) error = %v, want %v", err, fs.ErrNotExist)
	}
}

func TestCopyNeedsRoomAndLeavesNothingWhenThereIsNone(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	files, j, downloads, library := newFiles(t)
	files.WithSpaceProbe(func(string) (int64, error) { return 3, nil })
	source := filepath.Join(downloads, "film.mkv")
	write(t, source, "the film")

	_, err := files.Place(ctx, core.ImportCopy, source, library, "Film/Film.mkv", nil)
	if !errors.Is(err, core.ErrNotEnoughSpace) {
		t.Fatalf("Place() error = %v, want ErrNotEnoughSpace", err)
	}
	if _, err := os.Stat(filepath.Join(library, "Film", "Film.mkv")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the destination exists after a copy that had no room: %v", err)
	}
	if got := j.kinds(); len(got) != 1 || got[0] == "copy: done" {
		t.Errorf("journal = %v, want the copy closed as failed", got)
	}
}

func TestAHardLinkNeedsNoRoom(t *testing.T) {
	t.Parallel()
	files, _, downloads, library := newFiles(t)
	files.WithSpaceProbe(func(string) (int64, error) { return 0, nil })
	source := filepath.Join(downloads, "film.mkv")
	write(t, source, "the film")

	kind, err := files.Place(context.Background(), core.ImportHardlink, source, library, "Film/Film.mkv", nil)
	if err != nil {
		// Where the volume cannot link, the copy it falls back to does need room.
		if kind != "" || !errors.Is(err, core.ErrNotEnoughSpace) {
			t.Fatalf("Place() = %q, %v", kind, err)
		}

		return
	}
	if kind != core.FileOperationLink {
		t.Errorf("kind = %q, want a link", kind)
	}
}

func TestFreeAndSameVolumeAnswerForPathsNotCreatedYet(t *testing.T) {
	t.Parallel()
	files, _, downloads, library := newFiles(t)

	free, err := files.Free(filepath.Join(library, "not", "yet", "there"))
	if err != nil || free <= 0 {
		t.Errorf("Free() = %d, %v; want room under an existing ancestor", free, err)
	}
	// Two temporary folders of one test share a volume.
	same, err := files.SameVolume(filepath.Join(downloads, "x", "y"), filepath.Join(library, "z"))
	if err != nil || !same {
		t.Errorf("SameVolume() = %v, %v; want true", same, err)
	}
}

func TestRecoverFinishesWhatOnlyLackedItsEntryInTheJournal(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	files, j, downloads, library := newFiles(t)
	plan := func(kind core.FileOperationKind, source, destination string) {
		t.Helper()
		if _, err := j.PlanFileOperation(ctx, core.FileOperation{Kind: kind, Source: source, Destination: destination}, time.Time{}); err != nil {
			t.Fatal(err)
		}
	}

	// A move that copied the file whole but did not remove the original.
	moveFrom, moveTo := filepath.Join(downloads, "move.mkv"), filepath.Join(library, "move.mkv")
	write(t, moveFrom, "same")
	write(t, moveTo, "same")
	plan(core.FileOperationMove, moveFrom, moveTo)
	// A copy that was renamed whole.
	copyFrom, copyTo := filepath.Join(downloads, "copy.mkv"), filepath.Join(library, "copy.mkv")
	write(t, copyFrom, "same")
	write(t, copyTo, "same")
	plan(core.FileOperationCopy, copyFrom, copyTo)
	// A trash that went through.
	trashFrom, trashTo := filepath.Join(library, "old.mkv"), filepath.Join(library, ".sorraa-trash", "old.mkv")
	write(t, trashTo, "old")
	plan(core.FileOperationTrash, trashFrom, trashTo)
	// A copy whose destination is another file: it did not happen.
	otherFrom, otherTo := filepath.Join(downloads, "other.mkv"), filepath.Join(library, "other.mkv")
	write(t, otherFrom, "the new one")
	write(t, otherTo, "an old one!!")
	plan(core.FileOperationCopy, otherFrom, otherTo)

	if err := files.Recover(ctx); err != nil {
		t.Fatalf("Recover() error = %v", err)
	}
	want := []string{"move: done", "copy: done", "trash: done"}
	got := j.kinds()
	if len(got) != 4 || !reflect.DeepEqual(got[:3], want) || got[3] == "copy: done" || got[3] == "copy: planned" {
		t.Errorf("journal = %v, want %v then a copy closed as failed", got, want)
	}
	if _, err := os.Stat(moveFrom); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the original of the finished move is still there: %v", err)
	}
	if read(t, moveTo) != "same" || read(t, otherFrom) != "the new one" {
		t.Error("recovery touched a file it had no reason to")
	}
}

func TestRestoreBringsATrashedFileBack(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	files, _, _, library := newFiles(t)
	write(t, filepath.Join(library, "Film", "Film.mkv"), "old")

	trashed, err := files.Trash(ctx, library, "Film/Film.mkv")
	if err != nil {
		t.Fatal(err)
	}
	if err := files.Restore(ctx, library, trashed, "Film/Film.mkv"); err != nil {
		t.Fatalf("Restore() = %v", err)
	}
	if got := read(t, filepath.Join(library, "Film", "Film.mkv")); got != "old" {
		t.Errorf("the library holds %q, want the old file back", got)
	}

	// Never over another file.
	other, err := files.Trash(ctx, library, "Film/Film.mkv")
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(library, "Film", "Film.mkv"), "new")
	if err := files.Restore(ctx, library, other, "Film/Film.mkv"); !errors.Is(err, fileops.ErrDestinationExists) {
		t.Errorf("Restore() over a file = %v, want %v", err, fileops.ErrDestinationExists)
	}
	if err := files.Restore(ctx, library, "../x", "Film/Film.mkv"); !errors.Is(err, fileops.ErrOutsideRoot) {
		t.Errorf("Restore() from outside the root = %v, want %v", err, fileops.ErrOutsideRoot)
	}
}

func TestRenameGivesAFileAnotherNameWithoutOverwriting(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	files, _, _, library := newFiles(t)
	write(t, filepath.Join(library, "Show", "S01E01 - Episode 1.mkv"), "episode")

	if err := files.Rename(ctx, library, "Show/S01E01 - Episode 1.mkv", "Show/S01E01 - Pilot.mkv"); err != nil {
		t.Fatalf("Rename() = %v", err)
	}
	if got := read(t, filepath.Join(library, "Show", "S01E01 - Pilot.mkv")); got != "episode" {
		t.Errorf("the library holds %q under the new name, want the episode", got)
	}

	write(t, filepath.Join(library, "Show", "other.mkv"), "other")
	if err := files.Rename(ctx, library, "Show/other.mkv", "Show/S01E01 - Pilot.mkv"); !errors.Is(err, fileops.ErrDestinationExists) {
		t.Errorf("Rename() over a file = %v, want %v", err, fileops.ErrDestinationExists)
	}

	// Case-only rename on file and parent folder (matters on case-insensitive OSes like Windows).
	write(t, filepath.Join(library, "the matrix (1999)", "the matrix.mkv"), "neo")
	if err := files.Rename(ctx, library, "the matrix (1999)/the matrix.mkv", "The Matrix (1999)/The Matrix.mkv"); err != nil {
		t.Fatalf("case-only Rename() = %v", err)
	}
	if got := read(t, filepath.Join(library, "The Matrix (1999)", "The Matrix.mkv")); got != "neo" {
		t.Errorf("case-only Rename() holds %q, want %q", got, "neo")
	}
}

// noRoom is what renaming a file answers on a disk that is full: even the
// folder of the trash cannot be made there.
func noRoom(from, to string) error {
	return &os.LinkError{Op: "rename", Old: from, New: to, Err: syscall.ENOSPC}
}

func TestTrashCopiesAFileWhoseDiskIsFull(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	files, j, _, library := newFiles(t)
	files.WithRename(noRoom)
	write(t, filepath.Join(library, "Film", "Film.mkv"), "the old one")

	// A root folder spread over several disks: the one the file is on is
	// full, another has room. The file is copied to the trash, then goes.
	trashed, err := files.Trash(ctx, library, "Film/Film.mkv")
	if err != nil || trashed != ".sorraa-trash/2026-10-09/Film.mkv" {
		t.Fatalf("Trash() = %q, %v; want the file in the trash of the day", trashed, err)
	}
	if got := read(t, filepath.Join(library, filepath.FromSlash(trashed))); got != "the old one" {
		t.Errorf("the trash holds %q, want the file", got)
	}
	if _, err := os.Stat(filepath.Join(library, "Film", "Film.mkv")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the file is still in the library: %v", err)
	}
	if got := j.kinds(); !reflect.DeepEqual(got, []string{"trash: done"}) {
		t.Errorf("journal = %v, want one trash, done", got)
	}

	// No disk has room for it: the file stays where it is, and the error
	// says room is what lacks.
	write(t, filepath.Join(library, "Film", "Other.mkv"), "another")
	files.WithSpaceProbe(func(string) (int64, error) { return 3, nil })
	if _, err := files.Trash(ctx, library, "Film/Other.mkv"); !errors.Is(err, core.ErrNotEnoughSpace) {
		t.Fatalf("Trash() with no room anywhere error = %v, want %v", err, core.ErrNotEnoughSpace)
	}
	if got := read(t, filepath.Join(library, "Film", "Other.mkv")); got != "another" {
		t.Errorf("the library holds %q, want the file left where it is", got)
	}
	if entries, _ := os.ReadDir(filepath.Join(library, ".sorraa-trash", "2026-10-09")); len(entries) != 1 {
		t.Errorf("the trash holds %d files, want the first one only", len(entries))
	}
}

func TestATrashThatCopiesSaysHowFarTheCopyHasCome(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	files, _, _, library := newFiles(t)
	write(t, filepath.Join(library, "Film", "Moved.mkv"), "moved")
	write(t, filepath.Join(library, "Film", "Copied.mkv"), "the copied one")

	var told []core.CopyProgress
	watch := func(progress core.CopyProgress) { told = append(told, progress) }

	// A disk with room: the file is moved, nothing is told.
	if _, err := files.TrashWatched(ctx, library, "Film/Moved.mkv", watch); err != nil {
		t.Fatalf("TrashWatched() = %v", err)
	}
	if len(told) != 0 {
		t.Errorf("a file moved told %v, want nothing", told)
	}

	// A full disk: the copy says what it wrote out of the whole file.
	files.WithRename(noRoom)
	if _, err := files.TrashWatched(ctx, library, "Film/Copied.mkv", watch); err != nil {
		t.Fatalf("TrashWatched() on a full disk = %v", err)
	}
	if len(told) < 2 || told[0] != (core.CopyProgress{Size: 14}) {
		t.Fatalf("told %v, want the copy to begin at 0 out of 14 bytes", told)
	}
	if last := told[len(told)-1]; last != (core.CopyProgress{Written: 14, Size: 14, Flushing: true}) {
		t.Errorf("last told %+v, want all 14 bytes written and flushed", last)
	}
}

func TestRecoverFinishesATrashThatCopiedItsFile(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	files, j, _, library := newFiles(t)

	// The copy to the trash was whole, the original not removed yet.
	from, to := filepath.Join(library, "old.mkv"), filepath.Join(library, ".sorraa-trash", "2026-10-09", "old.mkv")
	write(t, from, "old")
	write(t, to, "old")
	if _, err := j.PlanFileOperation(ctx, core.FileOperation{Kind: core.FileOperationTrash, Source: from, Destination: to}, time.Time{}); err != nil {
		t.Fatal(err)
	}

	if err := files.Recover(ctx); err != nil {
		t.Fatalf("Recover() error = %v", err)
	}
	if got := j.kinds(); !reflect.DeepEqual(got, []string{"trash: done"}) {
		t.Errorf("journal = %v, want the trash closed as done", got)
	}
	if _, err := os.Stat(from); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the original of the finished trash is still there: %v", err)
	}
	if got := read(t, to); got != "old" {
		t.Errorf("the trash holds %q, want the file", got)
	}
}

func TestACopySaysHowFarItHasCome(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	const size = 9 << 20
	content := strings.Repeat("x", size)

	// told checks what a watch was told: from nothing to the whole file, then
	// its flush, never backwards.
	told := func(t *testing.T, all []core.CopyProgress) {
		t.Helper()
		if len(all) < 3 || all[0].Written != 0 {
			t.Fatalf("told %d times, first %+v; want a start at nothing, then the bytes as they are written", len(all), all[:min(len(all), 1)])
		}
		for i := 1; i < len(all); i++ {
			if all[i].Written < all[i-1].Written {
				t.Errorf("went back from %d to %d", all[i-1].Written, all[i].Written)
			}
		}
		if last := all[len(all)-1]; last.Written != size || !last.Flushing {
			t.Errorf("told last %+v, want the whole file being flushed", last)
		}
	}

	t.Run("of a file of this machine", func(t *testing.T) {
		t.Parallel()
		files, _, downloads, library := newFiles(t)
		source := filepath.Join(downloads, "film.mkv")
		write(t, source, content)
		var all []core.CopyProgress
		watch := func(p core.CopyProgress) { all = append(all, p) }
		if _, err := files.Place(ctx, core.ImportCopy, source, library, "Film/Film.mkv", watch); err != nil {
			t.Fatal(err)
		}
		told(t, all)

		// A hard link writes nothing: nothing is told.
		all = nil
		if _, err := files.Place(ctx, core.ImportHardlink, source, library, "Film/Link.mkv", watch); err != nil || len(all) != 0 {
			t.Errorf("a hard link told %v, %v; want nothing", all, err)
		}
	})
	for name, share := range map[string]core.RemoteFS{
		"of a remote file":         &memoryShare{files: map[string]string{"/seedbox/a.mkv": content}},
		"of a remote file in bulk": &bulkShare{memoryShare{files: map[string]string{"/seedbox/a.mkv": content}}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			files, _, _, library := newFiles(t)
			var all []core.CopyProgress
			watch := func(p core.CopyProgress) { all = append(all, p) }
			if _, err := files.PlaceFromRemote(ctx, share, core.ImportCopy, "/seedbox/a.mkv", size, library, "Film/a.mkv", watch); err != nil {
				t.Fatal(err)
			}
			told(t, all)
		})
	}
}

func TestRenameFolderMovesAFolderWithAllItHolds(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	files, j, _, library := newFiles(t)
	write(t, filepath.Join(library, "Attack on Titan", "tvshow.nfo"), "nfo")
	write(t, filepath.Join(library, "Attack on Titan", "Season 04", "S04E01.mkv"), "episode")
	write(t, filepath.Join(library, "Attack on Titan", "Season 04", "S04E01.fr.srt"), "subtitles")

	if err := files.RenameFolder(ctx, library, "Attack on Titan", "L'Attaque des Titans (2013)"); err != nil {
		t.Fatalf("RenameFolder() = %v", err)
	}
	for rel, want := range map[string]string{
		"tvshow.nfo": "nfo", "Season 04/S04E01.mkv": "episode", "Season 04/S04E01.fr.srt": "subtitles",
	} {
		if got := read(t, filepath.Join(library, "L'Attaque des Titans (2013)", filepath.FromSlash(rel))); got != want {
			t.Errorf("%s holds %q, want %q", rel, got, want)
		}
	}
	if _, err := os.Stat(filepath.Join(library, "Attack on Titan")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the old folder is still there: %v", err)
	}
	if got := j.kinds(); !reflect.DeepEqual(got, []string{"move: done"}) {
		t.Errorf("journal = %v, want one move done", got)
	}

	// Never into a folder that is there, never out of the root, never a file.
	write(t, filepath.Join(library, "Other", "x.mkv"), "x")
	if err := files.RenameFolder(ctx, library, "Other", "L'Attaque des Titans (2013)"); !errors.Is(err, fileops.ErrDestinationExists) {
		t.Errorf("RenameFolder() onto a folder = %v, want %v", err, fileops.ErrDestinationExists)
	}
	if err := files.RenameFolder(ctx, library, "Other", "../Other"); !errors.Is(err, fileops.ErrOutsideRoot) {
		t.Errorf("RenameFolder() out of the root = %v, want %v", err, fileops.ErrOutsideRoot)
	}
	if err := files.RenameFolder(ctx, library, "Other/x.mkv", "Other/y"); err == nil {
		t.Error("RenameFolder() of a file = nil, want an error")
	}
	if got := read(t, filepath.Join(library, "Other", "x.mkv")); got != "x" {
		t.Errorf("a refused rename touched the folder: %q", got)
	}

	// Under other letter case only (matters on case-insensitive OSes like Windows).
	write(t, filepath.Join(library, "the office", "S01E01.mkv"), "dunder")
	if err := files.RenameFolder(ctx, library, "the office", "The Office"); err != nil {
		t.Fatalf("case-only RenameFolder() = %v", err)
	}
	entries, err := os.ReadDir(library)
	if err != nil {
		t.Fatal(err)
	}
	names := []string{}
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	if !slices.Contains(names, "The Office") || slices.Contains(names, "the office") {
		t.Errorf("the library holds %v, want the folder named The Office", names)
	}
}

func TestRecoverDoesNotTakeAFolderThereForAFolderMoved(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	files, j, _, library := newFiles(t)
	// A folder rename the service was stopped before: both folders are
	// there, the new one made since by something else.
	from, to := filepath.Join(library, "Show"), filepath.Join(library, "Show (2010)")
	write(t, filepath.Join(from, "S01E01.mkv"), "episode")
	write(t, filepath.Join(to, "S01E02.mkv"), "other")
	if _, err := j.PlanFileOperation(ctx, core.FileOperation{Kind: core.FileOperationMove, Source: from, Destination: to}, time.Time{}); err != nil {
		t.Fatal(err)
	}

	if err := files.Recover(ctx); err != nil {
		t.Fatalf("Recover() error = %v", err)
	}
	if got := j.kinds(); len(got) != 1 || got[0] == "move: done" || got[0] == "move: planned" {
		t.Errorf("journal = %v, want the move closed as failed", got)
	}
	if read(t, filepath.Join(from, "S01E01.mkv")) != "episode" || read(t, filepath.Join(to, "S01E02.mkv")) != "other" {
		t.Error("recovery touched a folder it had no reason to")
	}
}
