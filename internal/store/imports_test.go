package store_test

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
)

func TestFileOperationsJournal(t *testing.T) {
	t.Parallel()
	s := open(t, filepath.Join(t.TempDir(), "sorraa.db"))
	ctx := context.Background()
	at := time.Date(2026, 10, 9, 12, 0, 0, 0, time.UTC)

	plan := func(kind core.FileOperationKind, destination string) int64 {
		t.Helper()

		id, err := s.PlanFileOperation(ctx, core.FileOperation{Kind: kind, Source: "/downloads/a.mkv", Destination: destination}, at)
		if err != nil {
			t.Fatalf("PlanFileOperation() error = %v", err)
		}

		return id
	}
	done := plan(core.FileOperationLink, "/library/a.mkv")
	failed := plan(core.FileOperationCopy, "/library/b.mkv")
	interrupted := plan(core.FileOperationTrash, "/library/.sorraa-trash/c.mkv")
	if err := s.CloseFileOperation(ctx, done, "", at); err != nil {
		t.Fatal(err)
	}
	if err := s.CloseFileOperation(ctx, failed, "no space left", at); err != nil {
		t.Fatal(err)
	}

	// Only what never ended is left to settle.
	planned, err := s.PlannedFileOperations(ctx)
	want := []core.FileOperation{{ID: interrupted, Kind: core.FileOperationTrash, Source: "/downloads/a.mkv", Destination: "/library/.sorraa-trash/c.mkv"}}
	if err != nil || !reflect.DeepEqual(planned, want) {
		t.Errorf("PlannedFileOperations() = %+v, %v; want %+v", planned, err, want)
	}
}

func TestMediaFilesAreWhatAVersionHolds(t *testing.T) {
	t.Parallel()
	s := open(t, filepath.Join(t.TempDir(), "sorraa.db"))
	ctx := context.Background()

	show, err := s.CreateMedia(ctx, series(t))
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 10, 9, 12, 0, 0, 900, time.UTC)
	// Units: the specials season, its episode, season 1, its two episodes.
	first, second := show.Units[3], show.Units[4]
	file := func(unit core.Unit, path string, quality core.Quality) core.MediaFile {
		return core.MediaFile{
			MediaID: show.ID, UnitID: unit.ID, VersionID: show.Versions[0].ID, RootFolderID: 7, Path: path, Size: 1 << 30,
			Quality: quality, Revision: 2, Languages: []string{"fr", "en"}, SubtitleLanguages: []string{}, FormatScore: 50, ReleaseName: "Breaking.Bad.S01-GRP", GrabID: 3, ImportedAt: at,
		}
	}

	// One file for two episodes: a row each, at the same path.
	double := "Breaking Bad/Season 01/Breaking Bad - S01E01-E02.mkv"
	saved, err := s.SaveMediaFile(ctx, file(first, double, core.QualityWebDL720p))
	if err != nil || saved.ID == 0 || !saved.ImportedAt.Equal(at.Truncate(time.Second)) {
		t.Fatalf("SaveMediaFile() = %+v, %v; want an id and the time to the second", saved, err)
	}
	if _, err := s.SaveMediaFile(ctx, file(second, double, core.QualityWebDL720p)); err != nil {
		t.Fatal(err)
	}
	if count, err := s.MediaFilesAt(ctx, 7, double); err != nil || count != 2 {
		t.Errorf("MediaFilesAt() = %d, %v; want the two episodes", count, err)
	}

	// A better file for the first episode takes the place of its row.
	better := "Breaking Bad/Season 01/Breaking Bad - S01E01.mkv"
	replaced, err := s.SaveMediaFile(ctx, file(first, better, core.QualityBluray1080p))
	if err != nil || replaced.ID != saved.ID {
		t.Fatalf("SaveMediaFile(again) = %+v, %v; want the same row", replaced, err)
	}
	if count, err := s.MediaFilesAt(ctx, 7, double); err != nil || count != 1 {
		t.Errorf("MediaFilesAt(old path) = %d, %v; want the one episode left on it", count, err)
	}

	got, err := s.Media(ctx, show.ID)
	if err != nil || len(got.Files) != 2 {
		t.Fatalf("Media() files = %+v, %v; want one per episode", got.Files, err)
	}
	if held, found := got.FileOf(first.ID, show.Versions[0].ID); !found || !reflect.DeepEqual(held, replaced) {
		t.Errorf("FileOf(first episode) = %+v, %v\nwant %+v", held, found, replaced)
	}
	if _, found := got.FileOf(show.Units[1].ID, show.Versions[0].ID); found {
		t.Error("FileOf(the special) found a file, want none")
	}
	// A unit that holds a file is downloaded, whatever its date.
	evaluated := got.Evaluate(at)
	if evaluated.Units[3].Status != core.UnitStatusDownloaded || evaluated.Units[4].Status != core.UnitStatusDownloaded || evaluated.Units[1].Status == core.UnitStatusDownloaded {
		t.Errorf("statuses = %q, %q, %q; want the two episodes downloaded and not the special",
			evaluated.Units[3].Status, evaluated.Units[4].Status, evaluated.Units[1].Status)
	}

	orphan := file(first, "x.mkv", core.QualityDVD)
	orphan.UnitID = 4242
	if _, err := s.SaveMediaFile(ctx, orphan); !errors.Is(err, core.ErrMediaNotFound) {
		t.Errorf("SaveMediaFile(unknown unit) error = %v, want %v", err, core.ErrMediaNotFound)
	}
}

