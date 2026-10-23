package fileops_test

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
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

			kind, err := files.Place(ctx, mode, source, library, "The Matrix (1999)/The Matrix (1999).mkv")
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
			if _, err := files.Place(ctx, mode, source, library, "The Matrix (1999)/The Matrix (1999).mkv"); err != nil {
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

	if _, err := files.Place(ctx, core.ImportCopy, source, library, "Film/Film.mkv"); !errors.Is(err, fileops.ErrDestinationExists) {
		t.Errorf("Place() over another file error = %v, want %v", err, fileops.ErrDestinationExists)
	}
	if got := read(t, filepath.Join(library, "Film", "Film.mkv")); got != "another" {
		t.Errorf("the file in place now holds %q, want it untouched", got)
	}

	for _, relative := range []string{"../outside.mkv", "Film/../../outside.mkv", "", "/etc/passwd", `C:\Windows\x.mkv`} {
		if _, err := files.Place(ctx, core.ImportCopy, source, library, relative); !errors.Is(err, fileops.ErrOutsideRoot) {
			t.Errorf("Place(%q) error = %v, want %v", relative, err, fileops.ErrOutsideRoot)
		}
	}
	if _, err := files.Place(ctx, core.ImportCopy, source, "relative/root", "x.mkv"); !errors.Is(err, fileops.ErrOutsideRoot) {
		t.Errorf("Place() into a relative root error = %v, want %v", err, fileops.ErrOutsideRoot)
	}
	if len(j.operations) != 0 {
		t.Errorf("journal = %v, want nothing: nothing was attempted", j.kinds())
	}

	// A source that is not there fails, and the journal says so.
	if _, err := files.Place(ctx, core.ImportCopy, filepath.Join(downloads, "missing.mkv"), library, "Other/Other.mkv"); err == nil {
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

	if _, err := files.Place(ctx, core.ImportCopy, source, library, "Film/Film.mkv"); !errors.Is(err, context.Canceled) {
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
