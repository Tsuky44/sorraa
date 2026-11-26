package app_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
)

// fakeProber answers with tracks by file name, or fails.
type fakeProber struct {
	tracks core.Tracks
	err    error
}

func (p fakeProber) Probe(context.Context, string, string) (core.Tracks, error) {
	return p.tracks, p.err
}

func importMulti(t *testing.T, prober app.TrackProber) (importFixture, core.Media, core.MediaFile) {
	t.Helper()
	ctx := context.Background()
	f := newImporter(t)
	f.importer.WithTrackProber(prober, f.db)
	film := f.media(t, core.TitleMetadata{Kind: core.MediaKindMovie, TMDBID: 603, Title: "The Matrix", ReleaseDate: time.Date(1999, 3, 31, 0, 0, 0, 0, time.UTC)})

	const release = "The.Matrix.1999.MULTi.1080p.BluRay.x264-GRP"
	f.download(t, release+"/the.matrix.mkv", 5000)
	grab := f.completed(t, film, film.Units[0].ID, release, "/remote/"+release)
	if _, err := f.importer.Import(ctx, grab.ID); err != nil {
		t.Fatalf("Import() error = %v", err)
	}
	held, err := storedLibrary{f.db}.Media(ctx, film.ID)
	if err != nil {
		t.Fatal(err)
	}
	file, found := held.FileOf(film.Units[0].ID, film.Versions[0].ID)
	if !found {
		t.Fatal("the version holds no file")
	}

	return f, film, file
}

func TestImportKeepsTheTracksOfTheFile(t *testing.T) {
	t.Parallel()

	// A MULTi release whose file holds no French track.
	_, _, file := importMulti(t, fakeProber{tracks: core.Tracks{Audio: []string{"en"}, Subtitles: []string{"fr"}}})
	if !file.TracksProbed || !reflect.DeepEqual(file.Languages, []string{"en"}) || !reflect.DeepEqual(file.SubtitleLanguages, []string{"fr"}) {
		t.Errorf("file = %+v; want the tracks read in the file, not the multi of its name", file)
	}

	profile, err := core.QualityProfile{Qualities: []core.Quality{core.QualityBluray1080p}, Cutoff: core.QualityBluray1080p, UpgradesAllowed: true}.WithLanguages([]string{"fr"}, false)
	if err != nil {
		t.Fatal(err)
	}
	vf := core.ReleaseInfo{Source: core.SourceBluray, Resolution: 1080, Revision: 1, Languages: []string{"fr"}}
	if got := core.Decide(core.Target{Profile: profile, Held: ptr(file.Held())}, vf); !got.Upgrade {
		t.Errorf("a VF release over a file without French audio: %+v; want an upgrade", got)
	}
}

func TestImportFallsBackOnTheNameWithoutProbe(t *testing.T) {
	t.Parallel()

	for name, prober := range map[string]app.TrackProber{
		"no prober":           nil,
		"ffprobe is missing":  fakeProber{err: errors.New("ffprobe is not available")},
		"tracks tell nothing": fakeProber{},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			_, _, file := importMulti(t, prober)
			if file.TracksProbed || !reflect.DeepEqual(file.Languages, []string{"multi"}) {
				t.Errorf("file = %+v; want the languages of the name, not probed", file)
			}
		})
	}
}

func TestProbeLibraryReadsFilesAlreadyPlaced(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	f, film, file := importMulti(t, nil)
	if file.TracksProbed {
		t.Fatal("the file was probed without a prober")
	}
	if _, err := f.importer.ProbeLibrary(ctx); !errors.Is(err, app.ErrNoTrackProber) {
		t.Errorf("ProbeLibrary() without a prober error = %v, want %v", err, app.ErrNoTrackProber)
	}

	f.importer.WithTrackProber(fakeProber{tracks: core.Tracks{Audio: []string{"ja", "fr"}, Media: probedMedia()}}, f.db)
	report, err := f.importer.ProbeLibrary(ctx)
	if err != nil || report.Probed != 1 {
		t.Fatalf("ProbeLibrary() = %+v, %v; want one file probed", report, err)
	}
	held, err := storedLibrary{f.db}.Media(ctx, film.ID)
	if err != nil {
		t.Fatal(err)
	}
	file, _ = held.FileOf(film.Units[0].ID, film.Versions[0].ID)
	if !file.TracksProbed || !reflect.DeepEqual(file.Languages, []string{"ja", "fr"}) || !reflect.DeepEqual(file.MediaInfo, probedMedia()) {
		t.Errorf("file = %+v; want the tracks and the streams read", file)
	}

	// A second pass leaves the file as it is.
	if report, err = f.importer.ProbeLibrary(ctx); err != nil || report.Probed != 0 || report.Skipped != 1 {
		t.Errorf("ProbeLibrary() again = %+v, %v; want the file skipped", report, err)
	}
}

