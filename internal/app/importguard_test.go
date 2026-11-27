package app_test

import (
	"context"
	"strings"
	"testing"

	"github.com/Tsuky44/sorraa/internal/core"
)

// An import does not put a lesser file in the place of the one the version
// holds (ADR 0057): a grab that kept no choice, or whose choice was made
// against another file, is compared again; one taken by hand is not.
func TestAnImportKeepsTheBetterFile(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newImporter(t)
	film := heldMatrix(t, f)
	unit, version := film.Units[0].ID, film.Versions[0].ID
	const bluray = "The Matrix (1999) Bluray-1080p.mkv"
	holds := func(want string, quality core.Quality) {
		t.Helper()
		media, err := storedLibrary{f.db}.Media(ctx, film.ID)
		if err != nil {
			t.Fatal(err)
		}
		if file, found := media.FileOf(unit, version); !found || file.Path != want || file.Quality != quality || !f.inLibrary(want) {
			t.Fatalf("the version holds %+v (%v); want %s at %q", file, found, quality, want)
		}
	}

	// A grab made before a choice was kept, of a lesser quality: the Bluray
	// stays, nothing goes to the trash, and the grab says why.
	const lesser = "The.Matrix.1999.720p.WEB-DL.x264-OLD"
	f.download(t, lesser+"/matrix.mkv", 3000)
	old := f.taken(t, film, unit, lesser, "/remote/"+lesser, nil)
	result, err := f.importer.Import(ctx, old.ID)
	if err != nil || result.Grab.Status != core.GrabImportFailed || result.Grab.ImportFailure != core.ImportNotAnUpgrade ||
		len(result.Imported) != 0 || len(result.Skipped) != 1 || result.Skipped[0].Reason != core.SkipNotAnUpgrade {
		t.Fatalf("import of a lesser file = %+v, %v; want it left out as not an upgrade", result, err)
	}
	if !strings.Contains(result.Grab.Message, "bluray-1080p") || !strings.Contains(result.Grab.Message, "webdl-720p") {
		t.Errorf("message = %q; want the two qualities", result.Grab.Message)
	}
	holds(bluray, core.QualityBluray1080p)
	if f.inLibrary(".sorraa-trash/2026-10-09/" + bluray) {
		t.Error("the file held went to the trash")
	}

	// The same release again, weighed when it was taken against a file the
	// version no longer holds: it is compared with the one held now.
	const same = "The.Matrix.1999.1080p.BluRay.x264-GRP"
	stale := core.HeldFile{Quality: core.QualityWebDL720p, Revision: 1}
	again := f.taken(t, film, unit, same, "/remote/"+same, &core.Choice{Trigger: core.TriggerScheduled, Held: &stale})
	if result, err := f.importer.Import(ctx, again.ID); err != nil || result.Grab.ImportFailure != core.ImportNotAnUpgrade {
		t.Fatalf("import of the same release a second time = %+v, %v; want it left out", result, err)
	}
	holds(bluray, core.QualityBluray1080p)

	// Taken by hand, the lesser file goes in: it was the user's decision.
	byHand := f.taken(t, film, unit, lesser, "/remote/"+lesser, &core.Choice{Trigger: core.TriggerManual})
	if result, err := f.importer.Import(ctx, byHand.ID); err != nil || result.Grab.Status != core.GrabImported {
		t.Fatalf("import of a release taken by hand = %+v, %v; want it imported", result, err)
	}
	holds("The Matrix (1999) WEB-DL-720p.mkv", core.QualityWebDL720p)

	// A grab that kept no choice still brings a better file in.
	const better = "The.Matrix.1999.1080p.BluRay.x264-NEW"
	f.download(t, better+"/matrix.mkv", 7000)
	if result, err := f.importer.Import(ctx, f.taken(t, film, unit, better, "/remote/"+better, nil).ID); err != nil || result.Grab.Status != core.GrabImported {
		t.Fatalf("import of a better file = %+v, %v; want it imported", result, err)
	}
	holds(bluray, core.QualityBluray1080p)
}