func TestPathMappingsAndSettings(t *testing.T) {
	t.Parallel()
	s := open(t, filepath.Join(t.TempDir(), "sorraa.db"))
	ctx := context.Background()

	client, err := s.CreateDownloadClient(ctx, downloadClient(t, core.DownloadClientDraft{Name: "qBit", Kind: core.DownloadClientQBittorrent, URL: "http://localhost:8080"}))
	if err != nil {
		t.Fatal(err)
	}
	mapping := func(remote, local string) core.PathMapping {
		t.Helper()

		made, err := core.NewPathMapping(client.ID, remote, local)
		if err != nil {
			t.Fatal(err)
		}

		return made
	}
	series, err := s.CreatePathMapping(ctx, mapping("/downloads/series", `E:\Series`))
	if err != nil || series.ID == 0 {
		t.Fatalf("CreatePathMapping() = %+v, %v", series, err)
	}
	all, err := s.CreatePathMapping(ctx, mapping("/downloads", `D:\Torrents`))
	if err != nil {
		t.Fatal(err)
	}
	if got, err := s.PathMappings(ctx); err != nil || !reflect.DeepEqual(got, []core.PathMapping{all, series}) {
		t.Errorf("PathMappings() = %+v, %v; want both, by remote path", got, err)
	}

	if _, err := s.CreatePathMapping(ctx, mapping("/downloads", "/other")); !errors.Is(err, core.ErrPathMappingExists) {
		t.Errorf("CreatePathMapping(same remote) error = %v, want %v", err, core.ErrPathMappingExists)
	}
	stray := mapping("/x", "/y")
	stray.DownloadClientID = 4242
	if _, err := s.CreatePathMapping(ctx, stray); !errors.Is(err, core.ErrDownloadClientNotFound) {
		t.Errorf("CreatePathMapping(unknown client) error = %v, want %v", err, core.ErrDownloadClientNotFound)
	}
	if err := s.DeletePathMapping(ctx, all.ID); err != nil {
		t.Fatalf("DeletePathMapping() error = %v", err)
	}
	if err := s.DeletePathMapping(ctx, all.ID); !errors.Is(err, core.ErrPathMappingNotFound) {
		t.Errorf("DeletePathMapping(again) error = %v, want %v", err, core.ErrPathMappingNotFound)
	}
	// The mappings of a client go with it.
	if err := s.DeleteDownloadClient(ctx, client.ID); err != nil {
		t.Fatal(err)
	}
	if got, err := s.PathMappings(ctx); err != nil || len(got) != 0 {
		t.Errorf("PathMappings() after the client was removed = %+v, %v; want none", got, err)
	}

	if value, found, err := s.Setting(ctx, "import.mode"); err != nil || found || value != "" {
		t.Errorf("Setting(never set) = %q, %v, %v; want none", value, found, err)
	}
	for _, value := range []string{"copy", "move"} {
		if err := s.SetSetting(ctx, "import.mode", value); err != nil {
			t.Fatalf("SetSetting() error = %v", err)
		}
	}
	if value, found, err := s.Setting(ctx, "import.mode"); err != nil || !found || value != "move" {
		t.Errorf("Setting() = %q, %v, %v; want the last value", value, found, err)
	}
}

