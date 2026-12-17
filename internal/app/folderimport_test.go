package app_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
	"github.com/Tsuky44/sorraa/internal/fileops"
	"github.com/Tsuky44/sorraa/internal/store"
)

// catalogue is a metadata source that searches as the real one does: by
// words of the title, whatever their case.
type catalogue []core.TitleMetadata

func (c catalogue) Title(_ context.Context, kind core.MediaKind, tmdbID int64) (core.TitleMetadata, error) {
	for _, title := range c {
		if title.Kind == kind && title.TMDBID == tmdbID {
			return title, nil
		}
	}

	return core.TitleMetadata{}, core.ErrTitleNotFound
}

func (c catalogue) Resolve(_ context.Context, kind core.MediaKind, ref core.TitleRef) (int64, error) {
	if ref.TMDBID != 0 {
		return ref.TMDBID, nil
	}
	for _, title := range c {
		if title.Kind == kind && (ref.TVDBID != 0 && title.TVDBID == ref.TVDBID || ref.IMDBID != "" && title.IMDBID == ref.IMDBID) {
			return title.TMDBID, nil
		}
	}

	return 0, core.ErrTitleNotFound
}

func (c catalogue) Lookup(ctx context.Context, kind core.MediaKind, ref core.TitleRef) (core.TitleMetadata, error) {
	id, err := c.Resolve(ctx, kind, ref)
	if err != nil {
		return core.TitleMetadata{}, err
	}
	title, err := c.Title(ctx, kind, id)
	title.Seasons = nil

	return title, err
}

func (c catalogue) Search(_ context.Context, kind core.MediaKind, query string) ([]core.TitleMetadata, error) {
	if query == "Unreachable" {
		return nil, core.ErrMetadataUnavailable
	}
	found := []core.TitleMetadata{}
	for _, title := range c {
		if title.Kind == kind && strings.Contains(strings.ToLower(title.Title), strings.ToLower(query)) {
			title.Seasons = nil
			found = append(found, title)
		}
	}

	return found, nil
}

var existingTitles = catalogue{
	{Kind: core.MediaKindMovie, TMDBID: 603, IMDBID: "tt0133093", Title: "The Matrix", OriginalLanguage: "en", ReleaseDate: time.Date(1999, 3, 31, 0, 0, 0, 0, time.UTC)},
	{Kind: core.MediaKindMovie, TMDBID: 604, Title: "The Matrix Reloaded", ReleaseDate: time.Date(2003, 5, 15, 0, 0, 0, 0, time.UTC)},
	{Kind: core.MediaKindMovie, TMDBID: 841, Title: "Dune", ReleaseDate: time.Date(1984, 12, 14, 0, 0, 0, 0, time.UTC)},
	{Kind: core.MediaKindMovie, TMDBID: 438631, Title: "Dune", ReleaseDate: time.Date(2021, 9, 15, 0, 0, 0, 0, time.UTC)},
	{Kind: core.MediaKindMovie, TMDBID: 78, Title: "Blade Runner", ReleaseDate: time.Date(1982, 6, 25, 0, 0, 0, 0, time.UTC)},
	{Kind: core.MediaKindMovie, TMDBID: 335984, Title: "Blade Runner 2049", ReleaseDate: time.Date(2017, 10, 4, 0, 0, 0, 0, time.UTC)},
	{Kind: core.MediaKindMovie, TMDBID: 348, IMDBID: "tt0078748", Title: "Alien", ReleaseDate: time.Date(1979, 5, 25, 0, 0, 0, 0, time.UTC)},
	{
		Kind: core.MediaKindSeries, TMDBID: 1396, TVDBID: 81189, Title: "Breaking Bad", ReleaseDate: time.Date(2008, 1, 20, 0, 0, 0, 0, time.UTC),
		Seasons: []core.SeasonMetadata{
			{Number: 0, Episodes: []core.EpisodeMetadata{{Number: 1, Title: "Good Cop / Bad Cop", ReleaseDate: time.Date(2009, 2, 17, 0, 0, 0, 0, time.UTC)}}},
			{Number: 1, Episodes: []core.EpisodeMetadata{
				{Number: 1, Title: "Pilot", ReleaseDate: time.Date(2008, 1, 20, 0, 0, 0, 0, time.UTC)},
				{Number: 2, Title: "Cat's in the Bag...", ReleaseDate: time.Date(2008, 1, 27, 0, 0, 0, 0, time.UTC)},
				{Number: 3, Title: "...And the Bag's in the River", ReleaseDate: time.Date(2008, 2, 10, 0, 0, 0, 0, time.UTC)},
			}},
		},
	},
	{
		Kind: core.MediaKindSeries, TMDBID: 131041, Title: "Blue Lock", ReleaseDate: time.Date(2022, 10, 9, 0, 0, 0, 0, time.UTC),
		Seasons: []core.SeasonMetadata{
			{Number: 1, Episodes: []core.EpisodeMetadata{
				{Number: 1, Title: "Dream", ReleaseDate: time.Date(2022, 10, 9, 0, 0, 0, 0, time.UTC)},
				{Number: 2, Title: "Monster", ReleaseDate: time.Date(2022, 10, 16, 0, 0, 0, 0, time.UTC)},
			}},
		},
		EpisodeGroups: []core.EpisodeGroup{{
			ID:   "seasons",
			Name: "Seasons",
			Entries: []core.EpisodeMapping{
				{GroupSeason: 1, GroupEpisode: 1, Season: 1, Episode: 1},
				{GroupSeason: 2, GroupEpisode: 1, Season: 1, Episode: 2},
			},
		}},
	},
}

