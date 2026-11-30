package app_test

import (
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
	"github.com/Tsuky44/sorraa/internal/fileops"
)

const matrixPath = "The Matrix (1999) Bluray-1080p.mkv"

// heldMatrix is a library that holds the film in Bluray 1080p, imported
// from a first release.
func heldMatrix(t *testing.T, f importFixture) core.Media {
	t.Helper()

	film := f.media(t, core.TitleMetadata{Kind: core.MediaKindMovie, TMDBID: 603, Title: "The Matrix", ReleaseDate: time.Date(1999, 3, 31, 0, 0, 0, 0, time.UTC)})
	const release = "The.Matrix.1999.1080p.BluRay.x264-GRP"
	f.download(t, release+"/matrix.mkv", 5000)
	if result, err := f.importer.Import(context.Background(), f.completed(t, film, film.Units[0].ID, release, "/remote/"+release).ID); err != nil || result.Grab.Status != core.GrabImported {
		t.Fatalf("first import = %+v, %v", result, err)
	}

	return film
}

func pauseOf(t *testing.T, f importFixture, film core.Media, unitID int64) *core.UpgradePause {
	t.Helper()

	pauses, err := f.db.UpgradePauses(context.Background(), film.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, pause := range pauses {
		if pause.UnitID == unitID {
			return &pause
		}
	}

	return nil
}

func TestAnUpgradeOfTheSameQualityPausesTheUnit(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newImporter(t)
	film := heldMatrix(t, f)
	if pause := pauseOf(t, f, film, film.Units[0].ID); pause != nil {
		t.Fatalf("a first import paused the unit: %+v", pause)
	}

	// A proper of the same quality: it replaces the file and gains next to
	// nothing.
	const proper = "The.Matrix.1999.PROPER.1080p.BluRay.x264-OTHER"
	f.download(t, proper+"/matrix.mkv", 6000)
	if result, err := f.importer.Import(ctx, f.completed(t, film, film.Units[0].ID, proper, "/remote/"+proper).ID); err != nil || result.Grab.Status != core.GrabImported {
		t.Fatalf("import of the proper = %+v, %v", result, err)
	}
	pause := pauseOf(t, f, film, film.Units[0].ID)
	if pause == nil || pause.Reason != core.PauseMarginalGain || !pause.PausedAt.Equal(f.now) {
		t.Errorf("pause = %+v; want a marginal gain at the time of the import", pause)
	}
}

func TestAnUpgradeOfTheLanguageDoesNotPauseTheUnit(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newImporter(t)
	film := heldMatrix(t, f)

	// The same quality, with several audio tracks: the gain is the language,
	// not a marginal one.
	const multi = "The.Matrix.1999.MULTi.1080p.BluRay.x264-OTHER"
	f.download(t, multi+"/matrix.mkv", 6000)
	if result, err := f.importer.Import(ctx, f.completed(t, film, film.Units[0].ID, multi, "/remote/"+multi).ID); err != nil || result.Grab.Status != core.GrabImported {
		t.Fatalf("import of the multi = %+v, %v", result, err)
	}
	if pause := pauseOf(t, f, film, film.Units[0].ID); pause != nil {
		t.Errorf("a better language paused the unit: %+v", pause)
	}
}

func TestABetterQualityDoesNotPauseTheUnit(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newImporter(t)
	film := heldMatrix(t, f)

	const remux = "The.Matrix.1999.2160p.UHD.BluRay.REMUX.HEVC-GRP"
	f.download(t, remux+"/matrix.mkv", 9000)
	if result, err := f.importer.Import(ctx, f.completed(t, film, film.Units[0].ID, remux, "/remote/"+remux).ID); err != nil || result.Grab.Status != core.GrabImported {
		t.Fatalf("import of the remux = %+v, %v", result, err)
	}
	if pause := pauseOf(t, f, film, film.Units[0].ID); pause != nil {
		t.Errorf("a real upgrade paused the unit: %+v", pause)
	}
}

func TestAnUpgradeThatCannotBeImportedPausesTheUnit(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newImporter(t)
	film := heldMatrix(t, f)

	// The download client points at a folder that is not there.
	const broken = "The.Matrix.1999.2160p.UHD.BluRay.REMUX.HEVC-GRP"
	result, err := f.importer.Import(ctx, f.completed(t, film, film.Units[0].ID, broken, "/remote/"+broken).ID)
	if err != nil || result.Grab.Status != core.GrabImportFailed {
		t.Fatalf("Import() = %+v, %v; want an import that failed", result.Grab, err)
	}
	if pause := pauseOf(t, f, film, film.Units[0].ID); pause == nil || pause.Reason != core.PauseImportFailed {
		t.Errorf("pause = %+v; want the unit to rest after the failed import", pause)
	}
	if !f.inLibrary(matrixPath) {
		t.Error("the held file is gone")
	}
}

func TestAFirstImportThatFailsDoesNotPause(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newImporter(t)
	film := f.media(t, core.TitleMetadata{Kind: core.MediaKindMovie, TMDBID: 604, Title: "The Matrix Reloaded", ReleaseDate: time.Date(2003, 5, 15, 0, 0, 0, 0, time.UTC)})

	const missing = "The.Matrix.Reloaded.2003.1080p.BluRay.x264-GRP"
	if result, err := f.importer.Import(ctx, f.completed(t, film, film.Units[0].ID, missing, "/remote/"+missing).ID); err != nil || result.Grab.Status != core.GrabImportFailed {
		t.Fatalf("Import() = %+v, %v", result.Grab, err)
	}
	if pause := pauseOf(t, f, film, film.Units[0].ID); pause != nil {
		t.Errorf("nothing was held, yet the unit rests: %+v", pause)
	}
}

// shortChanging places files, then cuts them short: what a full disk or a
// flaky share does.
type shortChanging struct{ *fileops.Files }

func (s shortChanging) Place(
	ctx context.Context, mode core.ImportMode, source, root, relative string, watch core.CopyWatch,
) (core.FileOperationKind, error) {
	kind, err := s.Files.Place(ctx, mode, source, root, relative, watch)
	if err != nil {
		return kind, err
	}

	return kind, os.Truncate(filepath.Join(root, filepath.FromSlash(relative)), 1)
}

func TestTheOldFileComesBackWhenTheNewOneDoesNotHold(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newImporter(t)
	film := heldMatrix(t, f)

	now := func() time.Time { return f.now }
	careless := app.NewImporter(f.db, f.db, storedLibrary{f.db}, f.db, f.db, shortChanging{fileops.New(f.db, now)}, now, slog.New(slog.NewTextHandler(io.Discard, nil)))

	// Another release of the very same name and quality, of another size,
	// so that the held file makes room before the new one is placed.
	const again = "The.Matrix.1999.PROPER.1080p.BluRay.x264-OTHER"
	f.download(t, again+"/matrix.mkv", 7000)
	result, err := careless.Import(ctx, f.completed(t, film, film.Units[0].ID, again, "/remote/"+again).ID)
	if err != nil || result.Grab.Status != core.GrabImportFailed {
		t.Fatalf("Import() = %+v, %v; want an import that failed", result.Grab, err)
	}
	if !strings.Contains(result.Grab.Message, "not whole") {
		t.Errorf("the grab says %q, want that the placed file was not whole", result.Grab.Message)
	}

	content, err := os.ReadFile(filepath.Join(f.library, filepath.FromSlash(matrixPath)))
	if err != nil || len(content) != 5000 {
		t.Errorf("the library holds %d bytes at %q (%v); want the old file of 5000 bytes back", len(content), matrixPath, err)
	}
	held, err := storedLibrary{f.db}.Media(ctx, film.ID)
	if err != nil {
		t.Fatal(err)
	}
	if file, found := held.FileOf(film.Units[0].ID, film.Versions[0].ID); !found || file.Size != 5000 {
		t.Errorf("the version holds %+v (%v); want the old file", file, found)
	}
	if pause := pauseOf(t, f, film, film.Units[0].ID); pause == nil || pause.Reason != core.PauseImportFailed {
		t.Errorf("pause = %+v; want the unit to rest", pause)
	}
}
