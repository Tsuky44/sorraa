package app_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
	"github.com/Tsuky44/sorraa/internal/fileops"
)

// watchedFiles calls placing before each file it places, with the watch of
// its copy.
type watchedFiles struct {
	*fileops.Files
	placing func(nth int, watch core.CopyWatch) error
	nth     int
}

func (w *watchedFiles) Place(
	ctx context.Context, mode core.ImportMode, source, root, relative string, watch core.CopyWatch,
) (core.FileOperationKind, error) {
	w.nth++
	if err := w.placing(w.nth, watch); err != nil {
		return "", err
	}

	return w.Files.Place(ctx, mode, source, root, relative, nil)
}

// season is a series of two episodes whose pack, of 1000 and 3000 bytes, is
// downloaded, and an importer whose files are watched.
func season(t *testing.T) (importFixture, *watchedFiles, *clock, core.Grab) {
	t.Helper()
	f := newImporter(t)
	series := f.media(t, core.TitleMetadata{
		Kind: core.MediaKindSeries, TMDBID: 1396, Title: "Breaking Bad", ReleaseDate: time.Date(2008, 1, 20, 0, 0, 0, 0, time.UTC),
		Seasons: []core.SeasonMetadata{{Number: 1, Episodes: []core.EpisodeMetadata{{Number: 1, Title: "Pilot"}, {Number: 2, Title: "Cat's in the Bag"}}}},
	})
	const release = "Breaking.Bad.S01.720p.WEB-DL.H264-GRP"
	f.download(t, release+"/Breaking.Bad.S01E01.720p.WEB-DL.H264-GRP.mkv", 1000)
	f.download(t, release+"/Breaking.Bad.S01E02.720p.WEB-DL.H264-GRP.mkv", 3000)
	grab := f.completed(t, series, series.Units[0].ID, release, "/remote/"+release)
	ticking := &clock{at: f.now}
	files := &watchedFiles{Files: fileops.New(f.db, ticking.now), placing: func(int, core.CopyWatch) error { return nil }}
	f.importer = app.NewImporter(f.db, f.db, storedLibrary{f.db}, f.db, f.db, files, ticking.now, slog.New(slog.NewTextHandler(io.Discard, nil)))

	return f, files, ticking, grab
}

func (f importFixture) events(t *testing.T, kind core.EventKind) []core.DeliveredEvent {
	t.Helper()
	all, err := f.db.EventsAfter(context.Background(), 0, 100)
	if err != nil {
		t.Fatal(err)
	}
	var kept []core.DeliveredEvent
	for _, event := range all {
		if event.Kind == kind {
			kept = append(kept, event)
		}
	}

	return kept
}

func TestAnImportSaysHowFarItIsAsItCopies(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f, files, ticking, grab := season(t)
	run := func() core.ImportRun {
		t.Helper()
		run, running := f.importer.ImportRun(grab.ID)
		if !running {
			t.Fatal("the import does not run")
		}

		return run
	}

	files.placing = func(nth int, watch core.CopyWatch) error {
		if nth == 1 {
			if started := f.events(t, core.EventImportStarted); len(started) != 1 || started[0].GrabID != grab.ID || started[0].Quality == "" {
				t.Errorf("events = %+v, want the start of the import told before its first file", started)
			}

			return nil
		}

		watch(core.CopyProgress{})
		ticking.at = ticking.at.Add(5 * time.Second)
		watch(core.CopyProgress{Written: 500})
		ticking.at = ticking.at.Add(5 * time.Second)
		watch(core.CopyProgress{Written: 1000})
		now := run()
		if now.Step != core.ImportCopying || now.Files != 2 || now.FilesDone != 1 || now.Bytes != 4000 || now.BytesDone != 2000 ||
			now.FileBytes != 3000 || now.FileBytesDone != 1000 || now.Current != "Breaking.Bad.S01E02.720p.WEB-DL.H264-GRP.mkv" {
			t.Errorf("run = %+v, want a third of the second file written", now)
		}
		if now.Speed != 100 || now.ETA != 20*time.Second || now.Idle != 0 {
			t.Errorf("run = %d B/s, %s left, idle %s; want 100 B/s and 20 s", now.Speed, now.ETA, now.Idle)
		}

		ticking.at = ticking.at.Add(30 * time.Second)
		if now = run(); now.Speed != 0 || now.Idle != 30*time.Second {
			t.Errorf("run = %d B/s, idle %s; want a copy that stopped 30 s ago", now.Speed, now.Idle)
		}

		watch(core.CopyProgress{Written: 3000, Flushing: true})
		if now = run(); now.Step != core.ImportFlushing || now.BytesDone != 4000 || now.Idle != 0 {
			t.Errorf("run = %+v, want the file being put on disk", now)
		}

		return nil
	}
	if _, err := f.importer.Import(ctx, grab.ID); err != nil {
		t.Fatal(err)
	}
	if files.nth != 2 {
		t.Fatalf("placed %d files, want 2", files.nth)
	}
	if _, running := f.importer.ImportRun(grab.ID); running {
		t.Error("the import still runs once it ended")
	}
	if stored, err := f.db.Grab(ctx, grab.ID); err != nil || !stored.ImportStartedAt.Equal(f.now) {
		t.Errorf("import started at %s, %v; want %s kept on the grab", stored.ImportStartedAt, err, f.now)
	}
}

func TestAnImportStoppedHalfWayResumesWhereItWas(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f, files, _, grab := season(t)

	stopped, stop := context.WithCancel(ctx)
	files.placing = func(nth int, _ core.CopyWatch) error {
		if nth == 2 {
			stop()

			return stopped.Err()
		}

		return nil
	}
	if _, err := f.importer.Import(stopped, grab.ID); !errors.Is(err, context.Canceled) {
		t.Fatalf("Import() error = %v, want it stopped", err)
	}
	if imported := f.events(t, core.EventImported); len(imported) != 1 || imported[0].Episode != 1 {
		t.Fatalf("events = %+v, want the file placed before the stop told", imported)
	}

	files.placing = func(_ int, _ core.CopyWatch) error {
		now, _ := f.importer.ImportRun(grab.ID)
		if now.Files != 2 || now.FilesDone != 1 || now.BytesDone != 1000 || now.Speed != 0 {
			t.Errorf("run = %+v, want the first file counted as done", now)
		}

		return nil
	}
	result, err := f.importer.Import(ctx, grab.ID)
	if err != nil || result.Grab.Status != core.GrabImported || len(result.Skipped) != 0 {
		t.Fatalf("Import() = %+v, %v; want it imported, nothing left out", result, err)
	}
	if files.nth != 3 {
		t.Errorf("placed %d times, want the first file placed once", files.nth)
	}
	imported := f.events(t, core.EventImported)
	if len(imported) != 2 || imported[1].Episode != 2 || len(f.events(t, core.EventUpgraded)) != 0 {
		t.Errorf("events = %+v, want each file told once", imported)
	}
}
