package app_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
	"github.com/Tsuky44/sorraa/internal/fileops"
)

// segmentedMeta is a series the source lists by segments: its season 1 has
// six episodes aired two a day, which its releases number as three.
func segmentedMeta() core.TitleMetadata {
	var episodes []core.EpisodeMetadata
	for number := 1; number <= 6; number++ {
		episodes = append(episodes, core.EpisodeMetadata{
			Number: number, Title: "Segment " + string(rune('0'+number)),
			ReleaseDate: time.Date(2022, 8, 1+7*((number-1)/2), 0, 0, 0, 0, time.UTC),
		})
	}

	return core.TitleMetadata{
		Kind: core.MediaKindSeries, TMDBID: 127635, Title: "Spidey", ReleaseDate: time.Date(2021, 8, 6, 0, 0, 0, 0, time.UTC), RuntimeMinutes: 12,
		Seasons: []core.SeasonMetadata{{Number: 1, Title: "Season 1", Episodes: episodes}},
	}
}

func TestAPackThatJoinsEpisodesIsImportedByItsRuns(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newImporter(t)
	series := f.media(t, segmentedMeta())

	const release = "Spidey.S01.MULTi.1080p.WEB-DL.H264-GRP"
	for _, episode := range []string{"01", "02", "03"} {
		f.download(t, release+"/Spidey.S01E"+episode+".MULTi.1080p.WEB-DL.H264-GRP.mkv", 1000)
	}
	grab := f.completed(t, series, series.Units[0].ID, release, "/remote/"+release)

	result, err := f.importer.Import(ctx, grab.ID)
	if err != nil {
		t.Fatalf("Import() error = %v", err)
	}
	if len(result.Imported) != 3 {
		t.Fatalf("Import() imported %+v, want the three files", result.Imported)
	}
	held, err := f.db.Media(ctx, series.ID)
	if err != nil {
		t.Fatal(err)
	}
	if want := []core.JoinedSeason{{Season: 1, Per: 2}}; !reflect.DeepEqual(held.Joins, want) {
		t.Errorf("Joins = %+v, want %+v", held.Joins, want)
	}
	// Each file holds the two segments of its airing, and is named by them.
	paths := map[int]string{}
	for _, file := range held.Files {
		for _, unit := range held.Units {
			if unit.ID == file.UnitID {
				paths[unit.EpisodeNumber] = file.Path
			}
		}
	}
	if len(paths) != 6 || paths[3] != paths[4] || paths[1] == paths[3] {
		t.Fatalf("files by episode = %v; want each airing in one file for its two episodes", paths)
	}
	if !strings.Contains(paths[3], "S01E03-E04") || !f.inLibrary(paths[3]) {
		t.Errorf("file of episodes 3 and 4 = %q, want it in the library, named S01E03-E04", paths[3])
	}
}

