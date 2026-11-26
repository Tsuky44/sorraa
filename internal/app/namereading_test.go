package app_test

import (
	"context"
	"io"
	"log/slog"
	"reflect"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
)

// scoreLanguage makes profile 1 give points to the files in a language.
func scoreLanguage(t *testing.T, f importFixture, language string, points int) {
	t.Helper()
	ctx := context.Background()

	format, err := core.NewCustomFormat("Audio "+language, []core.Condition{{Kind: core.ConditionLanguage, Value: language}})
	if err != nil {
		t.Fatal(err)
	}
	if format, err = f.db.CreateCustomFormat(ctx, format); err != nil {
		t.Fatal(err)
	}
	profile, err := f.db.QualityProfile(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if profile, err = profile.WithFormatScores(map[int64]int{format.ID: points}, 0); err != nil {
		t.Fatal(err)
	}
	if err := f.db.UpdateQualityProfile(ctx, profile); err != nil {
		t.Fatal(err)
	}
}

// hold records a film with the file given as what its version holds, as an
// import that read its name as it was then would have.
func hold(t *testing.T, f importFixture, title string, year int, file core.MediaFile) core.Media {
	t.Helper()

	film := f.media(t, core.TitleMetadata{
		Kind: core.MediaKindMovie, TMDBID: int64(1000 + year), Title: title, ReleaseDate: time.Date(year, 6, 1, 0, 0, 0, 0, time.UTC),
	})
	file.MediaID, file.UnitID, file.VersionID, file.RootFolderID = film.ID, film.Units[0].ID, film.Versions[0].ID, f.root.ID
	file.Revision, file.ImportedAt = 1, f.now
	if _, err := f.db.SaveMediaFile(context.Background(), file); err != nil {
		t.Fatal(err)
	}

	return film
}

// heldFile returns the file the first version of a film holds now.
func heldFile(t *testing.T, f importFixture, film core.Media) core.MediaFile {
	t.Helper()

	media, err := storedLibrary{f.db}.Media(context.Background(), film.ID)
	if err != nil {
		t.Fatal(err)
	}
	file, found := media.FileOf(film.Units[0].ID, film.Versions[0].ID)
	if !found {
		t.Fatalf("%s holds no file", film.Title)
	}

	return file
}

func newNameReader(f importFixture) *app.NameReader {
	return app.NewNameReader(f.db, f.db, storedLibrary{f.db}, f.db, f.db, slog.New(slog.NewTextHandler(io.Discard, nil)))
}

func TestReadNamesAddsTheLanguagesOfTheNameAndScoresTheFileAgain(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newImporter(t)
	scoreLanguage(t, f, "fr", 100)

	// Moved from another tool: its [FR+EN] was not read at the time.
	twisters := hold(t, f, "Twisters", 2024, core.MediaFile{
		Path: "Twisters (2024)/Twisters (2024) [FR+EN] - Bluray-2160p.mkv", Quality: core.QualityBluray2160p, Languages: []string{},
	})
	// Its tracks were read: they say more than its name.
	dune := hold(t, f, "Dune", 2021, core.MediaFile{
		Path: "Dune (2021)/Dune (2021) [FR+EN] - WEBDL-2160p.mkv", Quality: core.QualityWebDL2160p, Languages: []string{"en"}, TracksProbed: true,
	})
	// A MULTi its indexer spelled out as French: nothing is taken away.
	heat := hold(t, f, "Heat", 1995, core.MediaFile{
		Path: "Heat (1995)/Heat (1995) - Bluray-1080p.mkv", ReleaseName: "Heat.1995.MULTi.1080p.BluRay.x264-GRP",
		Quality: core.QualityBluray1080p, Languages: []string{"fr", "multi"}, FormatScore: 100,
	})

	reader := newNameReader(f)
	reading, err := reader.ReadNames(ctx)
	if err != nil || reading != (app.NameReading{Read: 2, Changed: 1, Probed: 1}) {
		t.Fatalf("ReadNames() = %+v, %v; want two files read, one changed, one probed", reading, err)
	}
	if file := heldFile(t, f, twisters); !reflect.DeepEqual(file.Languages, []string{"en", "fr"}) || file.FormatScore != 100 ||
		file.Quality != core.QualityBluray2160p || file.TracksProbed {
		t.Errorf("Twisters = %+v; want en and fr, scored 100, its quality kept", file)
	}
	if file := heldFile(t, f, dune); !reflect.DeepEqual(file.Languages, []string{"en"}) || file.FormatScore != 0 {
		t.Errorf("Dune = %+v; want its probed tracks kept", file)
	}
	if file := heldFile(t, f, heat); !reflect.DeepEqual(file.Languages, []string{"fr", "multi"}) || file.FormatScore != 100 {
		t.Errorf("Heat = %+v; want the French of its indexer kept", file)
	}

	// Read again, nothing changes.
	if reading, err = reader.ReadNames(ctx); err != nil || reading != (app.NameReading{Read: 2, Probed: 1}) {
		t.Errorf("ReadNames() again = %+v, %v; want nothing changed", reading, err)
	}
}

func TestTheNameJobReadsEveryFileOnceThenOnlyThoseThatStateNoLanguage(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newImporter(t)

	// Holds French, but its name says English as well.
	inception := hold(t, f, "Inception", 2010, core.MediaFile{
		Path: "Inception (2010)/Inception (2010) [FR+EN] - Bluray-1080p.mkv", Quality: core.QualityBluray1080p, Languages: []string{"fr"},
	})
	// States no language.
	amelie := hold(t, f, "Amélie", 2001, core.MediaFile{
		Path: "Amélie (2001)/Amélie (2001) [FR] - WEBDL-1080p.mkv", Quality: core.QualityWebDL1080p, Languages: []string{},
	})

	// The first run after the upgrade reads every file.
	reader := newNameReader(f)
	if err := reader.ReadJob(ctx, ""); err != nil {
		t.Fatal(err)
	}
	if file := heldFile(t, f, inception); !reflect.DeepEqual(file.Languages, []string{"en", "fr"}) {
		t.Errorf("Inception after the first run = %v; want en and fr", file.Languages)
	}
	if file := heldFile(t, f, amelie); !reflect.DeepEqual(file.Languages, []string{"fr"}) {
		t.Errorf("Amélie after the first run = %v; want fr", file.Languages)
	}
	if revision, found, err := f.db.Setting(ctx, "library.name_reading_revision"); err != nil || !found || revision != "1" {
		t.Errorf("revision recorded = %q, %v, %v; want 1", revision, found, err)
	}

	// Afterwards, only the files that state no language are read.
	for _, file := range []core.MediaFile{heldFile(t, f, inception), heldFile(t, f, amelie)} {
		file.Languages = []string{"fr"}
		if file.MediaID == amelie.ID {
			file.Languages = []string{}
		}
		if err := f.db.SaveMediaFileReading(ctx, file); err != nil {
			t.Fatal(err)
		}
	}
	if err := reader.ReadJob(ctx, ""); err != nil {
		t.Fatal(err)
	}
	if file := heldFile(t, f, inception); !reflect.DeepEqual(file.Languages, []string{"fr"}) {
		t.Errorf("Inception after a daily run = %v; want it left alone, it states a language", file.Languages)
	}
	if file := heldFile(t, f, amelie); !reflect.DeepEqual(file.Languages, []string{"fr"}) {
		t.Errorf("Amélie after a daily run = %v; want fr read again", file.Languages)
	}
}