func TestAPathMappingIsReplaced(t *testing.T) {
	t.Parallel()
	s := open(t, filepath.Join(t.TempDir(), "sorraa.db"))
	ctx := context.Background()

	client, err := s.CreateDownloadClient(ctx, downloadClient(t, core.DownloadClientDraft{Name: "qBit", Kind: core.DownloadClientQBittorrent, URL: "http://localhost:8080"}))
	if err != nil {
		t.Fatal(err)
	}
	mapping := func(remote, local string) core.PathMapping {
		t.Helper()

		made, err := core.NewPathMapping(client.ID, remote, local)
		if err != nil {
			t.Fatal(err)
		}

		return made
	}
	data, err := s.CreatePathMapping(ctx, mapping("/data", "/downloads"))
	if err != nil {
		t.Fatal(err)
	}
	series, err := s.CreatePathMapping(ctx, mapping("/series", "/tv"))
	if err != nil {
		t.Fatal(err)
	}

	changed := mapping("/data/complete", "/mnt/downloads")
	changed.ID = data.ID
	got, err := s.ReplacePathMapping(ctx, changed)
	if err != nil || got != changed {
		t.Fatalf("ReplacePathMapping() = %+v, %v; want %+v", got, err, changed)
	}
	if all, err := s.PathMappings(ctx); err != nil || !reflect.DeepEqual(all, []core.PathMapping{changed, series}) {
		t.Errorf("PathMappings() = %+v, %v; want the changed one and the other", all, err)
	}

	taken := mapping("/series", "/elsewhere")
	taken.ID = data.ID
	if _, err := s.ReplacePathMapping(ctx, taken); !errors.Is(err, core.ErrPathMappingExists) {
		t.Errorf("ReplacePathMapping(remote of another) error = %v, want %v", err, core.ErrPathMappingExists)
	}
	stray := mapping("/x", "/y")
	stray.ID = data.ID
	stray.DownloadClientID = 4242
	if _, err := s.ReplacePathMapping(ctx, stray); !errors.Is(err, core.ErrDownloadClientNotFound) {
		t.Errorf("ReplacePathMapping(unknown client) error = %v, want %v", err, core.ErrDownloadClientNotFound)
	}
	unknown := mapping("/x", "/y")
	unknown.ID = 4242
	if _, err := s.ReplacePathMapping(ctx, unknown); !errors.Is(err, core.ErrPathMappingNotFound) {
		t.Errorf("ReplacePathMapping(unknown id) error = %v, want %v", err, core.ErrPathMappingNotFound)
	}
}

