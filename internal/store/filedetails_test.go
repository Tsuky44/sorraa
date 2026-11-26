package store_test

import (
	"context"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
)

// unitOf returns the unit of a series for a season and an episode, 0 for
// the season itself.
func unitOf(t *testing.T, media core.Media, season, episode int) core.Unit {
	t.Helper()

	for _, unit := range media.Units {
		if unit.SeasonNumber == season && unit.EpisodeNumber == episode {
			return unit
		}
	}
	t.Fatalf("no unit S%02dE%02d", season, episode)

	return core.Unit{}
}

func TestAProbedFileKeepsWhatItsProbeRead(t *testing.T) {
	t.Parallel()
	s := open(t, filepath.Join(t.TempDir(), "sorraa.db"))
	ctx := context.Background()

	film, err := s.CreateMedia(ctx, movie(t, 603, "The Matrix"))
	if err != nil {
		t.Fatal(err)
	}
	file := core.MediaFile{
		MediaID: film.ID, UnitID: film.Units[0].ID, VersionID: film.Versions[0].ID, Path: "The Matrix (1999).mkv", Size: 9000,
		Quality: core.QualityBluray1080p, Revision: 1, ImportedAt: time.Date(2026, 11, 26, 12, 0, 0, 0, time.UTC),
	}
	if file, err = s.SaveMediaFile(ctx, file); err != nil {
		t.Fatal(err)
	}
	stored := func() core.MediaFile {
		t.Helper()

		held, err := s.Media(ctx, film.ID)
		if err != nil {
			t.Fatal(err)
		}
		found, _ := held.FileOf(film.Units[0].ID, film.Versions[0].ID)

		return found
	}
	if got := stored(); got.MediaInfo.Probed() {
		t.Errorf("media info = %+v; want a file never probed", got.MediaInfo)
	}

	info := core.MediaInfo{
		Version: core.MediaInfoVersion, DurationSeconds: 8160, BitRate: 9000000,
		Video: &core.VideoStream{Codec: "h264", Width: 1920, Height: 800, BitDepth: 8, HDR: []string{}},
		Audio: []core.AudioStream{
			{Codec: "dts", Channels: 6, Layout: "5.1(side)", Language: "en", Default: true},
			{Codec: "ac3", Channels: 6, Language: "fr"},
		},
		Subtitles: []core.SubtitleStream{{Codec: "subrip", Language: "fr", Forced: true}, {Codec: "hdmv_pgs_subtitle"}},
	}
	file.MediaInfo, file.Languages, file.TracksProbed = info, []string{"en", "fr"}, true
	if err := s.SaveMediaFileTracks(ctx, file); err != nil {
		t.Fatalf("SaveMediaFileTracks() error = %v", err)
	}
	if got := stored(); !reflect.DeepEqual(got.MediaInfo, info) || !got.TracksProbed {
		t.Errorf("media info = %+v; want %+v", got.MediaInfo, info)
	}

	// An import in place of the file keeps what its own probe read.
	file.MediaInfo = core.MediaInfo{Version: core.MediaInfoVersion, Audio: []core.AudioStream{}, Subtitles: []core.SubtitleStream{}}
	if _, err := s.SaveMediaFile(ctx, file); err != nil {
		t.Fatal(err)
	}
	if got := stored(); !reflect.DeepEqual(got.MediaInfo, file.MediaInfo) {
		t.Errorf("media info after an import = %+v; want %+v", got.MediaInfo, file.MediaInfo)
	}
}

func TestTheHistoryOfAnEpisodeHoldsThatOfItsSeason(t *testing.T) {
	t.Parallel()
	s := open(t, filepath.Join(t.TempDir(), "sorraa.db"))
	ctx := context.Background()

	show, err := s.CreateMedia(ctx, series(t))
	if err != nil {
		t.Fatal(err)
	}
	season, pilot, second, other := unitOf(t, show, 1, 0), unitOf(t, show, 1, 1), unitOf(t, show, 1, 2), unitOf(t, show, 2, 1)
	at := time.Date(2026, 11, 26, 12, 0, 0, 0, time.UTC)
	for i, unitID := range []int64{season.ID, pilot.ID, second.ID, other.ID, 0} {
		event := core.Event{MediaID: show.ID, UnitID: unitID, Kind: core.EventGrabbed, ReleaseName: "release", At: at.Add(time.Duration(i) * time.Minute)}
		if err := s.RecordEvent(ctx, event); err != nil {
			t.Fatal(err)
		}
	}
	units := func(events []core.Event) []int64 {
		out := []int64{}
		for _, event := range events {
			out = append(out, event.UnitID)
		}

		return out
	}

	tests := []struct {
		name   string
		unitID int64
		want   []int64
	}{
		{name: "an episode, with its season", unitID: pilot.ID, want: []int64{pilot.ID, season.ID}},
		{name: "a season alone", unitID: season.ID, want: []int64{season.ID}},
		{name: "an episode of another season", unitID: other.ID, want: []int64{other.ID}},
		{name: "every unit", unitID: 0, want: []int64{0, other.ID, second.ID, pilot.ID, season.ID}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := s.UnitEvents(ctx, show.ID, tt.unitID, 0, 10)
			if err != nil || !reflect.DeepEqual(units(got), tt.want) {
				t.Errorf("UnitEvents(%d) = %v, %v; want %v", tt.unitID, units(got), err, tt.want)
			}
		})
	}
}

func TestUnitArrivalsTellAnUpgradeFromAFirstImport(t *testing.T) {
	t.Parallel()
	s := open(t, filepath.Join(t.TempDir(), "sorraa.db"))
	ctx := context.Background()

	show, err := s.CreateMedia(ctx, series(t))
	if err != nil {
		t.Fatal(err)
	}
	pilot, second := unitOf(t, show, 1, 1), unitOf(t, show, 1, 2)
	at := time.Date(2026, 11, 26, 12, 0, 0, 0, time.UTC)
	for i, event := range []core.Event{
		{UnitID: pilot.ID, Kind: core.EventImported},
		{UnitID: second.ID, Kind: core.EventImported},
		{UnitID: pilot.ID, Kind: core.EventUpgraded},
		{UnitID: second.ID, Kind: core.EventGrabbed},
	} {
		event.MediaID, event.At = show.ID, at.Add(time.Duration(i)*time.Minute)
		if err := s.RecordEvent(ctx, event); err != nil {
			t.Fatal(err)
		}
	}

	got, err := s.UnitArrivals(ctx, show.ID)
	want := map[int64]core.EventKind{pilot.ID: core.EventUpgraded, second.ID: core.EventImported}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("UnitArrivals() = %v, %v; want %v", got, err, want)
	}
}