func TestAJoinTheFilesHeldShowIsProposedThenApplied(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newImporter(t)
	series := f.media(t, segmentedMeta())
	now := func() time.Time { return f.now }
	removal := app.NewLibraryRemoval(f.db, fileops.New(f.db, now)).WithEvents(f.db, now)
	joins := app.NewEpisodeJoins(f.db, storedLibrary{f.db}, f.db, removal, slog.New(slog.NewTextHandler(io.Discard, nil)))

	// The pack was taken one for one on episodes 1 to 3, before sorraa
	// knew of joins; an older file of the third airing sits on episode 5.
	const pack = "Spidey.S01.MULTi.1080p.WEB-DL.H264-GRP"
	episode := func(number int) core.Unit {
		for _, unit := range series.Units {
			if unit.Kind == core.UnitKindEpisode && unit.EpisodeNumber == number {
				return unit
			}
		}
		t.Fatalf("no episode %d", number)

		return core.Unit{}
	}
	hold := func(number int, path, release string, score int) {
		f.download(t, "../library/"+path, 10)
		if _, err := f.db.SaveMediaFile(ctx, core.MediaFile{
			MediaID: series.ID, UnitID: episode(number).ID, VersionID: series.Versions[0].ID, RootFolderID: f.root.ID,
			Path: path, Size: 10, Quality: core.QualityWebDL1080p, FormatScore: score, ReleaseName: release, ImportedAt: f.now,
			MediaInfo: core.MediaInfo{Version: core.MediaInfoVersion, DurationSeconds: 24 * 60},
		}); err != nil {
			t.Fatal(err)
		}
	}
	hold(1, "Spidey/S01E01.mkv", pack, 2300)
	hold(2, "Spidey/S01E02.mkv", pack, 2300)
	hold(3, "Spidey/S01E03.mkv", pack, 2300)
	hold(5, "Spidey/old/S01E05.mkv", "", 1500)

	seasons, err := joins.Seasons(ctx, series.ID)
	if err != nil || len(seasons) != 1 {
		t.Fatalf("Seasons() = %+v, %v; want season 1 proposed", seasons, err)
	}
	proposed := seasons[0]
	if proposed.State != app.JoinProposed || proposed.Per != 2 || proposed.Episodes != 6 || len(proposed.Plan.Links) != 3 || len(proposed.Plan.Duplicates) != 1 {
		t.Errorf("Seasons()[0] = %+v; want a join by 2 proposed, three files relinked and one duplicate", proposed)
	}

	// Files of two episodes do not last runs of three: nothing moves.
	if _, err := joins.Set(ctx, series.ID, 1, 3, true); !errors.Is(err, core.ErrInvalid) {
		t.Errorf("Set(per 3, files of two episodes) error = %v; want %v", err, core.ErrInvalid)
	}
	if after, err := f.db.Media(ctx, series.ID); err != nil || len(after.Joins) != 0 {
		t.Errorf("Joins after a join refused = %+v, %v; want none recorded", after.Joins, err)
	}
	updated, err := joins.Set(ctx, series.ID, 1, 2, true)
	if err != nil {
		t.Fatalf("Set() error = %v", err)
	}
	held := map[int]string{}
	for _, file := range updated.Files {
		for _, unit := range updated.Units {
			if unit.ID == file.UnitID {
				held[unit.EpisodeNumber] = file.Path
			}
		}
	}
	want := map[int]string{
		1: "Spidey/S01E01.mkv", 2: "Spidey/S01E01.mkv", 3: "Spidey/S01E02.mkv", 4: "Spidey/S01E02.mkv", 5: "Spidey/S01E03.mkv", 6: "Spidey/S01E03.mkv",
	}
	if !reflect.DeepEqual(held, want) {
		t.Errorf("files by episode = %v\nwant %v", held, want)
	}
	if f.inLibrary("Spidey/old/S01E05.mkv") {
		t.Error("the duplicate is still in the library, want it in the trash")
	}
	if !slices.ContainsFunc(updated.Joins, func(join core.JoinedSeason) bool { return join.Season == 1 && join.Per == 2 }) {
		t.Errorf("Joins = %+v, want season 1 joined by 2", updated.Joins)
	}
	seasons, err = joins.Seasons(ctx, series.ID)
	if err != nil || len(seasons) != 1 || seasons[0].State != app.JoinJoined || !seasons[0].Plan.Empty() {
		t.Errorf("Seasons() after = %+v, %v; want season 1 joined with nothing left to do", seasons, err)
	}

	// Taken back, the season is kept as numbered and its files stay.
	if updated, err = joins.Set(ctx, series.ID, 1, 1, false); err != nil || len(updated.Files) != 6 {
		t.Errorf("Set(per 1) = %d files, %v; want the files left as they are", len(updated.Files), err)
	}
	if seasons, err = joins.Seasons(ctx, series.ID); err != nil || len(seasons) != 1 || seasons[0].State != app.JoinKept {
		t.Errorf("Seasons() kept = %+v, %v; want season 1 kept", seasons, err)
	}
}