func TestMediaFoldersAreWhereARootFolderHoldsFiles(t *testing.T) {
	t.Parallel()
	s := open(t, filepath.Join(t.TempDir(), "sorraa.db"))
	ctx := context.Background()

	show, err := s.CreateMedia(ctx, series(t))
	if err != nil {
		t.Fatal(err)
	}
	film, err := s.CreateMedia(ctx, movie(t, 603, "The Matrix"))
	if err != nil {
		t.Fatal(err)
	}
	hold := func(media core.Media, unit core.Unit, rootFolderID int64, path string) {
		t.Helper()

		_, err := s.SaveMediaFile(ctx, core.MediaFile{
			MediaID: media.ID, UnitID: unit.ID, VersionID: media.Versions[0].ID, RootFolderID: rootFolderID, Path: path, Quality: core.QualityUnknown,
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	hold(show, show.Units[3], 7, "Breaking Bad/Season 01/S01E01.mkv")
	hold(show, show.Units[4], 7, "Breaking Bad/Season 01/S01E02.mkv")
	// A film in no folder is known by the name of its file.
	hold(film, film.Units[0], 7, "The.Matrix.1999.mkv")

	folders, err := s.MediaFolders(ctx, 7)
	if want := []string{"Breaking Bad", "The.Matrix.1999.mkv"}; err != nil || !reflect.DeepEqual(folders, want) {
		t.Errorf("MediaFolders() = %v, %v; want %v", folders, err, want)
	}
	if folders, err := s.MediaFolders(ctx, 8); err != nil || len(folders) != 0 {
		t.Errorf("MediaFolders(a root folder that holds nothing) = %v, %v", folders, err)
	}

	// A title is found by what the metadata source calls it.
	if id, err := s.MediaIDByTMDB(ctx, core.MediaKindMovie, 603); err != nil || id != film.ID {
		t.Errorf("MediaIDByTMDB(the film) = %d, %v; want %d", id, err, film.ID)
	}
	if id, err := s.MediaIDByTMDB(ctx, core.MediaKindSeries, 603); err != nil || id != 0 {
		t.Errorf("MediaIDByTMDB(a series of the same number) = %d, %v; want none", id, err)
	}
}

func TestAFolderOfTheLibraryMovesWhole(t *testing.T) {
	t.Parallel()
	s := open(t, filepath.Join(t.TempDir(), "sorraa.db"))
	ctx := context.Background()

	show, err := s.CreateMedia(ctx, series(t))
	if err != nil {
		t.Fatal(err)
	}
	film, err := s.CreateMedia(ctx, movie(t, 603, "The Matrix"))
	if err != nil {
		t.Fatal(err)
	}
	other, err := s.CreateMedia(ctx, movie(t, 604, "The Matrix Reloaded"))
	if err != nil {
		t.Fatal(err)
	}
	hold := func(media core.Media, unit core.Unit, rootFolderID int64, path string) {
		t.Helper()

		_, err := s.SaveMediaFile(ctx, core.MediaFile{
			MediaID: media.ID, UnitID: unit.ID, VersionID: media.Versions[0].ID, RootFolderID: rootFolderID, Path: path, Quality: core.QualityUnknown,
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	// A name with an accent: what is kept of a path counts its letters.
	hold(show, show.Units[3], 7, "Médicopter/Saison 01/a.mkv")
	hold(show, show.Units[4], 7, "Médicopter/Saison 01/b.mkv")
	hold(show, show.Units[len(show.Units)-1], 7, "Médicopter/c.mkv")
	// A folder whose name begins the same, and the same folder in another
	// root folder, are other folders.
	hold(film, film.Units[0], 7, "Médicopter 117/film.mkv")
	hold(other, other.Units[0], 8, "Médicopter/film.mkv")

	for folder, want := range map[string]int{"Médicopter": 3, "Médicopter/Saison 01": 2, "Médico": 0, "Médicopter 117": 1} {
		if got, err := s.CountMediaFilesUnder(ctx, 7, folder); err != nil || got != want {
			t.Errorf("CountMediaFilesUnder(%q) = %d, %v; want %d", folder, got, err, want)
		}
	}

	if err := s.MoveMediaFolder(ctx, 7, "Médicopter", "Médicopter (1998)"); err != nil {
		t.Fatalf("MoveMediaFolder() error = %v", err)
	}
	paths := func(media core.Media) []string {
		t.Helper()
		held, err := s.Media(ctx, media.ID)
		if err != nil {
			t.Fatal(err)
		}
		var paths []string
		for _, file := range held.Files {
			paths = append(paths, file.Path)
		}
		slices.Sort(paths)

		return paths
	}
	if got, want := paths(show), []string{"Médicopter (1998)/Saison 01/a.mkv", "Médicopter (1998)/Saison 01/b.mkv", "Médicopter (1998)/c.mkv"}; !reflect.DeepEqual(got, want) {
		t.Errorf("files of the series = %v, want %v", got, want)
	}
	if got, want := paths(film), []string{"Médicopter 117/film.mkv"}; !reflect.DeepEqual(got, want) {
		t.Errorf("files of the film beside = %v, want %v", got, want)
	}
	if got, want := paths(other), []string{"Médicopter/film.mkv"}; !reflect.DeepEqual(got, want) {
		t.Errorf("files of the other root folder = %v, want %v", got, want)
	}
}

func TestRelinkingFilesMovesTheirRowsAtOnce(t *testing.T) {
	t.Parallel()
	s := open(t, filepath.Join(t.TempDir(), "sorraa.db"))
	ctx := context.Background()

	show, err := s.CreateMedia(ctx, series(t))
	if err != nil {
		t.Fatal(err)
	}
	// Units: the specials season, its episode, season 1, its two episodes.
	first, second := show.Units[3], show.Units[4]
	file := func(unit core.Unit, path string) core.MediaFile {
		return core.MediaFile{
			MediaID: show.ID, UnitID: unit.ID, VersionID: show.Versions[0].ID, RootFolderID: 7, Path: path, Size: 1 << 30,
			Quality: core.QualityWebDL1080p, Languages: []string{}, SubtitleLanguages: []string{}, ReleaseName: "Breaking.Bad.S01-GRP",
		}
	}
	one, err := s.SaveMediaFile(ctx, file(first, "S01E01.mkv"))
	if err != nil {
		t.Fatal(err)
	}
	two, err := s.SaveMediaFile(ctx, file(second, "S01E02.mkv"))
	if err != nil {
		t.Fatal(err)
	}

	// The first file comes to hold both episodes; the second is forgotten.
	err = s.RelinkMediaFiles(ctx, show.ID, []int64{one.ID, two.ID}, []core.MediaFile{file(first, "S01E01.mkv"), file(second, "S01E01.mkv")})
	if err != nil {
		t.Fatal(err)
	}
	if count, err := s.MediaFilesAt(ctx, 7, "S01E01.mkv"); err != nil || count != 2 {
		t.Errorf("MediaFilesAt(relinked) = %d, %v; want the two episodes", count, err)
	}
	if count, err := s.MediaFilesAt(ctx, 7, "S01E02.mkv"); err != nil || count != 0 {
		t.Errorf("MediaFilesAt(forgotten) = %d, %v; want none", count, err)
	}

	orphan := file(first, "x.mkv")
	orphan.UnitID = 4242
	if err := s.RelinkMediaFiles(ctx, show.ID, nil, []core.MediaFile{orphan}); !errors.Is(err, core.ErrMediaNotFound) {
		t.Errorf("RelinkMediaFiles(unknown unit) error = %v, want %v", err, core.ErrMediaNotFound)
	}
	if count, err := s.MediaFilesAt(ctx, 7, "S01E01.mkv"); err != nil || count != 2 {
		t.Errorf("MediaFilesAt after a relinking that failed = %d, %v; want it unchanged", count, err)
	}
}
