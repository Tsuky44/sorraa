package app_test

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
	"github.com/Tsuky44/sorraa/internal/fileops"
)

// fullDisk is the files of the library while the file named cannot go to
// the trash: its disk is full and no other disk of the root folder has room
// for it.
type fullDisk struct {
	*fileops.Files
	stuck *string
}

func (d fullDisk) Trash(ctx context.Context, root, relative string) (string, error) {
	if relative == *d.stuck {
		return "", fmt.Errorf("trash %s: %w: no space left on device", relative, core.ErrNotEnoughSpace)
	}

	return d.Files.Trash(ctx, root, relative)
}

func TestAnUpgradeWhoseReplacedFileCannotLeaveChangesNothing(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newImporter(t)
	film := f.media(t, core.TitleMetadata{Kind: core.MediaKindMovie, TMDBID: 603, Title: "The Matrix", ReleaseDate: time.Date(1999, 3, 31, 0, 0, 0, 0, time.UTC)})

	const release = "The.Matrix.1999.1080p.BluRay.x264-GRP"
	f.download(t, release+".mkv", 5000)
	if _, err := f.importer.Import(ctx, f.completed(t, film, film.Units[0].ID, release, "/remote/"+release+".mkv").ID); err != nil {
		t.Fatalf("Import() error = %v", err)
	}
	const first, second = "The Matrix (1999) Bluray-1080p.mkv", "The Matrix (1999) Remux-2160p.mkv"

	stuck := first
	now := func() time.Time { return f.now }
	importer := app.NewImporter(
		f.db, f.db, storedLibrary{f.db}, f.db, f.db, fullDisk{Files: fileops.New(f.db, now), stuck: &stuck}, now,
		slog.New(slog.NewTextHandler(io.Discard, nil)),
	)

	const upgrade = "The.Matrix.1999.2160p.UHD.BluRay.REMUX.HEVC-GRP"
	f.download(t, upgrade+".mkv", 9000)
	better := f.completed(t, film, film.Units[0].ID, upgrade, "/remote/"+upgrade+".mkv")

	// The disk of the file held is full: the import says so, once, and the
	// library is as it was.
	result, err := importer.Import(ctx, better.ID)
	if err != nil {
		t.Fatalf("Import(upgrade) error = %v; want an outcome, not a breakage tried again", err)
	}
	if result.Grab.Status != core.GrabImportFailed || result.Grab.ImportFailure != core.ImportNoRoom || len(result.Imported) != 0 {
		t.Fatalf("Import(upgrade) = %s (%s), %d files; want import_failed for no room, nothing imported",
			result.Grab.Status, result.Grab.ImportFailure, len(result.Imported))
	}
	if !strings.Contains(result.Grab.Message, first) || !strings.Contains(result.Grab.Message, "trash") {
		t.Errorf("the grab says %q; want the file that cannot go to the trash named", result.Grab.Message)
	}
	if !f.inLibrary(first) || f.inLibrary(second) {
		t.Errorf("after the failure: old file in place %v, new file in the library %v; want true, false", f.inLibrary(first), f.inLibrary(second))
	}
	held, err := f.db.Media(ctx, film.ID)
	if err != nil || len(held.Files) != 1 || held.Files[0].Path != first || held.Files[0].Quality != core.QualityBluray1080p {
		t.Fatalf("the version holds %+v, %v; want the Bluray it held", held.Files, err)
	}

	// Room was made: the import relaunched replaces the Bluray, and says it
	// replaced the Bluray.
	stuck = ""
	result, err = importer.Import(ctx, better.ID)
	if err != nil {
		t.Fatalf("Import(upgrade) again error = %v", err)
	}
	if result.Grab.Status != core.GrabImported || len(result.Imported) != 1 {
		t.Fatalf("Import(upgrade) again = %s, %d files; want imported, one file", result.Grab.Status, len(result.Imported))
	}
	imported := result.Imported[0]
	if imported.Path != second || imported.Replaced != ".sorraa-trash/2026-10-09/"+first ||
		imported.Previous == nil || imported.Previous.Quality != core.QualityBluray1080p {
		t.Errorf("Import(upgrade) again = %+v; want the remux in place of the Bluray, gone to the trash", imported)
	}
	if !f.inLibrary(second) || f.inLibrary(first) || !f.inLibrary(imported.Replaced) {
		t.Errorf("after the upgrade: new file %v, old file in place %v, old file in the trash %v; want true, false, true",
			f.inLibrary(second), f.inLibrary(first), f.inLibrary(imported.Replaced))
	}
}
