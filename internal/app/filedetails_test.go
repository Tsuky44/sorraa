package app_test

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
	"github.com/Tsuky44/sorraa/internal/store"
)

// heldFilm adds a film to the library with the file its version holds.
func heldFilm(t *testing.T, db *store.Store, tmdbID int64, file core.MediaFile) core.Media {
	t.Helper()
	ctx := context.Background()
	at := time.Date(2026, 11, 26, 14, 39, 0, 0, time.UTC)

	film, err := db.CreateMedia(ctx, mustMedia(t, core.TitleMetadata{
		Kind: core.MediaKindMovie, TMDBID: tmdbID, Title: "The Matrix", OriginalLanguage: "en",
		ReleaseDate: time.Date(1999, 3, 31, 0, 0, 0, 0, time.UTC),
	}, at))
	if err != nil {
		t.Fatal(err)
	}
	file.MediaID, file.UnitID, file.VersionID, file.ImportedAt = film.ID, film.Units[0].ID, film.Versions[0].ID, at
	if _, err := db.SaveMediaFile(ctx, file); err != nil {
		t.Fatal(err)
	}

	return film
}

func TestFileDetailsTellWhatAFileIs(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	db := openStore(t)
	scoreGroup(t, db, "PopHD", 300)
	profile, err := db.QualityProfile(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}

	// A file taken over from another tool: no release, a name that says
	// its group, a score worked out before the profile changed.
	film := heldFilm(t, db, 603, core.MediaFile{
		Path: "The Matrix (1999)/The.Matrix.1999.1080p.BluRay.x264-PopHD.mkv", Size: 9_000_000_000,
		Quality: core.QualityBluray1080p, Revision: 1, Languages: []string{"fr"}, FormatScore: 100,
	})
	if err := db.RecordEvent(ctx, core.Event{MediaID: film.ID, UnitID: film.Units[0].ID, Kind: core.EventUpgraded, At: time.Now()}); err != nil {
		t.Fatal(err)
	}

	details, err := app.NewFileDetails(storedLibrary{db}, db, db, db).Files(ctx, film.ID)
	if err != nil {
		t.Fatalf("Files() error = %v", err)
	}
	if len(details.Files) != 1 {
		t.Fatalf("Files() = %+v; want the one file", details.Files)
	}
	got := details.Files[0]
	if got.NameFromRelease || got.Name.Group != "PopHD" || got.Name.VideoCodec != "h264" || got.Name.Resolution != 1080 {
		t.Errorf("name = %+v (from release %v); want what the name of the file says", got.Name, got.NameFromRelease)
	}
	if len(got.Formats) != 1 || got.Formats[0].Name != "Group PopHD" || got.Formats[0].Score != 300 || got.CurrentFormatScore != 300 {
		t.Errorf("formats = %+v, %d; want the group format of the profile as it is now", got.Formats, got.CurrentFormatScore)
	}
	if got.File.FormatScore != 100 {
		t.Errorf("stored score = %d; want the one of the import kept", got.File.FormatScore)
	}
	if !got.Upgraded {
		t.Error("upgraded = false; want the latest import of the unit, an upgrade, told")
	}
	if want := !profile.CutoffMet(core.QualityBluray1080p); got.BelowCutoff != want {
		t.Errorf("below cutoff = %v; want %v for a cutoff of %s", got.BelowCutoff, want, profile.Cutoff)
	}
	terms := profile.Terms()
	if want := []app.VersionTerms{{VersionID: film.Versions[0].ID, Profile: &terms}}; !reflect.DeepEqual(details.Versions, want) {
		t.Errorf("versions = %+v; want the terms of profile 1", details.Versions)
	}
}

func TestFileDetailsReadTheReleaseAFileCameFrom(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	db := openStore(t)

	film := heldFilm(t, db, 604, core.MediaFile{
		Path: "The Matrix (1999)/The Matrix (1999) Bluray-2160p.mkv", Size: 6_000_000_000, Quality: core.QualityBluray2160p, Revision: 1,
		ReleaseName: "The.Matrix.1999.MULTI.VFF.2160p.BluRay.4KLight.DV.HDR10Plus.EAC3.5.1.x265-SpK79", GrabID: 7,
	})
	if err := db.RecordEvent(ctx, core.Event{MediaID: film.ID, UnitID: film.Units[0].ID, Kind: core.EventImported, At: time.Now()}); err != nil {
		t.Fatal(err)
	}

	details, err := app.NewFileDetails(storedLibrary{db}, db, db, db).Files(ctx, film.ID)
	if err != nil || len(details.Files) != 1 {
		t.Fatalf("Files() = %+v, %v; want the one file", details, err)
	}
	got := details.Files[0]
	if !got.NameFromRelease || got.Name.Group != "SpK79" || got.Name.VideoCodec != "h265" || got.Name.AudioChannels != "5.1" {
		t.Errorf("name = %+v (from release %v); want what the release name says", got.Name, got.NameFromRelease)
	}
	if got.Upgraded {
		t.Error("upgraded = true; want a first import told apart")
	}
}

func TestFileDetailsOfAnUnknownMedia(t *testing.T) {
	t.Parallel()

	db := openStore(t)
	if _, err := app.NewFileDetails(storedLibrary{db}, db, db, db).Files(context.Background(), 99); !errors.Is(err, core.ErrMediaNotFound) {
		t.Errorf("Files() error = %v; want core.ErrMediaNotFound", err)
	}
}
