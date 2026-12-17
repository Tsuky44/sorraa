package app_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
)

func TestFoldersImportedOneAfterTheOtherAreToldByOneSummary(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newFolderImporter(t)
	f.importer.WithQuiet(50 * time.Millisecond)
	f.file(t, "Breaking Bad/Season 1/Breaking Bad - S01E01 - Pilot WEBDL-1080p.mkv", 1000)
	f.file(t, "Breaking Bad/Season 1/Breaking.Bad.S01E02.720p.HDTV.mkv", 1500)
	f.file(t, "Breaking Bad/Season 1/Breaking.Bad.S01E09.720p.HDTV.mkv", 1000)
	f.file(t, "Dune (2021)/Dune.2021.1080p.BluRay.mkv", 2000)
	f.file(t, "Dune 4K/Dune.2021.2160p.BluRay.mkv", 4000)

	if _, ok := f.importer.LiveExistingImport(); ok {
		t.Fatal("LiveExistingImport before any import = found, want none")
	}
	imports := []app.FolderImport{
		{RootFolderID: f.root.ID, Folder: "Breaking Bad", Kind: core.MediaKindSeries, TMDBID: 1396},
		{RootFolderID: f.root.ID, Folder: "Dune (2021)/Dune.2021.1080p.BluRay.mkv", Kind: core.MediaKindMovie, TMDBID: 438631},
		// A folder that brings nothing adds nothing to tell.
		{RootFolderID: f.root.ID, Folder: "Dune 4K/Dune.2021.2160p.BluRay.mkv", Kind: core.MediaKindMovie, TMDBID: 438631},
	}
	for _, request := range imports {
		if _, err := f.importer.Import(ctx, request); err != nil {
			t.Fatalf("Import(%s) error = %v", request.Folder, err)
		}
	}
	running, ok := f.importer.LiveExistingImport()
	if !ok || !running.Running || running.Titles != 2 || running.Created != 2 || running.Files != 3 || running.Skipped != 1 || running.Bytes != 4500 {
		t.Fatalf("LiveExistingImport = %+v, %v; want 3 files of 2 new titles so far", running, ok)
	}

	f.importer.Wait()
	if _, ok := f.importer.LiveExistingImport(); ok {
		t.Error("LiveExistingImport once over = found, want none")
	}
	events, err := f.db.EventsAfter(ctx, 0, 20)
	if err != nil {
		t.Fatal(err)
	}
	var files int
	var summaries []*core.ExistingImportSummary
	for _, event := range events {
		switch event.Kind {
		case core.EventImported:
			if !event.Bulk {
				t.Errorf("imported event = %+v, want it marked as part of the import of existing folders", event.Event)
			}
			files++
		case core.EventExistingImported:
			summaries = append(summaries, event.ExistingImport)
		}
	}
	if files != 3 || len(summaries) != 1 || summaries[0] == nil {
		t.Fatalf("events = %+v, want the 3 files imported and one summary", events)
	}
	summary := summaries[0]
	wantNamed := []core.NamedCount{{Name: "Breaking Bad", Count: 2}, {Name: "Dune", Count: 1}}
	if summary.Running || summary.Titles != 2 || summary.Files != 3 || summary.Skipped != 1 || !slices.Equal(summary.Named, wantNamed) ||
		len(summary.Qualities) != 3 {
		t.Errorf("summary = %+v, want 3 files of Breaking Bad and Dune in 3 qualities", summary)
	}
}
