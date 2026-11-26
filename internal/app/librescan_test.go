package app_test

import (
	"context"
	"io/fs"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
)

type rescanStore struct {
	media        []core.Media
	forgotten    []int64
	removedMedia []int64
}

func (s *rescanStore) ListMedia(_ context.Context, _ core.MediaKind, _ string, afterID int64, limit int) ([]core.Media, error) {
	var page []core.Media
	for _, media := range s.media {
		if media.ID > afterID && len(page) < limit {
			page = append(page, media)
		}
	}

	return page, nil
}

func (s *rescanStore) Media(_ context.Context, id int64) (core.Media, error) {
	for _, media := range s.media {
		if media.ID == id {
			return media, nil
		}
	}

	return core.Media{}, core.ErrMediaNotFound
}

func (s *rescanStore) DeleteMediaFile(_ context.Context, _, fileID int64) error {
	s.forgotten = append(s.forgotten, fileID)

	return nil
}

func (s *rescanStore) DeleteMedia(_ context.Context, id int64) error {
	s.removedMedia = append(s.removedMedia, id)

	return nil
}

// What a rescan is asked: only a report, or the changes.
var (
	preview = app.RescanRequest{}
	apply   = app.RescanRequest{Apply: true}
)

type rescanFolders []core.RootFolder

func (f rescanFolders) List(context.Context) ([]core.RootFolder, error) { return f, nil }

// rescanDisk holds the entries of each root folder and the files that exist.
type rescanDisk struct {
	entries map[string][]core.FolderEntry
	videos  map[string][]core.DownloadedFile
	files   map[string]bool
}

func (d rescanDisk) Exists(path string) (bool, error) { return d.files[filepath.ToSlash(path)], nil }

func (d rescanDisk) Entries(path string) ([]core.FolderEntry, error) {
	entries, ok := d.entries[path]
	if !ok {
		return nil, fs.ErrNotExist
	}

	return entries, nil
}

func (d rescanDisk) Videos(root string) ([]core.DownloadedFile, error) {
	if _, ok := d.entries[root]; !ok {
		return nil, fs.ErrNotExist
	}

	return d.videos[root], nil
}

func dir(name string) core.FolderEntry { return core.FolderEntry{Name: name, Dir: true} }

func heldMedia(id int64, kind core.MediaKind, title string, year int, monitored bool, files ...core.MediaFile) core.Media {
	return core.Media{
		ID: id, Kind: kind, Title: title, Year: year, Monitored: monitored, Files: files,
		Versions: []core.Version{{ID: id, RootFolderID: 1}},
	}
}

func TestRescanForgetsGoneFilesAndRemovesMediaWithNoFolder(t *testing.T) {
	t.Parallel()
	store := &rescanStore{media: []core.Media{
		heldMedia(1, core.MediaKindSeries, "Blue Box", 2024, false,
			core.MediaFile{ID: 10, RootFolderID: 1, Path: "Blue Box/S01E01.mkv"},
			core.MediaFile{ID: 11, RootFolderID: 1, Path: "Blue Box/S01E02.mkv"}),
		heldMedia(2, core.MediaKindMovie, "Film", 2011, false),
		heldMedia(3, core.MediaKindSeries, "Blue Lock", 2022, false),
		heldMedia(4, core.MediaKindMovie, "Waiting For Download", 2025, true),
		heldMedia(5, core.MediaKindMovie, "Fast & Furious", 2009, false),
		heldMedia(6, core.MediaKindMovie, "Fast & Furious", 2013, false),
	}}
	disk := rescanDisk{
		entries: map[string][]core.FolderEntry{"/media": {dir("BLUE LOCK"), dir("Fast & Furious (2009)"), dir("Fast & Furious (2013)")}},
		videos:  map[string][]core.DownloadedFile{"/media": {{Path: "Fast & Furious (2009).mkv", Size: 1000}}},
		files:   map[string]bool{"/media/Blue Box/S01E02.mkv": true},
	}
	rescan := app.NewLibraryRescan(store, rescanFolders{{ID: 1, Path: "/media"}}, disk, nil, nil, nil)

	preview, err := rescan.Rescan(context.Background(), preview)
	if err != nil {
		t.Fatalf("Rescan(preview) error = %v", err)
	}
	if len(store.forgotten) != 0 || len(store.removedMedia) != 0 {
		t.Fatalf("a preview changed the library: forgot %v, removed %v", store.forgotten, store.removedMedia)
	}
	if preview.Applied || preview.FilesGone != 1 || len(preview.MediaRemoved) != 2 {
		t.Fatalf("preview = %+v, want 1 file gone and 2 media to remove", preview)
	}

	report, err := rescan.Rescan(context.Background(), apply)
	if err != nil {
		t.Fatalf("Rescan() error = %v", err)
	}
	if !slices.Equal(store.forgotten, []int64{10}) {
		t.Errorf("forgotten files = %v, want only the one gone from disk", store.forgotten)
	}
	// Blue Box keeps one file and Blue Lock and the 2009 film have a folder,
	// the monitored film is waiting for its download.
	if want := []int64{2, 6}; !slices.Equal(store.removedMedia, want) {
		t.Errorf("removed media = %v, want %v", store.removedMedia, want)
	}
	if !report.Applied || report.MediaScanned != 6 {
		t.Errorf("report = %+v", report)
	}
}

