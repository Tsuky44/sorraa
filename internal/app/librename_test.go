package app_test

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
	"github.com/Tsuky44/sorraa/internal/fileops"
)

func TestLibraryRenamerPreviewsVerifiesCollisionsAndApplies(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	db := openAppTestDB(t)
	rootDir := t.TempDir()

	root, err := db.CreateRootFolder(ctx, core.RootFolder{Path: rootDir, DefaultFor: []core.MediaKind{core.MediaKindMovie, core.MediaKindSeries}})
	if err != nil {
		t.Fatal(err)
	}

	templates := core.NamingTemplates{
		MovieFolder:    "{title} ({year})",
		MovieFile:      "{title} ({year}) {quality}",
		SeriesFolder:   "{title} ({year})",
		SeasonFolder:   "Season {season:00}",
		SpecialsFolder: "Specials",
		EpisodeFile:    "{title} - S{season:00}E{episode:00} - {episode_title} {quality}",
	}
	importer := app.NewImporter(db, db, db, db, db, fileops.New(db, time.Now), time.Now, discardLogger())
	if _, err := importer.SetSettings(ctx, app.ImportSettings{Mode: core.ImportCopy, Naming: templates}); err != nil {
		t.Fatal(err)
	}

	// Movie with legacy Radarr folder/file name.
	movieMeta := core.TitleMetadata{
		Kind: core.MediaKindMovie, TMDBID: 603, Title: "The Matrix", OriginalTitle: "The Matrix",
		ReleaseDate: time.Date(1999, 3, 31, 0, 0, 0, 0, time.UTC),
	}
	movie, err := core.NewMedia(movieMeta, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	movie.Versions[0].RootFolderID = root.ID
	movie, err = db.CreateMedia(ctx, movie)
	if err != nil {
		t.Fatal(err)
	}
	oldMoviePath := "Matrix, The (1999)/Matrix.1999.1080p.BluRay.x264.mkv"
	if _, err := db.SaveMediaFile(ctx, core.MediaFile{
		MediaID: movie.ID, UnitID: movie.Units[0].ID, VersionID: movie.Versions[0].ID,
		RootFolderID: root.ID, Path: oldMoviePath, Size: 100, Quality: core.QualityBluray1080p, ImportedAt: time.Now(),
	}); err != nil {
		t.Fatal(err)
	}

	// Series with multi-episode file in legacy Sonarr folder.
	seriesMeta := core.TitleMetadata{
		Kind: core.MediaKindSeries, TMDBID: 1396, Title: "Breaking Bad", OriginalTitle: "Breaking Bad",
		ReleaseDate: time.Date(2008, 1, 20, 0, 0, 0, 0, time.UTC),
		Seasons: []core.SeasonMetadata{{
			Number: 1,
			Episodes: []core.EpisodeMetadata{
				{Number: 1, Title: "Pilot"},
				{Number: 2, Title: "Cat's in the Bag..."},
			},
		}},
	}
	series, err := core.NewMedia(seriesMeta, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	series.Versions[0].RootFolderID = root.ID
	series, err = db.CreateMedia(ctx, series)
	if err != nil {
		t.Fatal(err)
	}
	oldMultiPath := "Breaking Bad/Season 1/bb.s01e01e02.mkv"
	for _, unit := range series.Units[1:] {
		if _, err := db.SaveMediaFile(ctx, core.MediaFile{
			MediaID: series.ID, UnitID: unit.ID, VersionID: series.Versions[0].ID,
			RootFolderID: root.ID, Path: oldMultiPath, Size: 200, Quality: core.QualityWebDL1080p, ImportedAt: time.Now(),
		}); err != nil {
			t.Fatal(err)
		}
	}

	// Movie with destination collision on disk.
	collideMeta := core.TitleMetadata{
		Kind: core.MediaKindMovie, TMDBID: 27205, Title: "Inception", OriginalTitle: "Inception",
		ReleaseDate: time.Date(2010, 7, 16, 0, 0, 0, 0, time.UTC),
	}
	collide, err := core.NewMedia(collideMeta, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	collide.Versions[0].RootFolderID = root.ID
	collide, err = db.CreateMedia(ctx, collide)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.SaveMediaFile(ctx, core.MediaFile{
		MediaID: collide.ID, UnitID: collide.Units[0].ID, VersionID: collide.Versions[0].ID,
		RootFolderID: root.ID, Path: "Inception_old.mkv", Size: 100, Quality: core.QualityBluray1080p, ImportedAt: time.Now(),
	}); err != nil {
		t.Fatal(err)
	}

	writeDisk := func(rel, content string) {
		t.Helper()
		full := filepath.Join(rootDir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	writeDisk(oldMoviePath, "matrix")
	writeDisk(oldMultiPath, "bb")
	writeDisk("Inception_old.mkv", "inc")
	writeDisk("Inception (2010)/Inception (2010) Bluray-1080p.mkv", "blocking")

	files := fileops.New(db, time.Now)
	invalidated := false
	renamer := app.NewLibraryRenamer(db, fileops.Dirs{}, files, func() { invalidated = true }, discardLogger()).
		WithEvents(db, func() time.Time { return now })

	// 1. Preview (apply: false).
	preview, err := renamer.Run(ctx, app.RenameRequest{Apply: false})
	if err != nil {
		t.Fatalf("Run(preview) error = %v", err)
	}
	if preview.Applied || preview.Ready != 2 || preview.Conflicts != 1 {
		t.Fatalf("preview = %+v, want ready=2, conflicts=1", preview)
	}

	byFrom := map[string]app.RenameItem{}
	for _, item := range preview.Items {
		byFrom[item.From] = item
	}
	wantMovieTo := "The Matrix (1999)/The Matrix (1999) Bluray-1080p.mkv"
	wantMultiTo := "Breaking Bad (2008)/Season 01/Breaking Bad - S01E01-E02 - Pilot + Cat's in the Bag WEB-DL-1080p.mkv"
	if got := byFrom[oldMoviePath]; got.Status != app.RenameReady || got.To != wantMovieTo {
		t.Errorf("movie item = %+v, want ready -> %q", got, wantMovieTo)
	}
	if got := byFrom[oldMultiPath]; got.Status != app.RenameReady || got.To != wantMultiTo {
		t.Errorf("multi-ep item = %+v, want ready -> %q", got, wantMultiTo)
	}
	if got := byFrom["Inception_old.mkv"]; got.Status != app.RenameConflict || got.Reason != "destination_exists" {
		t.Errorf("collide item = %+v, want conflict/destination_exists", got)
	}

	// 2. Apply selected items.
	applied, err := renamer.Run(ctx, app.RenameRequest{
		Apply: true,
		Targets: []app.RenameTarget{
			{RootFolderID: root.ID, From: oldMoviePath},
			{RootFolderID: root.ID, From: oldMultiPath},
		},
	})
	if err != nil {
		t.Fatalf("Run(apply) error = %v", err)
	}
	if !applied.Applied || applied.Renamed != 2 || applied.Failed != 0 || !invalidated {
		t.Fatalf("applied = %+v, invalidated=%v", applied, invalidated)
	}
	if _, err := os.Stat(filepath.Join(rootDir, filepath.FromSlash(wantMovieTo))); err != nil {
		t.Errorf("renamed movie missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(rootDir, "Matrix, The (1999)")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("old empty movie folder still exists: %v", err)
	}
	if _, err := os.Stat(filepath.Join(rootDir, filepath.FromSlash(wantMultiTo))); err != nil {
		t.Errorf("renamed multi-episode file missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(rootDir, "Breaking Bad")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("old empty series folder still exists: %v", err)
	}

	// Verify DB updated both units of multi-episode file.
	updatedSeries, err := db.Media(ctx, series.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range updatedSeries.Files {
		if f.Path != wantMultiTo {
			t.Errorf("stored file path = %q, want %q", f.Path, wantMultiTo)
		}
	}

	// The history of each media says its files were renamed (ADR 0043).
	history, err := db.Events(ctx, series.ID, 0, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(history) != 1 || history[0].Kind != core.EventRenamed || history[0].Message != wantMultiTo {
		t.Errorf("history of the series = %+v, want one renamed event naming the new path", history)
	}
}

func TestLibraryRenamerDetectsBatchCollisionAndCaseOnlyRename(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	db := openAppTestDB(t)
	rootDir := t.TempDir()

	root, err := db.CreateRootFolder(ctx, core.RootFolder{Path: rootDir, DefaultFor: []core.MediaKind{core.MediaKindMovie}})
	if err != nil {
		t.Fatal(err)
	}

	importer := app.NewImporter(db, db, db, db, db, fileops.New(db, time.Now), time.Now, discardLogger())
	if _, err := importer.SetSettings(ctx, app.ImportSettings{
		Mode: core.ImportCopy,
		Naming: core.NamingTemplates{
			MovieFolder: "", MovieFile: "{title} ({year})", SeriesFolder: "{title}", SeasonFolder: "Season {season:00}", SpecialsFolder: "Specials", EpisodeFile: "{title} - S{season:00}E{episode:00}",
		},
	}); err != nil {
		t.Fatal(err)
	}

	// Case-only rename.
	m, err := core.NewMedia(core.TitleMetadata{
		Kind: core.MediaKindMovie, TMDBID: 603, Title: "The Matrix", ReleaseDate: time.Date(1999, 3, 31, 0, 0, 0, 0, time.UTC),
	}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	m.Versions[0].RootFolderID = root.ID
	m, err = db.CreateMedia(ctx, m)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.SaveMediaFile(ctx, core.MediaFile{
		MediaID: m.ID, UnitID: m.Units[0].ID, VersionID: m.Versions[0].ID,
		RootFolderID: root.ID, Path: "the matrix (1999).mkv", Size: 100, Quality: core.QualityBluray1080p, ImportedAt: time.Now(),
	}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(rootDir, "the matrix (1999).mkv"), []byte("neo"), 0o600); err != nil {
		t.Fatal(err)
	}

	renamer := app.NewLibraryRenamer(db, fileops.Dirs{}, fileops.New(db, time.Now), nil, discardLogger())
	preview, err := renamer.Run(ctx, app.RenameRequest{Apply: false, MediaID: m.ID})
	if err != nil || preview.Ready != 1 || preview.Conflicts != 0 {
		t.Fatalf("case-only preview = %+v, err=%v", preview, err)
	}
	applied, err := renamer.Run(ctx, app.RenameRequest{Apply: true, MediaID: m.ID})
	if err != nil || applied.Renamed != 1 {
		t.Fatalf("case-only apply = %+v, err=%v", applied, err)
	}
}

// seriesInFolder adds a series of two episodes of season 4 whose files are
// in a folder another manager named, beside what such a manager keeps
// there, and returns the renamer, the series and where the root folder is.
func seriesInFolder(t *testing.T) (*app.LibraryRenamer, core.Media, int64, string) {
	t.Helper()
	ctx := context.Background()
	db := openAppTestDB(t)
	rootDir := t.TempDir()
	root, err := db.CreateRootFolder(ctx, core.RootFolder{Path: rootDir, DefaultFor: []core.MediaKind{core.MediaKindSeries}})
	if err != nil {
		t.Fatal(err)
	}
	importer := app.NewImporter(db, db, db, db, db, fileops.New(db, time.Now), time.Now, discardLogger())
	if _, err := importer.SetSettings(ctx, app.ImportSettings{Mode: core.ImportCopy, Naming: core.NamingTemplates{
		MovieFile: "{title} ({year})", SeriesFolder: "{title} ({year})", SeasonFolder: "Saison {season:00}", SpecialsFolder: "Specials",
		EpisodeFile: "{title} - S{season:00}E{episode:00}",
	}}); err != nil {
		t.Fatal(err)
	}
	series, err := core.NewMedia(core.TitleMetadata{
		Kind: core.MediaKindSeries, TMDBID: 1429, Title: "Shingeki", ReleaseDate: time.Date(2013, 4, 7, 0, 0, 0, 0, time.UTC),
		Seasons: []core.SeasonMetadata{{Number: 4, Episodes: []core.EpisodeMetadata{{Number: 1, Title: "A"}, {Number: 2, Title: "B"}}}},
	}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	series.Versions[0].RootFolderID = root.ID
	if series, err = db.CreateMedia(ctx, series); err != nil {
		t.Fatal(err)
	}
	for _, unit := range series.Units {
		if unit.Kind != core.UnitKindEpisode {
			continue
		}
		rel := fmt.Sprintf("Attack on Titan/Season 04/Attack on Titan - S04E%02d.mkv", unit.EpisodeNumber)
		if _, err := db.SaveMediaFile(ctx, core.MediaFile{
			MediaID: series.ID, UnitID: unit.ID, VersionID: series.Versions[0].ID,
			RootFolderID: root.ID, Path: rel, Size: 100, Quality: core.QualityBluray1080p, ImportedAt: time.Now(),
		}); err != nil {
			t.Fatal(err)
		}
		writeFile(t, rootDir, rel, "episode")
	}
	writeFile(t, rootDir, "Attack on Titan/tvshow.nfo", "nfo")
	writeFile(t, rootDir, "Attack on Titan/Season 04/Attack on Titan - S04E01.fr.srt", "subtitles")

	return app.NewLibraryRenamer(db, fileops.Dirs{}, fileops.New(db, time.Now), nil, discardLogger()), series, root.ID, rootDir
}

func writeFile(t *testing.T, rootDir, rel, content string) {
	t.Helper()
	full := filepath.Join(rootDir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func exists(t *testing.T, rootDir, rel string) bool {
	t.Helper()
	_, err := os.Stat(filepath.Join(rootDir, filepath.FromSlash(rel)))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}

	return err == nil
}

func TestLibraryRenameRenamesTheFolderOfASeriesWhole(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	renamer, series, _, rootDir := seriesInFolder(t)

	report, err := renamer.Run(ctx, app.RenameRequest{Apply: true, MediaID: series.ID})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if report.Renamed != 2 || report.Failed != 0 {
		t.Fatalf("report = %+v, want two files renamed", report)
	}
	// The folder went under its new name with all it held: nothing is left
	// behind, nothing is made beside it.
	if exists(t, rootDir, "Attack on Titan") {
		t.Error("the old folder of the series is still there")
	}
	for _, rel := range []string{
		"Shingeki (2013)/tvshow.nfo",
		"Shingeki (2013)/Saison 04/Attack on Titan - S04E01.fr.srt",
		"Shingeki (2013)/Saison 04/Shingeki - S04E01.mkv",
		"Shingeki (2013)/Saison 04/Shingeki - S04E02.mkv",
	} {
		if !exists(t, rootDir, rel) {
			t.Errorf("%s is not there", rel)
		}
	}
	for _, item := range report.Items {
		if item.Status != app.RenameRenamed || !strings.HasPrefix(item.From, "Attack on Titan/Season 04/") {
			t.Errorf("item = %+v, want renamed from where it was", item)
		}
	}
	// The library holds the files where they are.
	again, err := renamer.Run(ctx, app.RenameRequest{MediaID: series.ID})
	if err != nil || again.Unchanged != 2 || again.Missing != 0 || len(again.Items) != 0 {
		t.Errorf("a new check = %+v, %v; want both files unchanged", again, err)
	}
}

func TestLibraryRenameLeavesAFolderToItsFilesWhenSomethingStays(t *testing.T) {
	t.Parallel()

	t.Run("a file of the folder is not renamed", func(t *testing.T) {
		t.Parallel()
		renamer, series, rootID, rootDir := seriesInFolder(t)
		ctx := context.Background()
		report, err := renamer.Run(ctx, app.RenameRequest{Apply: true, MediaID: series.ID, Targets: []app.RenameTarget{
			{RootFolderID: rootID, From: "Attack on Titan/Season 04/Attack on Titan - S04E01.mkv"},
		}})
		if err != nil || report.Renamed != 1 {
			t.Fatalf("Run() = %+v, %v; want one file renamed", report, err)
		}
		for rel, want := range map[string]bool{
			"Shingeki (2013)/Saison 04/Shingeki - S04E01.mkv":           true,
			"Attack on Titan/Season 04/Attack on Titan - S04E02.mkv":    true,
			"Attack on Titan/tvshow.nfo":                                true,
			"Attack on Titan/Season 04/Attack on Titan - S04E01.mkv":    false,
			"Shingeki (2013)/Saison 04/Attack on Titan - S04E01.fr.srt": false,
		} {
			if got := exists(t, rootDir, rel); got != want {
				t.Errorf("%s there = %v, want %v", rel, got, want)
			}
		}
	})

	t.Run("its new name is a folder already there", func(t *testing.T) {
		t.Parallel()
		renamer, series, _, rootDir := seriesInFolder(t)
		ctx := context.Background()
		writeFile(t, rootDir, "Shingeki (2013)/poster.jpg", "poster")
		report, err := renamer.Run(ctx, app.RenameRequest{Apply: true, MediaID: series.ID})
		if err != nil || report.Renamed != 2 {
			t.Fatalf("Run() = %+v, %v; want both files renamed", report, err)
		}
		for rel, want := range map[string]bool{
			"Shingeki (2013)/poster.jpg":                      true,
			"Shingeki (2013)/Saison 04/Shingeki - S04E01.mkv": true,
			"Shingeki (2013)/Saison 04/Shingeki - S04E02.mkv": true,
			"Attack on Titan/tvshow.nfo":                      true,
		} {
			if got := exists(t, rootDir, rel); got != want {
				t.Errorf("%s there = %v, want %v", rel, got, want)
			}
		}
	})
}
