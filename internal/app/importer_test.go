package app_test

import (
	"context"
	"errors"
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
	"github.com/Tsuky44/sorraa/internal/store"
)

// storedLibrary reads media from the store, with the profile each version
// follows, as the library use cases do.
type storedLibrary struct{ db *store.Store }

func (l storedLibrary) Media(ctx context.Context, id int64) (core.Media, error) {
	media, err := l.db.Media(ctx, id)
	if err != nil {
		return core.Media{}, err
	}
	profiles, err := l.db.QualityProfiles(ctx)
	if err != nil {
		return core.Media{}, err
	}

	return media.WithProfiles(profiles), nil
}

// importFixture is an importer over a real store and real files: a folder
// of downloads the client calls /remote, and a root folder.
type importFixture struct {
	importer  *app.Importer
	db        *store.Store
	downloads string
	library   string
	root      core.RootFolder
	now       time.Time
}

func newImporter(t *testing.T) importFixture {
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
	f := importFixture{db: db, downloads: filepath.Join(t.TempDir(), "downloads"), library: filepath.Join(t.TempDir(), "library")}
	f.now = time.Date(2026, 10, 9, 12, 0, 0, 0, time.UTC)
	for _, dir := range []string{f.downloads, f.library} {
		if err := os.MkdirAll(dir, 0o750); err != nil {
			t.Fatal(err)
		}
	}
	folder, err := core.NewRootFolder(f.library, nil)
	if err != nil {
		t.Fatal(err)
	}
	if f.root, err = db.CreateRootFolder(ctx, folder); err != nil {
		t.Fatal(err)
	}
	client, err := core.NewDownloadClient(core.DownloadClientDraft{Name: "qBit", Kind: core.DownloadClientQBittorrent, URL: "http://localhost:8080"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.CreateDownloadClient(ctx, client); err != nil {
		t.Fatal(err)
	}
	mapping, err := core.NewPathMapping(1, "/remote", f.downloads)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.CreatePathMapping(ctx, mapping); err != nil {
		t.Fatal(err)
	}

	now := func() time.Time { return f.now }
	files := fileops.New(db, now)
	f.importer = app.NewImporter(db, db, storedLibrary{db}, db, db, files, now, slog.New(slog.NewTextHandler(io.Discard, nil)))

	return f
}

// media adds a title to the library, its version kept in the root folder.
func (f importFixture) media(t *testing.T, meta core.TitleMetadata) core.Media {
	t.Helper()

	media, err := core.NewMedia(meta, f.now)
	if err != nil {
		t.Fatal(err)
	}
	media.Versions[0].RootFolderID = f.root.ID
	created, err := f.db.CreateMedia(context.Background(), media)
	if err != nil {
		t.Fatal(err)
	}

	return created
}

// completed records a grab whose download the client says is complete at
// the remote path given, taken as the engine takes one: weighed against the
// file the version holds for its unit now.
func (f importFixture) completed(t *testing.T, media core.Media, unitID int64, release, remotePath string) core.Grab {
	t.Helper()

	choice := core.Choice{Trigger: core.TriggerSearch, Decision: core.Decision{Quality: app.ReadReleaseName(release).Quality()}}
	now, err := storedLibrary{f.db}.Media(context.Background(), media.ID)
	if err != nil {
		t.Fatal(err)
	}
	if file, found := now.FileOf(unitID, media.Versions[0].ID); found {
		held := file.Held()
		choice.Held = &held
	}

	return f.taken(t, media, unitID, release, remotePath, &choice)
}

// taken is completed for a grab that kept the choice given; none for a grab
// made before a choice was kept.
func (f importFixture) taken(t *testing.T, media core.Media, unitID int64, release, remotePath string, choice *core.Choice) core.Grab {
	t.Helper()
	ctx := context.Background()

	grab, err := f.db.CreateGrab(ctx, core.Grab{
		MediaID: media.ID, UnitID: unitID, VersionID: media.Versions[0].ID, IndexerID: 1, Indexer: "Tracker", DownloadClientID: 1, DownloadClient: "qBit",
		ReleaseName: release, Protocol: core.DownloadTorrent, DownloadID: release, Status: core.GrabSent, GrabbedAt: f.now, Choice: choice,
	})
	if err != nil {
		t.Fatal(err)
	}
	grab.Status, grab.Progress, grab.DownloadPath, grab.UpdatedAt = core.GrabCompleted, 1, remotePath, f.now
	if err := f.db.UpdateGrabState(ctx, grab); err != nil {
		t.Fatal(err)
	}

	return grab
}

func (f importFixture) download(t *testing.T, relative string, size int) {
	t.Helper()

	target := filepath.Join(f.downloads, filepath.FromSlash(relative))
	if err := os.MkdirAll(filepath.Dir(target), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte(strings.Repeat("x", size)), 0o600); err != nil {
		t.Fatal(err)
	}
}

func (f importFixture) inLibrary(relative string) bool {
	_, err := os.Stat(filepath.Join(f.library, filepath.FromSlash(relative)))

	return err == nil
}

func TestImportAFilmThenItsUpgrade(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newImporter(t)
	film := f.media(t, core.TitleMetadata{Kind: core.MediaKindMovie, TMDBID: 603, Title: "The Matrix", ReleaseDate: time.Date(1999, 3, 31, 0, 0, 0, 0, time.UTC)})

	const release = "The.Matrix.1999.1080p.BluRay.x264-GRP"
	f.download(t, release+"/the.matrix.1999.1080p.bluray.x264-grp.mkv", 5000)
	f.download(t, release+"/sample/sample.mkv", 100)
	f.download(t, release+"/the.matrix.nfo", 10)
	grab := f.completed(t, film, film.Units[0].ID, release, "/remote/"+release)

	result, err := f.importer.Import(ctx, grab.ID)
	if err != nil {
		t.Fatalf("Import() error = %v", err)
	}
	const first = "The Matrix (1999) Bluray-1080p.mkv"
	if result.Grab.Status != core.GrabImported || len(result.Imported) != 1 || result.Imported[0].Path != first || len(result.Skipped) != 2 {
		t.Fatalf("Import() = %+v; want the film imported under its name, the sample and the nfo left", result)
	}
	if !f.inLibrary(first) {
		t.Errorf("the library does not hold %q", first)
	}
	// The download is whole: a torrent keeps seeding.
	if _, err := os.Stat(filepath.Join(f.downloads, release, "the.matrix.1999.1080p.bluray.x264-grp.mkv")); err != nil {
		t.Errorf("the download lost its file: %v", err)
	}

	held, err := storedLibrary{f.db}.Media(ctx, film.ID)
	if err != nil {
		t.Fatal(err)
	}
	file, found := held.FileOf(film.Units[0].ID, film.Versions[0].ID)
	if !found || file.Path != first || file.Quality != core.QualityBluray1080p || file.Size != 5000 || file.ReleaseName != release || file.GrabID != grab.ID {
		t.Errorf("the version holds %+v (%v); want the Bluray 1080p file of the grab", file, found)
	}
	if status := held.Evaluate(f.now).Units[0].Status; status != core.UnitStatusDownloaded {
		t.Errorf("the film is %q, want downloaded", status)
	}

	// Importing again what is imported is refused, not redone.
	if _, err := f.importer.Import(ctx, grab.ID); !errors.Is(err, core.ErrGrabNotImportable) {
		t.Errorf("Import() again error = %v, want %v", err, core.ErrGrabNotImportable)
	}

	// A better release: the new file comes in, the old one goes to the
	// trash, nothing is deleted.
	const upgrade = "The.Matrix.1999.2160p.UHD.BluRay.REMUX.HEVC-GRP"
	f.download(t, upgrade+".mkv", 9000)
	better := f.completed(t, film, film.Units[0].ID, upgrade, "/remote/"+upgrade+".mkv")
	result, err = f.importer.Import(ctx, better.ID)
	if err != nil {
		t.Fatalf("Import(upgrade) error = %v", err)
	}
	const second = "The Matrix (1999) Remux-2160p.mkv"
	if len(result.Imported) != 1 || result.Imported[0].Path != second || result.Imported[0].Replaced != ".sorraa-trash/2026-10-09/The Matrix (1999) Bluray-1080p.mkv" {
		t.Fatalf("Import(upgrade) = %+v; want the remux in, the Bluray in the trash", result.Imported)
	}
	if !f.inLibrary(second) || f.inLibrary(first) || !f.inLibrary(result.Imported[0].Replaced) {
		t.Errorf("after the upgrade: new file %v, old file in place %v, old file in the trash %v; want true, false, true",
			f.inLibrary(second), f.inLibrary(first), f.inLibrary(result.Imported[0].Replaced))
	}
	held, err = f.db.Media(ctx, film.ID)
	if err != nil || len(held.Files) != 1 || held.Files[0].Quality != core.QualityRemux2160p || held.Files[0].GrabID != better.ID {
		t.Errorf("the version holds %+v, %v; want the one remux file", held.Files, err)
	}
}

func TestImportASeasonPack(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newImporter(t)
	series := f.media(t, core.TitleMetadata{
		Kind: core.MediaKindSeries, TMDBID: 1396, Title: "Breaking Bad", ReleaseDate: time.Date(2008, 1, 20, 0, 0, 0, 0, time.UTC),
		Seasons: []core.SeasonMetadata{{Number: 1, Title: "Season 1", Episodes: []core.EpisodeMetadata{
			{Number: 1, Title: "Pilot"}, {Number: 2, Title: "Cat's in the Bag..."}, {Number: 3, Title: "...And the Bag's in the River"},
		}}},
	})

	const release = "Breaking.Bad.S01.720p.WEB-DL.H264-GRP"
	f.download(t, release+"/Breaking.Bad.S01E01.720p.WEB-DL.H264-GRP.mkv", 1000)
	f.download(t, release+"/Breaking.Bad.S01E02E03.720p.WEB-DL.H264-GRP.mkv", 2000)
	f.download(t, release+"/Breaking.Bad.S01E07.720p.WEB-DL.H264-GRP.mkv", 1000)
	grab := f.completed(t, series, series.Units[0].ID, release, "/remote/"+release)

	result, err := f.importer.Import(ctx, grab.ID)
	if err != nil {
		t.Fatalf("Import() error = %v", err)
	}
	want := []string{
		"Breaking Bad (2008)/Season 01/Breaking Bad - S01E01 - Pilot WEB-DL-720p.mkv",
		"Breaking Bad (2008)/Season 01/Breaking Bad - S01E02-E03 - Cat's in the Bag + And the Bag's in the River WEB-DL-720p.mkv",
	}
	if len(result.Imported) != 2 || result.Imported[0].Path != want[0] || result.Imported[1].Path != want[1] {
		t.Fatalf("Import() = %+v\nwant %v", result.Imported, want)
	}
	// The episode the series does not have is left, and said.
	if len(result.Skipped) != 1 || result.Skipped[0].Reason != core.SkipNoUnit {
		t.Errorf("Import() skipped %+v, want the episode 7 the series does not have", result.Skipped)
	}
	held, err := f.db.Media(ctx, series.ID)
	if err != nil || len(held.Files) != 3 {
		t.Fatalf("the version holds %+v, %v; want a file for each of the three episodes", held.Files, err)
	}
	for _, file := range held.Files {
		if file.Quality != core.QualityWebDL720p || !f.inLibrary(file.Path) {
			t.Errorf("held file %+v: want a WEB-DL 720p file that is in the library", file)
		}
	}
	// The grab says how far the import came: both files, all their bytes.
	grabs, err := f.db.Grabs(ctx, series.ID, 0, false, 10)
	if err != nil || len(grabs) != 1 {
		t.Fatalf("Grabs() = %+v, %v; want the one grab", grabs, err)
	}
	if want := (core.ImportProgress{Files: 2, FilesDone: 2, Bytes: 3000, BytesDone: 3000}); grabs[0].Import != want {
		t.Errorf("import progress = %+v, want %+v", grabs[0].Import, want)
	}
}

func TestAnImportThatCannotBeDoneSaysWhy(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newImporter(t)
	film := f.media(t, core.TitleMetadata{Kind: core.MediaKindMovie, TMDBID: 603, Title: "The Matrix"})

	// The client names a folder sorraa does not see under that name.
	const release = "The.Matrix.1999.1080p.BluRay.x264-GRP"
	f.download(t, release+".mkv", 100)
	lost := f.completed(t, film, 0, release, "/elsewhere/"+release+".mkv")
	result, err := f.importer.Import(ctx, lost.ID)
	if err != nil || result.Grab.Status != core.GrabImportFailed || !strings.Contains(result.Grab.Message, "path mapping") ||
		result.Grab.ImportFailure != core.ImportPathNotFound {
		t.Fatalf("Import(unmapped path) = %+v, %v; want it failed for %s, pointing at the path mappings", result.Grab, err, core.ImportPathNotFound)
	}
	// Once the mapping is there, the same grab is imported.
	mapping, err := core.NewPathMapping(1, "/elsewhere", f.downloads)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.CreatePathMapping(ctx, mapping); err != nil {
		t.Fatal(err)
	}
	if result, err := f.importer.Import(ctx, lost.ID); err != nil || result.Grab.Status != core.GrabImported || result.Grab.Message != "" || result.Grab.ImportFailure != "" {
		t.Errorf("Import() after the mapping = %+v, %v; want it imported", result.Grab, err)
	}

	// Nothing in the download is the film.
	f.download(t, "Empty/readme.txt", 10)
	empty := f.completed(t, film, 0, "Empty", "/remote/Empty")
	if result, err := f.importer.Import(ctx, empty.ID); err != nil || result.Grab.Status != core.GrabImportFailed || len(result.Skipped) != 1 ||
		result.Grab.ImportFailure != core.ImportNoMatchingFile {
		t.Errorf("Import(no video) = %+v, %v; want it failed, the file skipped", result, err)
	}

	// A media without root folder has nowhere to go.
	homeless, err := core.NewMedia(core.TitleMetadata{Kind: core.MediaKindMovie, TMDBID: 604, Title: "The Matrix Reloaded"}, f.now)
	if err != nil {
		t.Fatal(err)
	}
	stored, err := f.db.CreateMedia(ctx, homeless)
	if err != nil {
		t.Fatal(err)
	}
	nowhere := f.completed(t, stored, 0, release, "/remote/"+release+".mkv")
	if result, err := f.importer.Import(ctx, nowhere.ID); err != nil || result.Grab.Status != core.GrabImportFailed || !strings.Contains(result.Grab.Message, "root folder") ||
		result.Grab.ImportFailure != core.ImportNoRootFolder {
		t.Errorf("Import(no root folder) = %+v, %v; want it failed for want of a root folder", result.Grab, err)
	}

	// A download that is not complete is not imported; the job drops what
	// is not importable or gone.
	running, err := f.db.CreateGrab(ctx, core.Grab{
		MediaID: film.ID, VersionID: film.Versions[0].ID, ReleaseName: "Running", Protocol: core.DownloadTorrent, Status: core.GrabDownloading, GrabbedAt: f.now,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.importer.Import(ctx, running.ID); !errors.Is(err, core.ErrGrabNotImportable) {
		t.Errorf("Import(downloading) error = %v, want %v", err, core.ErrGrabNotImportable)
	}
	for _, key := range []string{"4242", "x", "1"} {
		if err := f.importer.ImportJob(ctx, key); err != nil {
			t.Errorf("ImportJob(%q) error = %v, want it dropped", key, err)
		}
	}
}

func TestImportSettings(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newImporter(t)

	got, err := f.importer.Settings(ctx)
	if err != nil || got.Mode != core.ImportHardlink || got.Naming != core.DefaultNaming() {
		t.Fatalf("Settings() = %+v, %v; want hard links and the default names", got, err)
	}

	changed := app.ImportSettings{Mode: core.ImportCopy, Naming: core.DefaultNaming()}
	changed.Naming.MovieFile = "  {title} [{quality}]  "
	changed.Naming.SpecialsFolder = "Season {season:00}"
	saved, err := f.importer.SetSettings(ctx, changed)
	if err != nil || saved.Naming.MovieFile != "{title} [{quality}]" {
		t.Fatalf("SetSettings() = %+v, %v; want the template trimmed", saved, err)
	}
	if got, err := f.importer.Settings(ctx); err != nil || got != saved {
		t.Errorf("Settings() after a change = %+v, %v; want %+v", got, err, saved)
	}

	bad := saved
	bad.Mode = "symlink"
	if _, err := f.importer.SetSettings(ctx, bad); !errors.Is(err, core.ErrInvalid) {
		t.Errorf("SetSettings(unknown mode) error = %v, want %v", err, core.ErrInvalid)
	}
	bad = saved
	bad.Naming.EpisodeFile = "{title}"
	if _, err := f.importer.SetSettings(ctx, bad); !errors.Is(err, core.ErrInvalid) {
		t.Errorf("SetSettings(episode file without numbers) error = %v, want %v", err, core.ErrInvalid)
	}

	examples, err := app.PreviewNaming(saved.Naming)
	want := app.NamingExamples{
		Movie:        "The Matrix [Bluray-1080p].mkv",
		Episode:      "Breaking Bad (2008)/Season 02/Breaking Bad - S02E12 - Phoenix WEB-DL-1080p.mkv",
		MultiEpisode: "Breaking Bad (2008)/Season 02/Breaking Bad - S02E12-E13 - Phoenix + ABQ WEB-DL-1080p.mkv",
		Special:      "Breaking Bad (2008)/Season 00/Breaking Bad - S00E01 - Good Cop - Bad Cop WEB-DL-1080p.mkv",
	}
	if err != nil || examples != want {
		t.Errorf("PreviewNaming() = %+v, %v\nwant %+v", examples, err, want)
	}

	// The examples say enough for every token to show something.
	technical := saved.Naming
	technical.MovieFolder = "{title} ({year})"
	technical.MovieFile = "{title} [{source} {resolution}][{video_codec} {audio_codec} {audio_channels}] {tmdb_id}"
	technical.EpisodeFile = "{title} S{season:00}E{episode:00} {air_date} [{languages}]"
	examples, err = app.PreviewNaming(technical)
	if err != nil || examples.Movie != "The Matrix (1999)/The Matrix [Bluray 1080p][H264 DTS-HD 5.1] 603.mkv" ||
		examples.Episode != "Breaking Bad (2008)/Season 02/Breaking Bad S02E12 2009-05-24 [EN+FR].mkv" {
		t.Errorf("PreviewNaming(technical tokens) = %+v, %v", examples, err)
	}
	if _, err := app.PreviewNaming(bad.Naming); !errors.Is(err, core.ErrInvalid) {
		t.Errorf("PreviewNaming(invalid) error = %v, want %v", err, core.ErrInvalid)
	}
}

func TestAnImportKeepsTheFolderTheMediaAlreadyLivesIn(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newImporter(t)
	series := f.media(t, core.TitleMetadata{
		Kind: core.MediaKindSeries, TMDBID: 1396, Title: "Breaking Bad", ReleaseDate: time.Date(2008, 1, 20, 0, 0, 0, 0, time.UTC),
		Seasons: []core.SeasonMetadata{{Number: 1, Title: "Season 1", Episodes: []core.EpisodeMetadata{{Number: 1, Title: "Pilot"}, {Number: 2, Title: "Cat's in the Bag..."}}}},
	})
	// Season 1 episode 1 is held in a folder another tool made, under the
	// name the series has in its original language.
	var pilot int64
	for _, unit := range series.Units {
		if unit.Kind == core.UnitKindEpisode && unit.EpisodeNumber == 1 {
			pilot = unit.ID
		}
	}
	if _, err := f.db.SaveMediaFile(ctx, core.MediaFile{
		MediaID: series.ID, UnitID: pilot, VersionID: series.Versions[0].ID, RootFolderID: f.root.ID,
		Path: "Breaking Bad Original/Season 1/S01E01.mkv", Size: 1, Quality: core.QualityWebDL720p, Revision: 1, ImportedAt: f.now,
	}); err != nil {
		t.Fatal(err)
	}

	const release = "Breaking.Bad.S01E02.720p.WEB-DL.H264-GRP"
	f.download(t, release+"/"+release+".mkv", 1000)
	grab := f.completed(t, series, series.Units[0].ID, release, "/remote/"+release)
	result, err := f.importer.Import(ctx, grab.ID)
	if err != nil || len(result.Imported) != 1 {
		t.Fatalf("Import() = %+v, %v", result.Imported, err)
	}
	if want := "Breaking Bad Original/Season 01/Breaking Bad - S01E02 - Cat's in the Bag WEB-DL-720p.mkv"; result.Imported[0].Path != want {
		t.Errorf("imported at %q, want %q: the folder of the files held is kept", result.Imported[0].Path, want)
	}
}

func TestImportASeasonPackWhoseFilesNumberOnlyTheirEpisode(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newImporter(t)
	series := f.media(t, core.TitleMetadata{
		Kind: core.MediaKindSeries, TMDBID: 83100, Title: "Dororo", ReleaseDate: time.Date(2019, 1, 7, 0, 0, 0, 0, time.UTC),
		Seasons: []core.SeasonMetadata{{Number: 1, Title: "Season 1", Episodes: []core.EpisodeMetadata{
			{Number: 1, Title: "The Story of Daigo"}, {Number: 2, Title: "The Story of Bandai"},
		}}},
	})

	// The pack names the season; its files, anime style, the episode only.
	const release = "Dororo.S01.VOSTFR.1080p.Bluray.Opus.2.0.x265-SubsJudas"
	f.download(t, release+"/[SubsJudas] Dororo - 01 [1080p].mkv", 1000)
	f.download(t, release+"/Dororo.E02.VOSTFR.1080p.Bluray.Opus.2.0.x265-SubsJudas.mkv", 1000)
	grab := f.completed(t, series, series.Units[0].ID, release, "/remote/"+release)

	result, err := f.importer.Import(ctx, grab.ID)
	if err != nil {
		t.Fatalf("Import() error = %v", err)
	}
	if result.Grab.Status != core.GrabImported || len(result.Imported) != 2 {
		t.Fatalf("Import() = %+v, %q; want both episodes imported", result.Imported, result.Grab.Message)
	}
	held := map[int]bool{}
	for _, imported := range result.Imported {
		for _, unit := range imported.Units {
			held[unit.SeasonNumber*100+unit.EpisodeNumber] = true
		}
	}
	if !held[101] || !held[102] || len(held) != 2 {
		t.Errorf("Import() = %+v, want S01E01 and S01E02", result.Imported)
	}
}

// A French tracker's pack of a range of episodes, of a series whose seasons
// count their episodes from the first of the series: each file numbers its
// episode alone, before the title of the episode and a year, and the first
// names its season after them.
func TestImportARangeOfEpisodesNumberedFromTheFirst(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newImporter(t)
	series := f.media(t, core.TitleMetadata{
		Kind: core.MediaKindSeries, TMDBID: 37854, Title: "One Piece", ReleaseDate: time.Date(1999, 10, 20, 0, 0, 0, 0, time.UTC),
		Seasons: []core.SeasonMetadata{
			{Number: 1, Title: "East Blue", Episodes: []core.EpisodeMetadata{{Number: 1, Title: "Un"}, {Number: 2, Title: "Deux"}}},
			{Number: 2, Title: "Grand Line", Episodes: []core.EpisodeMetadata{{Number: 3, Title: "Trois"}, {Number: 4, Title: "Quatre"}}},
		},
	})
	var first core.Unit
	for _, unit := range series.Units {
		if unit.Kind == core.UnitKindEpisode && unit.SeasonNumber == 2 && unit.EpisodeNumber == 3 {
			first = unit
		}
	}

	const release = "One.Piece.S02E03.a.04.1999.MULTI.VFF.1080p.WEBRip.AC3.2.0.x264-Chris44"
	f.download(t, release+"/One Piece 003 MULTI ''Le Premier Obstacle ! Laboon'' ... WebDl1080p ! {Chris44} (Saison 02) 'Arc Laboon' 2001.mkv", 1000)
	f.download(t, release+"/One Piece 004 MULTI ''Luffy & La Baleine'' ... WebDl1080p ! 2001.mkv", 1000)
	grab := f.completed(t, series, first.ID, release, "/remote/"+release)

	result, err := f.importer.Import(ctx, grab.ID)
	if err != nil {
		t.Fatalf("Import() error = %v", err)
	}
	if result.Grab.Status != core.GrabImported || len(result.Imported) != 2 {
		t.Fatalf("Import() = %+v, %q; want both episodes imported", result.Imported, result.Grab.Message)
	}
	held := map[int]bool{}
	for _, imported := range result.Imported {
		for _, unit := range imported.Units {
			held[unit.SeasonNumber*100+unit.EpisodeNumber] = true
		}
	}
	if !held[203] || !held[204] || len(held) != 2 {
		t.Errorf("Import() = %+v, want S02E03 and S02E04", result.Imported)
	}
}