func TestRescanLeavesAnUnreadableOrEmptyRootFolderAlone(t *testing.T) {
	t.Parallel()
	store := &rescanStore{media: []core.Media{
		heldMedia(1, core.MediaKindMovie, "Film", 2011, false, core.MediaFile{ID: 10, RootFolderID: 1, Path: "Film/Film.mkv"}),
		heldMedia(2, core.MediaKindMovie, "Other", 2012, false),
	}}
	for name, disk := range map[string]rescanDisk{
		"not mounted": {},
		"emptied":     {entries: map[string][]core.FolderEntry{"/media": {}}},
	} {
		report, err := app.NewLibraryRescan(store, rescanFolders{{ID: 1, Path: "/media"}}, disk, nil, nil, nil).Rescan(context.Background(), apply)
		if err != nil {
			t.Fatalf("%s: Rescan() error = %v", name, err)
		}
		if len(store.forgotten) != 0 || len(store.removedMedia) != 0 || len(report.SkippedRoots) != 1 {
			t.Errorf("%s: forgot %v, removed %v, skipped %v, want nothing touched", name, store.forgotten, store.removedMedia, report.SkippedRoots)
		}
	}
}

func TestRescanLooksAtTheFilesAgainWhenApplied(t *testing.T) {
	t.Parallel()
	looked := 0
	disk := rescanDisk{entries: map[string][]core.FolderEntry{"/media": {dir("X")}}}
	rescan := app.NewLibraryRescan(&rescanStore{}, rescanFolders{{ID: 1, Path: "/media"}}, disk, nil, nil, func() { looked++ })

	if _, err := rescan.Rescan(context.Background(), preview); err != nil || looked != 0 {
		t.Fatalf("preview: err = %v, looked = %d, want 0", err, looked)
	}
	if _, err := rescan.Rescan(context.Background(), apply); err != nil || looked != 1 {
		t.Fatalf("apply: err = %v, looked = %d, want 1", err, looked)
	}
}

// fakeAdopter records what it was asked and registers one file per call.
type fakeAdopter struct{ requests []app.FolderImport }

func (a *fakeAdopter) Identify(context.Context, core.MediaKind, string, bool) (app.ExistingFolder, error) {
	return app.ExistingFolder{}, nil
}

func (a *fakeAdopter) Import(_ context.Context, request app.FolderImport) (app.FolderImportResult, error) {
	a.requests = append(a.requests, request)

	return app.FolderImportResult{Registered: []app.RegisteredFile{{Path: request.Folder + "/S03E01.mkv"}}}, nil
}

func TestRescanTakesTheFilesAFolderHoldsForTheUnitsThatHaveNone(t *testing.T) {
	t.Parallel()
	episodes := []core.Unit{{ID: 1, Kind: core.UnitKindEpisode}, {ID: 2, Kind: core.UnitKindEpisode}}
	partial := heldMedia(1, core.MediaKindSeries, "Blue Lock", 2022, true, core.MediaFile{ID: 10, UnitID: 1, RootFolderID: 1, Path: "BLUE LOCK/S01E01.mkv"})
	partial.TMDBID, partial.Units = 131041, episodes
	complete := heldMedia(2, core.MediaKindSeries, "Arcane", 2021, true, core.MediaFile{ID: 11, UnitID: 1, RootFolderID: 1, Path: "Arcane/S01E01.mkv"})
	complete.Units = episodes[:1]
	store := &rescanStore{media: []core.Media{partial, complete}}
	disk := rescanDisk{
		entries: map[string][]core.FolderEntry{"/media": {dir("BLUE LOCK"), dir("Arcane")}},
		files:   map[string]bool{"/media/BLUE LOCK/S01E01.mkv": true, "/media/Arcane/S01E01.mkv": true},
	}
	adopter := &fakeAdopter{}
	rescan := app.NewLibraryRescan(store, rescanFolders{{ID: 1, Path: "/media"}}, disk, adopter, nil, nil)

	preview, err := rescan.Rescan(context.Background(), preview)
	if err != nil || preview.FilesLinked != 1 || len(preview.MediaLinked) != 1 || preview.MediaLinked[0].Title != "Blue Lock" {
		t.Fatalf("preview = %+v, %v, want one file for Blue Lock", preview, err)
	}
	want := app.FolderImport{RootFolderID: 1, Folder: "BLUE LOCK", Kind: core.MediaKindSeries, TMDBID: 131041, DryRun: true}
	if len(adopter.requests) != 1 || adopter.requests[0] != want {
		t.Fatalf("requests = %+v, want one dry run for %+v and none for the complete media", adopter.requests, want)
	}

	if _, err := rescan.Rescan(context.Background(), apply); err != nil {
		t.Fatal(err)
	}
	if got := adopter.requests[len(adopter.requests)-1]; got.DryRun || got.Folder != "BLUE LOCK" {
		t.Errorf("applied request = %+v, want the same folder, not a dry run", got)
	}
}