// probedMedia is what a probe reads in a 4K file with two audio tracks.
func probedMedia() core.MediaInfo {
	return core.MediaInfo{
		Version: core.MediaInfoVersion, DurationSeconds: 8160, BitRate: 15000000,
		Video: &core.VideoStream{Codec: "hevc", Width: 3840, Height: 2160, BitDepth: 10, HDR: []string{core.HDR10}},
		Audio: []core.AudioStream{
			{Codec: "eac3", Channels: 6, Layout: "5.1(side)", Language: "ja", Default: true},
			{Codec: "eac3", Channels: 6, Layout: "5.1(side)", Language: "fr"},
		},
		Subtitles: []core.SubtitleStream{{Codec: "subrip", Language: "fr", Forced: true}},
	}
}

func TestImportKeepsWhatTheProbeRead(t *testing.T) {
	t.Parallel()

	_, _, file := importMulti(t, fakeProber{tracks: core.Tracks{Audio: []string{"ja", "fr"}, Subtitles: []string{"fr"}, Media: probedMedia()}})
	if !reflect.DeepEqual(file.MediaInfo, probedMedia()) {
		t.Errorf("file media info = %+v; want what the probe read", file.MediaInfo)
	}
}

func TestProbeLibraryReadsAgainTheFilesProbedForTheirTracksAlone(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	// Before ADR 0044 a probe read the languages alone.
	f, film, file := importMulti(t, fakeProber{tracks: core.Tracks{Audio: []string{"en"}}})
	if !file.TracksProbed || file.MediaInfo.Probed() {
		t.Fatalf("file = %+v; want its tracks probed, not its streams", file)
	}

	f.importer.WithTrackProber(fakeProber{tracks: core.Tracks{Audio: []string{"ja", "fr"}, Media: probedMedia()}}, f.db)
	if report, err := f.importer.ProbeLibrary(ctx); err != nil || report.Probed != 1 {
		t.Fatalf("ProbeLibrary() = %+v, %v; want the file probed again", report, err)
	}
	held, err := storedLibrary{f.db}.Media(ctx, film.ID)
	if err != nil {
		t.Fatal(err)
	}
	file, _ = held.FileOf(film.Units[0].ID, film.Versions[0].ID)
	if !reflect.DeepEqual(file.MediaInfo, probedMedia()) || !reflect.DeepEqual(file.Languages, []string{"ja", "fr"}) {
		t.Errorf("file = %+v; want the streams and the tracks read", file)
	}
}

func TestProbeLibraryKeepsTheNameOfFilesWhoseTracksTellNoLanguage(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	f, film, _ := importMulti(t, nil)
	silent := probedMedia()
	silent.Audio = []core.AudioStream{{Codec: "aac", Channels: 2}}
	f.importer.WithTrackProber(fakeProber{tracks: core.Tracks{Media: silent}}, f.db)
	if report, err := f.importer.ProbeLibrary(ctx); err != nil || report.Probed != 1 {
		t.Fatalf("ProbeLibrary() = %+v, %v; want the file probed", report, err)
	}
	held, err := storedLibrary{f.db}.Media(ctx, film.ID)
	if err != nil {
		t.Fatal(err)
	}
	file, _ := held.FileOf(film.Units[0].ID, film.Versions[0].ID)
	if file.TracksProbed || !reflect.DeepEqual(file.Languages, []string{"multi"}) || !reflect.DeepEqual(file.MediaInfo, silent) {
		t.Errorf("file = %+v; want its streams, and the languages of its name", file)
	}
	if report, err := f.importer.ProbeLibrary(ctx); err != nil || report.Skipped != 1 {
		t.Errorf("ProbeLibrary() again = %+v, %v; want the file skipped", report, err)
	}
}

func TestProbeLibraryStopsWhenTheProbeCannotRun(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	f, _, _ := importMulti(t, nil)
	f.importer.WithTrackProber(fakeProber{err: fmt.Errorf("ffprobe is not available: %w", core.ErrProbeUnavailable)}, f.db)
	report, err := f.importer.ProbeLibrary(ctx)
	if !errors.Is(err, core.ErrProbeUnavailable) || report != (app.ProbeReport{}) {
		t.Errorf("ProbeLibrary() = %+v, %v; want a stop at the first file, with core.ErrProbeUnavailable", report, err)
	}
	// The periodic job waits for the next pass instead of failing.
	if err := f.importer.ProbeJob(ctx, ""); err != nil {
		t.Errorf("ProbeJob() error = %v; want nil", err)
	}
}

func ptr[T any](v T) *T { return &v }
