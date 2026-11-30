package app_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
	"github.com/Tsuky44/sorraa/internal/fileops"
)

// diskProber answers with tracks for the files that are on disk under one
// of the folders given, and remembers what it was asked.
type diskProber struct {
	tracks core.Tracks
	under  []string
	asked  []string
}

func (p *diskProber) Probe(_ context.Context, root, relative string) (core.Tracks, error) {
	file := filepath.Join(root, filepath.FromSlash(relative))
	p.asked = append(p.asked, file)
	if _, err := os.Stat(file); err != nil {
		return core.Tracks{}, err
	}
	for _, folder := range p.under {
		if strings.HasPrefix(file, folder) {
			return p.tracks, nil
		}
	}

	return core.Tracks{}, errors.New("cannot be read there")
}

const namedRelease = "The.Matrix.1999.MULTi.VFF.1080p.BluRay.x264-GRP"

// importNamed imports the film under a name that tells the languages, and
// returns the file the version then holds.
func importNamed(t *testing.T, f importFixture, importer *app.Importer, remotePath string, mode core.ImportMode) core.MediaFile {
	t.Helper()
	ctx := context.Background()

	settings, err := importer.Settings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	settings.Mode = mode
	settings.Naming.MovieFile = "{title} ({year}) [{languages}] {MediaInfo SubtitleLanguages} {quality}"
	if _, err := importer.SetSettings(ctx, settings); err != nil {
		t.Fatal(err)
	}
	film := f.media(t, core.TitleMetadata{Kind: core.MediaKindMovie, TMDBID: 603, Title: "The Matrix", ReleaseDate: time.Date(1999, 3, 31, 0, 0, 0, 0, time.UTC)})
	f.download(t, namedRelease+"/the.matrix.mkv", 5000)
	result, err := importer.Import(ctx, f.completed(t, film, film.Units[0].ID, namedRelease, remotePath).ID)
	if err != nil || result.Grab.Status != core.GrabImported || len(result.Imported) != 1 {
		t.Fatalf("Import() = %+v, %v; want the film imported", result, err)
	}
	file := heldFile(t, f, film)
	if file.Path != result.Imported[0].Path || !f.inLibrary(file.Path) {
		t.Fatalf("the version holds %q, the import placed %q; want one file, in the library", file.Path, result.Imported[0].Path)
	}

	return file
}

// The name of an imported file tells the tracks it holds, not what its
// release announces, and the renaming has nothing to change in it.
func TestAnImportedFileIsNamedByItsTracks(t *testing.T) {
	t.Parallel()

	for _, mode := range []core.ImportMode{core.ImportHardlink, core.ImportCopy, core.ImportMove} {
		t.Run(string(mode), func(t *testing.T) {
			t.Parallel()
			f := newImporter(t)
			prober := &diskProber{
				tracks: core.Tracks{Audio: []string{"fr", "en"}, Subtitles: []string{"fr", "en"}}, under: []string{f.downloads, f.library},
			}
			f.importer.WithTrackProber(prober, f.db)

			file := importNamed(t, f, f.importer, "/remote/"+namedRelease, mode)
			if want := "The Matrix (1999) [FR+EN] [FR+EN] Bluray-1080p.mkv"; file.Path != want {
				t.Errorf("the file is named %q, want %q", file.Path, want)
			}
			if !file.TracksProbed || !core.SameLanguages(file.Languages, []string{"fr", "en"}) {
				t.Errorf("file = %+v; want its tracks kept", file)
			}
			if len(prober.asked) != 1 {
				t.Errorf("probed %v; want the file probed once", prober.asked)
			}

			renamer := app.NewLibraryRenamer(f.db, fileops.Dirs{}, fileops.New(f.db, time.Now), nil, discardLogger())
			report, err := renamer.Run(context.Background(), app.RenameRequest{})
			if err != nil || report.Ready != 0 || report.Conflicts != 0 {
				t.Errorf("renaming = %+v, %v; want nothing to rename", report, err)
			}
		})
	}
}

// A download that cannot be read before it is placed is named by its
// release, and its tracks are still read once it is in the library.
func TestAnImportedFileIsNamedByItsReleaseWhenItsTracksAreNotReadFirst(t *testing.T) {
	t.Parallel()
	tracks := core.Tracks{Audio: []string{"fr", "en"}}

	f := newImporter(t)
	byRelease := importNamed(t, f, f.importer, "/remote/"+namedRelease, core.ImportCopy)

	late := newImporter(t)
	late.importer.WithTrackProber(&diskProber{tracks: tracks, under: []string{late.library}}, late.db)
	if file := importNamed(t, late, late.importer, "/remote/"+namedRelease, core.ImportCopy); file.Path != byRelease.Path || !file.TracksProbed {
		t.Errorf("read once placed = %+v; want it named %q and its tracks kept", file, byRelease.Path)
	}

	// A file on a remote share is not on the disk of sorraa yet.
	r := newRemoteImporter(t)
	prober := &diskProber{tracks: tracks, under: []string{r.library}}
	r.importer.WithTrackProber(prober, r.db)
	file := importNamed(t, r.importFixture, r.importer, "/shared/"+namedRelease, core.ImportCopy)
	if file.Path != byRelease.Path || !file.TracksProbed || len(prober.asked) != 1 || !strings.HasPrefix(prober.asked[0], r.library) {
		t.Errorf("from a share = %+v, probed %v; want it named %q and probed in the library alone", file, prober.asked, byRelease.Path)
	}
}