// groupAdopter finds files only when the series is read by one episode
// group, and, in the folder named Dororo, reads by it the file the series
// holds as another episode.
type groupAdopter struct{ requests []app.FolderImport }

func (a *groupAdopter) Identify(context.Context, core.MediaKind, string, bool) (app.ExistingFolder, error) {
	return app.ExistingFolder{}, nil
}

func (a *groupAdopter) Import(_ context.Context, request app.FolderImport) (app.FolderImportResult, error) {
	a.requests = append(a.requests, request)
	if request.EpisodeGroupID != "seasons" {
		return app.FolderImportResult{}, nil
	}
	result := app.FolderImportResult{Registered: []app.RegisteredFile{
		{Path: request.Folder + "/a", Units: []core.Unit{{ID: 1}}}, {Path: request.Folder + "/b", Units: []core.Unit{{ID: 2}}},
	}}
	if request.Folder == "Dororo" {
		result.Conflicts = 1
	}

	return result, nil
}

type recordedOrder struct{ chosen map[int64]string }

func (r *recordedOrder) SetEpisodeOrder(_ context.Context, mediaID int64, groupID string) (core.Media, error) {
	r.chosen[mediaID] = groupID

	return core.Media{}, nil
}

func TestRescanReadsASeriesByTheEpisodeGroupThatTellsItsFilesApart(t *testing.T) {
	t.Parallel()
	groups := []core.EpisodeGroup{{ID: "arcs", Name: "Story Arcs"}, {ID: "seasons", Name: "Seasons"}}
	empty := heldMedia(1, core.MediaKindSeries, "Blue Lock", 2022, false)
	empty.TMDBID, empty.Units, empty.EpisodeGroups = 131041, []core.Unit{{ID: 1, Kind: core.UnitKindEpisode}}, groups
	holding := heldMedia(2, core.MediaKindSeries, "Dororo", 2019, false, core.MediaFile{ID: 5, UnitID: 1, RootFolderID: 1, Path: "Dororo/a.mkv"})
	holding.Units, holding.EpisodeGroups = []core.Unit{{ID: 1, Kind: core.UnitKindEpisode}, {ID: 2, Kind: core.UnitKindEpisode}}, groups
	disk := rescanDisk{
		entries: map[string][]core.FolderEntry{"/media": {dir("Blue Lock"), dir("Dororo")}},
		files:   map[string]bool{"/media/Dororo/a.mkv": true},
	}
	adopter, order := &groupAdopter{}, &recordedOrder{chosen: map[int64]string{}}
	rescan := app.NewLibraryRescan(&rescanStore{media: []core.Media{empty, holding}}, rescanFolders{{ID: 1, Path: "/media"}}, disk, adopter, order, nil)

	preview, err := rescan.Rescan(context.Background(), preview)
	if err != nil || preview.FilesLinked != 2 || len(preview.MediaLinked) != 1 || preview.MediaLinked[0].Order != "Seasons" {
		t.Fatalf("preview = %+v, %v, want two files for Blue Lock read by Seasons", preview, err)
	}
	if len(order.chosen) != 0 {
		t.Fatalf("a preview chose the order %v", order.chosen)
	}

	if _, err := rescan.Rescan(context.Background(), apply); err != nil {
		t.Fatal(err)
	}
	// The media whose files the order would renumber keeps the order it has.
	if len(order.chosen) != 1 || order.chosen[1] != "seasons" {
		t.Errorf("orders chosen = %v, want Seasons for Blue Lock only", order.chosen)
	}
}