// folderFixture is the use cases over a real store and a real root folder.
type folderFixture struct {
	importer *app.FolderImporter
	db       *store.Store
	root     core.RootFolder
}

func newFolderImporter(t *testing.T) folderFixture {
	t.Helper()
	ctx := context.Background()

	db, err := store.Open(ctx, filepath.Join(t.TempDir(), "sorraa.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("close store: %v", err)
		}
	})
	folder, err := core.NewRootFolder(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	root, err := db.CreateRootFolder(ctx, folder)
	if err != nil {
		t.Fatal(err)
	}
	clock := func() time.Time { return now }
	importer := app.NewFolderImporter(
		db, fileops.Dirs{}, fileops.New(db, clock), existingTitles, storedLibrary{db}, db, db, clock, slog.New(slog.NewTextHandler(io.Discard, nil)),
	)

	return folderFixture{importer: importer, db: db, root: root}
}

// file writes a file of the root folder.
func (f folderFixture) file(t *testing.T, relative string, size int) {
	t.Helper()

	target := filepath.Join(f.root.Path, filepath.FromSlash(relative))
	if err := os.MkdirAll(filepath.Dir(target), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte(strings.Repeat("x", size)), 0o600); err != nil {
		t.Fatal(err)
	}
}

// onDisk lists every file of the root folder, with slashes.
func (f folderFixture) onDisk(t *testing.T) []string {
	t.Helper()

	var files []string
	err := filepath.WalkDir(f.root.Path, func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		relative, err := filepath.Rel(f.root.Path, path)
		files = append(files, filepath.ToSlash(relative))

		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	return files
}

func TestFoldersOfARootFolderAreToldWhichTitlesTheyAre(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newFolderImporter(t)
	f.file(t, "The Matrix (1999)/The.Matrix.1999.1080p.BluRay.x264-GRP.mkv", 1000)
	f.file(t, "Dune (2021)/Dune.2021.1080p.mkv", 1000)
	f.file(t, "Dune/Dune.mkv", 1000)
	f.file(t, "Action/Blade.Runner.2049.mkv", 1000)
	f.file(t, "Action/Xenomorph {tmdb-348}.mkv", 1000)
	f.file(t, "Home videos/2019.mkv", 1000)
	f.file(t, "The.Matrix.Reloaded.2003.720p.WEB-DL.mkv", 1000)
	// Neither a title nor to be listed.
	f.file(t, "Dune (2021)/Extras/Making of.mkv", 1000)
	f.file(t, "Dune (2021)/sample.mkv", 100)
	f.file(t, "JustNfo/movie.nfo", 100)
	f.file(t, ".sorraa-trash/2026-10-09/old.mkv", 1000)
	f.file(t, "notes.txt", 10)

	page, err := f.importer.Folders(ctx, f.root.ID, core.MediaKindMovie, "", 0)
	if err != nil {
		t.Fatalf("Folders() error = %v", err)
	}
	type proposal struct {
		name   string
		tmdbID int64
		exact  bool
	}
	got := make([]proposal, 0, len(page.Items))
	for _, folder := range page.Items {
		first := int64(0)
		if len(folder.Candidates) > 0 {
			first = folder.Candidates[0].Title.TMDBID
		}
		got = append(got, proposal{folder.Name, first, folder.Exact})
	}
	want := []proposal{
		{"Action/Blade.Runner.2049.mkv", 335984, true},
		{"Action/Xenomorph {tmdb-348}.mkv", 348, true},
		{"Dune (2021)/Dune.2021.1080p.mkv", 438631, true},
		// Two films of that name: the first found is proposed, to be looked at.
		{"Dune/Dune.mkv", 841, false},
		{"Home videos/2019.mkv", 0, false},
		{"The Matrix (1999)/The.Matrix.1999.1080p.BluRay.x264-GRP.mkv", 603, true},
		{"The.Matrix.Reloaded.2003.720p.WEB-DL.mkv", 604, true},
	}
	if !reflect.DeepEqual(got, want) || page.NextAfter != "" {
		t.Fatalf("Folders() = %+v, next %q\nwant %+v", got, page.NextAfter, want)
	}

	// A video taken in is no longer listed; another video in the same folder remains.
	if _, err := f.importer.Import(ctx, app.FolderImport{
		RootFolderID: f.root.ID, Folder: "Dune (2021)/Dune.2021.1080p.mkv", Kind: core.MediaKindMovie, TMDBID: 438631,
	}); err != nil {
		t.Fatalf("Import() error = %v", err)
	}
	if _, err := f.importer.Import(ctx, app.FolderImport{
		RootFolderID: f.root.ID, Folder: "Action/Blade.Runner.2049.mkv", Kind: core.MediaKindMovie, TMDBID: 335984,
	}); err != nil {
		t.Fatalf("Import(second in Action) error = %v", err)
	}
	page, err = f.importer.Folders(ctx, f.root.ID, core.MediaKindMovie, "Action/Xenomorph {tmdb-348}.mkv", 2)
	if err != nil {
		t.Fatalf("Folders() error = %v", err)
	}
	if len(page.Items) != 2 || page.Items[0].Name != "Dune/Dune.mkv" || page.Items[1].Name != "Home videos/2019.mkv" || page.NextAfter != "Home videos/2019.mkv" || page.Total != 5 {
		t.Fatalf("Folders(after the second, two at a time) = %+v, next %q, total %d", page.Items, page.NextAfter, page.Total)
	}
	if candidates := page.Items[0].Candidates; len(candidates) != 2 || candidates[0].MediaID != 0 || candidates[1].MediaID == 0 {
		t.Errorf("candidates of Dune = %+v, want the film of 2021 said to be in the library", candidates)
	}
}

func TestFoldersRecognisesExternalIDsTagsInvertedArticlesAndIgnoresSystemFolders(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newFolderImporter(t)
	f.file(t, "Something Else [imdb-tt0078748].mkv", 1000)
	f.file(t, "Alien [1080p] [VOSTFR].mkv", 1000)
	f.file(t, "Matrix, The (1999).mkv", 1000)
	f.file(t, "@eaDir/thumb.mkv", 1000)
	f.file(t, "#recycle/old.mkv", 1000)

	page, err := f.importer.Folders(ctx, f.root.ID, core.MediaKindMovie, "", 0)
	if err != nil {
		t.Fatalf("Folders() error = %v", err)
	}
	if page.Total != 3 || len(page.Items) != 3 {
		t.Fatalf("Folders() = %d items, total %d; want 3 (system folders ignored)", len(page.Items), page.Total)
	}
	got := map[string]int64{}
	for _, item := range page.Items {
		if !item.Exact || len(item.Candidates) == 0 {
			t.Errorf("file %q = %+v; want exact match", item.Name, item)
			continue
		}
		got[item.Name] = item.Candidates[0].Title.TMDBID
	}
	want := map[string]int64{
		"Alien [1080p] [VOSTFR].mkv":          348,
		"Matrix, The (1999).mkv":              603,
		"Something Else [imdb-tt0078748].mkv": 348,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("matched = %v, want %v", got, want)
	}

	// Series folder carrying a TVDB identifier is resolved as well.
	seriesRoot, err := f.db.CreateRootFolder(ctx, func() core.RootFolder {
		rf, _ := core.NewRootFolder(t.TempDir(), []core.MediaKind{core.MediaKindSeries})
		return rf
	}())
	if err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(seriesRoot.Path, "Unknown Name {tvdb-81189}", "S01E01.mkv")
	if err := os.MkdirAll(filepath.Dir(target), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	seriesPage, err := f.importer.Folders(ctx, seriesRoot.ID, core.MediaKindSeries, "", 0)
	if err != nil || len(seriesPage.Items) != 1 || !seriesPage.Items[0].Exact || seriesPage.Items[0].Candidates[0].Title.TMDBID != 1396 {
		t.Fatalf("Folders(tvdb tag) = %+v, %v; want Breaking Bad exact", seriesPage.Items, err)
	}
}

func TestFoldersOfSeriesLeaveOutThoseThatHoldNoVideo(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newFolderImporter(t)
	f.file(t, "Breaking Bad/Season 01/Breaking.Bad.S01E01.mkv", 1000)
	// What a rename leaves behind in the old folder of a series: no video.
	f.file(t, "Loki/Season 01/.chapters/Loki - S01 E01_chapters.xml", 10)
	f.file(t, "Loki/theme.mp3", 10)
	f.file(t, "Loki/tvshow.nfo", 10)
	f.file(t, "Dark/.hidden/Dark.S01E01.mkv", 1000)
	f.file(t, "Dark/sample.mkv", 100)
	if err := os.MkdirAll(filepath.Join(f.root.Path, "Empty"), 0o750); err != nil {
		t.Fatal(err)
	}

	page, err := f.importer.Folders(ctx, f.root.ID, core.MediaKindSeries, "", 0)
	if err != nil {
		t.Fatalf("Folders() error = %v", err)
	}
	names := make([]string, 0, len(page.Items))
	for _, item := range page.Items {
		names = append(names, item.Name)
	}
	if want := []string{"Breaking Bad"}; !reflect.DeepEqual(names, want) || page.Total != 1 {
		t.Errorf("Folders() = %v, total %d; want %v, total 1", names, page.Total, want)
	}
}

func TestImportNewSeriesChoosesMatchingEpisodeGroup(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newFolderImporter(t)
	f.file(t, "Blue Lock/Season 1/Blue.Lock.S01E01.mkv", 1000)
	f.file(t, "Blue Lock/Season 2/Blue.Lock.S02E01.mkv", 1000)

	result, err := f.importer.Import(ctx, app.FolderImport{
		RootFolderID: f.root.ID, Folder: "Blue Lock", Kind: core.MediaKindSeries, TMDBID: 131041,
	})
	if err != nil {
		t.Fatalf("Import() error = %v", err)
	}
	if result.Media.EpisodeGroupID != "seasons" {
		t.Errorf("EpisodeGroupID = %q, want %q", result.Media.EpisodeGroupID, "seasons")
	}
	if len(result.Registered) != 2 || len(result.Skipped) != 0 {
		t.Errorf("Import() registered %+v, skipped %+v; want both seasons registered", result.Registered, result.Skipped)
	}
}

func TestFoldersErrors(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newFolderImporter(t)

	if _, err := f.importer.Folders(ctx, f.root.ID+1, core.MediaKindMovie, "", 0); !errors.Is(err, core.ErrRootFolderNotFound) {
		t.Errorf("Folders(unknown root folder) error = %v", err)
	}
	if _, err := f.importer.Folders(ctx, f.root.ID, "book", "", 0); !errors.Is(err, core.ErrInvalid) {
		t.Errorf("Folders(unknown kind) error = %v", err)
	}
	if _, err := f.importer.Folders(ctx, f.root.ID, core.MediaKindMovie, "", app.MaxFolderPageSize+1); !errors.Is(err, core.ErrInvalid) {
		t.Errorf("Folders(too many at a time) error = %v", err)
	}
	f.file(t, "Unreachable.mkv", 1000)
	if _, err := f.importer.Folders(ctx, f.root.ID, core.MediaKindMovie, "", 0); !errors.Is(err, core.ErrMetadataUnavailable) {
		t.Errorf("Folders(metadata source down) error = %v", err)
	}
	if err := os.RemoveAll(f.root.Path); err != nil {
		t.Fatal(err)
	}
	if _, err := f.importer.Folders(ctx, f.root.ID, core.MediaKindMovie, "", 0); !errors.Is(err, core.ErrFolderNotFound) {
		t.Errorf("Folders(root folder gone from the disk) error = %v", err)
	}
}

func TestImportAFilmVideoFileLeavesItAlone(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newFolderImporter(t)
	const film = "The Matrix (1999)/The.Matrix.1999.1080p.BluRay.x264-GRP.mkv"
	f.file(t, film, 5000)
	f.file(t, "The Matrix (1999)/Extras/Making of.mkv", 100)
	f.file(t, "The Matrix (1999)/The.Matrix.1999.fr.srt", 10)
	before := f.onDisk(t)

	result, err := f.importer.Import(ctx, app.FolderImport{RootFolderID: f.root.ID, Folder: film, Kind: core.MediaKindMovie, TMDBID: 603})
	if err != nil {
		t.Fatalf("Import() error = %v", err)
	}
	if !result.Created || len(result.Registered) != 1 || result.Registered[0].Path != film || result.Registered[0].Quality != core.QualityBluray1080p {
		t.Fatalf("Import() = created %v, %+v; want the film registered where it is", result.Created, result.Registered)
	}
	if len(result.Skipped) != 0 {
		t.Errorf("Import() skipped %+v, want only the video file read", result.Skipped)
	}
	// Nothing is done by itself unless asked.
	media := result.Media
	if media.Monitored || media.Versions[0].RootFolderID != f.root.ID {
		t.Errorf("media = monitored %v, root folder %d; want not monitored, kept in the folder it was found in", media.Monitored, media.Versions[0].RootFolderID)
	}
	if len(media.Files) != 1 || media.Files[0].Path != film || media.Files[0].Size != 5000 || media.Files[0].RootFolderID != f.root.ID {
		t.Errorf("held files = %+v", media.Files)
	}
	if after := f.onDisk(t); !reflect.DeepEqual(after, before) {
		t.Errorf("files on disk = %v, want them untouched: %v", after, before)
	}
	events, err := f.db.Events(ctx, media.ID, 0, 10)
	if err != nil || len(events) != 1 || events[0].Kind != core.EventImported || events[0].Message != film {
		t.Errorf("history = %+v, %v; want the import of the film", events, err)
	}

	// Asked again, it changes nothing.
	again, err := f.importer.Import(ctx, app.FolderImport{
		RootFolderID: f.root.ID, Folder: film, Kind: core.MediaKindMovie, TMDBID: 603, Monitoring: core.ImportMonitorAll,
	})
	if err != nil || again.Created || again.Media.ID != media.ID || again.Media.Monitored || len(again.Media.Files) != 1 {
		t.Errorf("Import() again = %+v, %v; want the same media, as it was", again, err)
	}
}

func TestImportAFilmThatIsInNoFolder(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newFolderImporter(t)
	const film = "The.Matrix.Reloaded.2003.720p.WEB-DL.mkv"
	f.file(t, film, 3000)

	result, err := f.importer.Import(ctx, app.FolderImport{
		RootFolderID: f.root.ID, Folder: film, Kind: core.MediaKindMovie, TMDBID: 604, Monitoring: core.ImportMonitorExisting,
	})
	if err != nil {
		t.Fatalf("Import() error = %v", err)
	}
	if len(result.Registered) != 1 || result.Registered[0].Path != film || result.Registered[0].Quality != core.QualityWebDL720p {
		t.Fatalf("Import() = %+v, want the file registered under its own name", result.Registered)
	}
	if !result.Media.Monitored || !result.Media.Units[0].Monitored {
		t.Errorf("media = %+v, want the film monitored for something better", result.Media)
	}
}

func TestImportASeriesFolder(t *testing.T) {
	t.Parallel()
	f := newFolderImporter(t)
	f.file(t, "Breaking Bad/Season 1/Breaking Bad - S01E01 - Pilot WEBDL-1080p.mkv", 1000)
	f.file(t, "Breaking Bad/Season 1/Breaking.Bad.S01E02.720p.HDTV.mkv", 1000)
	f.file(t, "Breaking Bad/Season 1/Breaking.Bad.S01E09.720p.HDTV.mkv", 1000)

	// The units in order: S00, S00E01, S01, S01E01, S01E02, S01E03.
	tests := []struct {
		monitoring core.ImportMonitoring
		wantMedia  bool
		wantUnits  []bool
	}{
		{"", false, []bool{false, false, true, true, true, true}},
		{core.ImportMonitorExisting, true, []bool{false, false, false, true, true, false}},
		{core.ImportMonitorAll, true, []bool{false, false, true, true, true, true}},
	}
	for _, tt := range tests {
		t.Run("monitoring "+string(tt.monitoring), func(t *testing.T) {
			t.Parallel()
			ctx := context.Background()
			// Each case has its own library over the same folder.
			own := newFolderImporter(t)
			folder, err := core.NewRootFolder(f.root.Path, nil)
			if err != nil {
				t.Fatal(err)
			}
			if own.root, err = own.db.CreateRootFolder(ctx, folder); err != nil {
				t.Fatal(err)
			}

			result, err := own.importer.Import(ctx, app.FolderImport{
				RootFolderID: own.root.ID, Folder: "Breaking Bad", Kind: core.MediaKindSeries, TMDBID: 1396, Monitoring: tt.monitoring,
			})
			if err != nil {
				t.Fatalf("Import() error = %v", err)
			}
			if len(result.Registered) != 2 || result.Registered[0].Quality != core.QualityWebDL1080p || result.Registered[1].Quality != core.QualityHDTV720p {
				t.Fatalf("Import() registered %+v, want the two episodes the series has", result.Registered)
			}
			if len(result.Skipped) != 1 || result.Skipped[0].Reason != core.SkipNoUnit {
				t.Errorf("Import() skipped %+v, want the episode 9 the series does not have", result.Skipped)
			}
			units := make([]bool, 0, len(result.Media.Units))
			for _, unit := range result.Media.Units {
				units = append(units, unit.Monitored)
			}
			if result.Media.Monitored != tt.wantMedia || !reflect.DeepEqual(units, tt.wantUnits) {
				t.Errorf("monitoring = media %v, units %v; want media %v, units %v", result.Media.Monitored, units, tt.wantMedia, tt.wantUnits)
			}
			// Only what is missing and asked for is looked for.
			targets := result.Media.SearchTargets(result.Media.Versions[0].ID, nil, now, 10)
			if wantTargets := tt.monitoring == core.ImportMonitorAll; (len(targets) > 0) != wantTargets {
				t.Errorf("SearchTargets() = %+v, want some: %v", targets, wantTargets)
			}
		})
	}
}

func TestImportAFolderForATitleTheLibraryHas(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newFolderImporter(t)
	f.file(t, "Dune (2021)/Dune.2021.1080p.BluRay.mkv", 2000)
	f.file(t, "Dune 4K/Dune.2021.2160p.BluRay.mkv", 4000)

	first, err := f.importer.Import(ctx, app.FolderImport{
		RootFolderID: f.root.ID, Folder: "Dune (2021)/Dune.2021.1080p.BluRay.mkv", Kind: core.MediaKindMovie, TMDBID: 438631, Monitoring: core.ImportMonitorAll,
	})
	if err != nil {
		t.Fatalf("Import() error = %v", err)
	}

	// A second file of the same film does not take the place of the first.
	second, err := f.importer.Import(ctx, app.FolderImport{
		RootFolderID: f.root.ID, Folder: "Dune 4K/Dune.2021.2160p.BluRay.mkv", Kind: core.MediaKindMovie, TMDBID: 438631,
	})
	if err != nil {
		t.Fatalf("Import() error = %v", err)
	}
	if second.Created || second.Media.ID != first.Media.ID || len(second.Registered) != 0 {
		t.Fatalf("Import(second file) = %+v, want nothing registered for the media there is", second)
	}
	if len(second.Skipped) != 1 || second.Skipped[0].Reason != core.SkipHeld {
		t.Errorf("Import(second file) skipped %+v, want the film said to be held already", second.Skipped)
	}
	if !second.Media.Monitored || len(second.Media.Files) != 1 || second.Media.Files[0].Path != "Dune (2021)/Dune.2021.1080p.BluRay.mkv" {
		t.Errorf("media = %+v, want it as the first import left it", second.Media)
	}
}

func TestImportAFolderErrors(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newFolderImporter(t)
	f.file(t, "The Matrix (1999)/film.mkv", 1000)
	f.file(t, "notes.txt", 10)
	valid := app.FolderImport{RootFolderID: f.root.ID, Folder: "The Matrix (1999)/film.mkv", Kind: core.MediaKindMovie, TMDBID: 603}

	tests := []struct {
		name   string
		change func(*app.FolderImport)
		want   error
	}{
		{"an unknown kind", func(r *app.FolderImport) { r.Kind = "book" }, core.ErrInvalid},
		{"no title", func(r *app.FolderImport) { r.TMDBID = 0 }, core.ErrInvalid},
		{"an unknown monitoring", func(r *app.FolderImport) { r.Monitoring = "upgrade" }, core.ErrInvalid},
		{"a path out of the root folder", func(r *app.FolderImport) { r.Folder = "../elsewhere.mkv" }, core.ErrInvalid},
		{"a folder for a movie", func(r *app.FolderImport) { r.Folder = "The Matrix (1999)" }, core.ErrInvalid},
		{"a non-video file for a movie", func(r *app.FolderImport) { r.Folder = "notes.txt" }, core.ErrInvalid},
		{"an extra folder for a movie", func(r *app.FolderImport) { r.Folder = "Extras/film.mkv" }, core.ErrInvalid},
		{"a path into a folder for a series", func(r *app.FolderImport) {
			r.Kind, r.TMDBID, r.Folder = core.MediaKindSeries, 1396, "Breaking Bad/S01E01.mkv"
		}, core.ErrInvalid},
		{"the trash", func(r *app.FolderImport) { r.Folder = fileops.TrashFolder + "/old.mkv" }, core.ErrInvalid},
		{"no folder", func(r *app.FolderImport) { r.Folder = "" }, core.ErrInvalid},
		{"an unknown root folder", func(r *app.FolderImport) { r.RootFolderID++ }, core.ErrRootFolderNotFound},
		{"a file that is not there", func(r *app.FolderImport) { r.Folder = "Absent.mkv" }, core.ErrFolderNotFound},
		{"a title the source does not know", func(r *app.FolderImport) { r.TMDBID = 999 }, core.ErrTitleNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			request := valid
			tt.change(&request)
			if _, err := f.importer.Import(ctx, request); !errors.Is(err, tt.want) {
				t.Errorf("Import() error = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestImportDryRunCountsWhatWouldBeTakenAndWritesNothing(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newFolderImporter(t)
	f.file(t, "Breaking Bad/Season 1/Breaking.Bad.S01E01.720p.HDTV.mkv", 1000)
	f.file(t, "Breaking Bad/Season 1/Breaking.Bad.S01E02.720p.HDTV.mkv", 1000)
	request := app.FolderImport{RootFolderID: f.root.ID, Folder: "Breaking Bad", Kind: core.MediaKindSeries, TMDBID: 1396, DryRun: true}

	// A title the library does not have is not added by a dry run.
	if result, err := f.importer.Import(ctx, request); err != nil || result.Created || len(result.Registered) != 0 {
		t.Fatalf("Import(dry run, unknown title) = %+v, %v, want nothing", result, err)
	}

	request.DryRun = false
	request.Monitoring = core.ImportMonitorNone
	if _, err := f.importer.Import(ctx, app.FolderImport{RootFolderID: f.root.ID, Folder: "Breaking Bad", Kind: core.MediaKindSeries, TMDBID: 1396}); err != nil {
		t.Fatal(err)
	}
	f.file(t, "Breaking Bad/Season 1/Breaking.Bad.S01E03.720p.HDTV.mkv", 1000)

	request.DryRun = true
	result, err := f.importer.Import(ctx, request)
	if err != nil || len(result.Registered) != 1 || result.Registered[0].Units[0].EpisodeNumber != 3 {
		t.Fatalf("Import(dry run) = %+v, %v, want only the third episode", result.Registered, err)
	}
	if len(result.Media.Files) != 2 {
		t.Errorf("media holds %d files after a dry run, want the 2 of the first import", len(result.Media.Files))
	}
}

func TestImportASeriesFolderWhoseFilesNumberOnlyTheirEpisode(t *testing.T) {
	t.Parallel()
	f := newFolderImporter(t)
	// The season comes from the folder; the files say only their episode.
	f.file(t, "Breaking Bad/Saison 1/01 - Pilote.mkv", 1000)
	f.file(t, "Breaking Bad/Saison 1/Breaking Bad - Episode 2.mkv", 1000)
	f.file(t, "Breaking Bad/Specials/Breaking.Bad.E01.mkv", 1000)
	// Without a season folder, a number opening the name says nothing.
	f.file(t, "Breaking Bad/03 - Extrait.mkv", 1000)

	result, err := f.importer.Import(context.Background(), app.FolderImport{
		RootFolderID: f.root.ID, Folder: "Breaking Bad", Kind: core.MediaKindSeries, TMDBID: 1396,
	})
	if err != nil {
		t.Fatalf("Import() error = %v", err)
	}
	got := map[string][2]int{}
	for _, registered := range result.Registered {
		for _, unit := range registered.Units {
			got[registered.Path] = [2]int{unit.SeasonNumber, unit.EpisodeNumber}
		}
	}
	want := map[string][2]int{
		"Breaking Bad/Saison 1/01 - Pilote.mkv":              {1, 1},
		"Breaking Bad/Saison 1/Breaking Bad - Episode 2.mkv": {1, 2},
		"Breaking Bad/Specials/Breaking.Bad.E01.mkv":         {0, 1},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Import() registered %v, want %v", got, want)
	}
	if len(result.Skipped) != 1 || result.Skipped[0].Path != "03 - Extrait.mkv" {
		t.Errorf("Import() skipped %+v, want the file with no season", result.Skipped)
	}
}

// libraryOf adds a title of the catalogue to the library of a fixture,
// with nothing held and kept in its root folder.
func (f folderFixture) libraryOf(t *testing.T, kind core.MediaKind, tmdbID int64) core.Media {
	t.Helper()
	ctx := context.Background()

	meta, err := existingTitles.Title(ctx, kind, tmdbID)
	if err != nil {
		t.Fatal(err)
	}
	media, err := core.NewMedia(meta, now)
	if err != nil {
		t.Fatal(err)
	}
	for i := range media.Versions {
		media.Versions[i].RootFolderID = f.root.ID
	}
	created, err := f.db.CreateMedia(ctx, media)
	if err != nil {
		t.Fatal(err)
	}

	return created
}

// rescan is the rescan of a fixture, over the real disk and importer.
func (f folderFixture) rescan() *app.LibraryRescan {
	return app.NewLibraryRescan(f.db, rescanFolders{f.root}, fileops.Dirs{}, f.importer, nil, nil)
}

func TestRescanTakesTheFilesOfEveryFolderOfAMedia(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newFolderImporter(t)
	f.libraryOf(t, core.MediaKindSeries, 1396)
	// Two folders of the same title, as two tools left them.
	f.file(t, "Breaking Bad/Season 1/Breaking Bad - S01E01 - Pilot.mkv", 1000)
	f.file(t, "Breaking Bad (2008)/Season 01/Breaking.Bad.S01E02.720p.HDTV.mkv", 1000)
	f.file(t, "Breaking Bad (2008)/Season 01/Breaking Bad - Making of.mkv", 1000)

	report, err := f.rescan().Rescan(ctx, app.RescanRequest{})
	if err != nil {
		t.Fatalf("Rescan() error = %v", err)
	}
	if report.FilesLinked != 2 || len(report.MediaLinked) != 1 || report.MediaLinked[0].Files != 2 {
		t.Errorf("Rescan() linked %d files, %+v; want one from each folder", report.FilesLinked, report.MediaLinked)
	}
	// The video that is no episode is said, with where it is.
	want := []app.RescanUnmatched{{
		MediaID: report.MediaLinked[0].MediaID, Kind: core.MediaKindSeries, Title: "Breaking Bad", Folder: "Breaking Bad (2008)",
		Videos: 1, Examples: []string{"Breaking Bad (2008)/Season 01/Breaking Bad - Making of.mkv"},
	}}
	if !reflect.DeepEqual(report.MediaUnmatched, want) {
		t.Errorf("Rescan() unmatched %+v\nwant %+v", report.MediaUnmatched, want)
	}
	if report.Series != 1 || report.Movies != 0 {
		t.Errorf("Rescan() counts %d series, %d films; want the one series", report.Series, report.Movies)
	}
}

func TestAFullImportBringsInEveryFolderItCanTellTheTitleOf(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newFolderImporter(t)
	// In the library under its title, on disk under another name, and
	// followed by nothing: a plain rescan sees no folder of it.
	series := f.libraryOf(t, core.MediaKindSeries, 1396)
	if err := f.db.SetMediaMonitored(ctx, series.ID, false); err != nil {
		t.Fatal(err)
	}
	f.file(t, "Breaking/Season 1/Breaking Bad - S01E01 - Pilot.mkv", 1000)
	// Not in the library: a film told by its title and year, twice.
	f.file(t, "The Matrix (1999)/The.Matrix.1999.1080p.BluRay.x264-GRP.mkv", 1000)
	f.file(t, "The.Matrix.1999.720p.WEB-DL.x264-GRP.mkv", 1000)
	f.file(t, "Dune (1984)/Dune.1984.1080p.BluRay.x264-GRP.mkv", 1000)
	// Two films go by that name and nothing tells which.
	f.file(t, "Dune/Dune.mkv", 1000)
	f.file(t, "Nothing Like It/movie.mkv", 1000)
	// A folder with only an nfo is ignored completely.
	f.file(t, "JustNfo/readme.nfo", 100)

	plain, err := f.rescan().Rescan(ctx, app.RescanRequest{})
	if err != nil {
		t.Fatalf("Rescan() error = %v", err)
	}
	if len(plain.MediaRemoved) != 1 || len(plain.TitlesAdded) != 0 {
		t.Fatalf("Rescan() = %+v; a plain rescan finds no folder for the series and adds nothing", plain)
	}

	full := app.RescanRequest{AddTitles: true}
	preview, err := f.rescan().Rescan(ctx, full)
	if err != nil {
		t.Fatalf("Rescan(preview) error = %v", err)
	}
	if len(preview.MediaRemoved) != 0 || preview.FilesLinked != 1 || len(preview.MediaLinked) != 1 || preview.MediaLinked[0].MediaID != series.ID {
		t.Errorf("preview kept %+v, linked %+v; want the series kept with the file of its folder", preview.MediaRemoved, preview.MediaLinked)
	}
	added := map[string][]string{}
	for _, title := range preview.TitlesAdded {
		added[titleWithYear(title.Title, title.Year)] = title.Folders
		if !title.Exact || title.MediaID != 0 {
			t.Errorf("preview added %+v: want an exact title, not added yet", title)
		}
	}
	wantAdded := map[string][]string{
		"Dune (1984)":       {"Dune (1984)/Dune.1984.1080p.BluRay.x264-GRP.mkv"},
		"The Matrix (1999)": {"The Matrix (1999)/The.Matrix.1999.1080p.BluRay.x264-GRP.mkv", "The.Matrix.1999.720p.WEB-DL.x264-GRP.mkv"},
	}
	if !reflect.DeepEqual(added, wantAdded) {
		t.Errorf("preview added %v, want %v", added, wantAdded)
	}
	unresolved := map[string]app.UnresolvedReason{}
	for _, folder := range preview.FoldersUnresolved {
		unresolved[folder.Folder] = folder.Reason
	}
	if want := map[string]app.UnresolvedReason{"Dune/Dune.mkv": app.UnresolvedUncertain, "Nothing Like It/movie.mkv": app.UnresolvedNotFound}; !reflect.DeepEqual(unresolved, want) {
		t.Errorf("preview left %v, want %v", unresolved, want)
	}
	if preview.Movies != 2 || preview.Series != 1 {
		t.Errorf("preview counts %d films, %d series; want 2 and 1", preview.Movies, preview.Series)
	}
	held, err := f.db.ListMedia(ctx, "", "", 0, 10)
	if err != nil || len(held) != 1 {
		t.Fatalf("after a preview the library holds %d media, %v; want it unchanged", len(held), err)
	}

	full.Apply = true
	report, err := f.rescan().Rescan(ctx, full)
	if err != nil {
		t.Fatalf("Rescan(apply) error = %v", err)
	}
	for _, title := range report.TitlesAdded {
		if title.MediaID == 0 || title.Files != 1 {
			t.Errorf("added %+v: want a media holding one file", title)
		}
	}
	held, err = f.db.ListMedia(ctx, "", "", 0, 10)
	if err != nil || len(held) != 3 {
		t.Fatalf("the library holds %d media, %v; want the series and two films", len(held), err)
	}
	for _, media := range held {
		if media.Monitored || len(media.Files) == 0 {
			t.Errorf("media %q: monitored %v, %d files; want it unmonitored, with its files", media.Title, media.Monitored, len(media.Files))
		}
	}
	if report.Movies != 2 || report.Series != 1 {
		t.Errorf("report counts %d films, %d series; want 2 and 1", report.Movies, report.Series)
	}
}

func titleWithYear(title string, year int) string {
	return title + " (" + strconv.Itoa(year) + ")"
}

func TestAFullImportOfAMovieRootScansVideoFilesNotFolders(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newFolderImporter(t)
	movieRoot, err := f.db.CreateRootFolder(ctx, func() core.RootFolder {
		rf, _ := core.NewRootFolder(t.TempDir(), []core.MediaKind{core.MediaKindMovie})
		return rf
	}())
	if err != nil {
		t.Fatal(err)
	}
	write := func(rel string, size int) {
		target := filepath.Join(movieRoot.Path, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(target), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(target, make([]byte, size), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("Action/The.Matrix.1999.1080p.mkv", 1000)
	write("Action/Dune.2021.1080p.mp4", 1000)
	write("JustNfo/readme.nfo", 100)
	write("Extras/Making.of.mkv", 1000)
	write("sample.mkv", 100)

	rescan := app.NewLibraryRescan(f.db, rescanFolders{movieRoot}, fileops.Dirs{}, f.importer, nil, nil)
	report, err := rescan.Rescan(ctx, app.RescanRequest{Apply: true, AddTitles: true})
	if err != nil {
		t.Fatalf("Rescan() error = %v", err)
	}
	if len(report.FoldersUnresolved) != 0 {
		t.Errorf("FoldersUnresolved = %+v, want folders with no video or extras ignored", report.FoldersUnresolved)
	}
	if report.Movies != 2 || len(report.TitlesAdded) != 2 {
		t.Fatalf("Rescan() = %+v, want both movies from Action/ added individually", report)
	}
}

func TestAFolderOfATitleTheLibraryHasSaysWhereItIsAndWhatItWouldBring(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newFolderImporter(t)
	f.file(t, "Breaking Bad (2008)/Season 1/Breaking Bad - S01E01 - Pilot WEBDL-1080p.mkv", 1000)
	f.file(t, "Breaking Bad (2008)/Season 1/Breaking.Bad.S01E02.720p.HDTV.mkv", 1000)
	if _, err := f.importer.Import(ctx, app.FolderImport{
		RootFolderID: f.root.ID, Folder: "Breaking Bad (2008)", Kind: core.MediaKindSeries, TMDBID: 1396,
	}); err != nil {
		t.Fatalf("Import() error = %v", err)
	}
	// Another copy of the series: two episodes the library holds, one it
	// lacks. And a copy that brings nothing.
	f.file(t, "Breaking Bad/S01/Breaking.Bad.S01E01.1080p.BluRay.mkv", 1000)
	f.file(t, "Breaking Bad/S01/Breaking.Bad.S01E02.1080p.BluRay.mkv", 1000)
	f.file(t, "Breaking Bad/S01/Breaking.Bad.S01E03.1080p.BluRay.mkv", 1000)
	f.file(t, "Breaking Bad [DVD]/Breaking.Bad.S01E01.480p.DVD.mkv", 1000)
	// A folder whose videos are read as no episode of the title.
	f.file(t, "Breaking Bad [Bonus]/Making of.mkv", 1000)
	f.file(t, "Breaking Bad [Bonus]/Bloopers.mkv", 1000)
	f.file(t, "Breaking Bad [Bonus]/Interview.mkv", 1000)
	f.file(t, "Breaking Bad [Bonus]/Trailer.mkv", 1000)
	f.file(t, "Breaking Bad [Bonus]/Breaking Bad.nfo", 10)

	page, err := f.importer.Folders(ctx, f.root.ID, core.MediaKindSeries, "", 0)
	if err != nil {
		t.Fatalf("Folders() error = %v", err)
	}
	previews := map[string]app.FolderPreview{}
	for _, folder := range page.Items {
		for _, candidate := range folder.Candidates {
			if candidate.MediaID == 0 && candidate.Preview != nil {
				t.Errorf("%s: a title the library lacks has a preview %+v", folder.Name, candidate.Preview)
			}
			if candidate.Preview != nil {
				previews[folder.Name] = *candidate.Preview
			}
		}
	}
	want := map[string]app.FolderPreview{
		"Breaking Bad":       {MediaFolder: "Breaking Bad (2008)", Brings: 1, Held: 2},
		"Breaking Bad [DVD]": {MediaFolder: "Breaking Bad (2008)", Held: 1},
		// Four videos left out, three named; the .nfo is no video.
		"Breaking Bad [Bonus]": {MediaFolder: "Breaking Bad (2008)", Skipped: 4, SkippedFiles: []core.SkippedFile{
			{Path: "Bloopers.mkv", Reason: core.SkipNoUnit},
			{Path: "Interview.mkv", Reason: core.SkipNoUnit},
			{Path: "Making of.mkv", Reason: core.SkipNoUnit},
		}},
	}
	if !reflect.DeepEqual(previews, want) {
		t.Errorf("previews = %+v, want %+v", previews, want)
	}
	if files, err := f.db.MediaFilesAt(ctx, f.root.ID, "Breaking Bad/S01/Breaking.Bad.S01E03.1080p.BluRay.mkv"); err != nil || files != 0 {
		t.Errorf("MediaFilesAt(the episode a preview counts) = %d, %v; want none held: a preview writes nothing", files, err)
	}
}
