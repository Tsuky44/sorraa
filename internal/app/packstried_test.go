package app_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
)

// TMDb counts in some seasons episodes no release holds: a pack was taken
// for them, then another, for ever (ADR 0085). Two packs tried without them
// are enough to know.
func TestPacksStopBeingTakenForEpisodesNoneHolds(t *testing.T) {
	t.Parallel()
	noon := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	aired := noon.AddDate(-1, 0, 0)
	const pack = "Mashle.S01.1080p.WEB-DL.x264-NEW"

	taken := func(name string, status core.GrabStatus, at time.Time) core.Grab {
		return core.Grab{
			ReleaseName: name, Status: status, GrabbedAt: at, Protocol: core.DownloadTorrent,
			GUID: name, DownloadID: name, Indexer: "Tracker", DownloadClient: "qBittorrent",
		}
	}
	one := taken("Mashle.S01.1080p.WEB-DL.x264-ONE", core.GrabImported, noon.AddDate(0, 0, -3))
	two := taken("Mashle.S01.1080p.WEB-DL.x264-TWO", core.GrabUnneeded, noon.AddDate(0, 0, -2))

	for _, tc := range []struct {
		name  string
		held  []int
		grabs []core.Grab
		// missing are the episodes the pack is taken for beside those it
		// improves; nil when it is not taken, unless emptied.
		missing []int
		// emptied is a season with no file: any pack is good for it.
		emptied bool
	}{
		{name: "nothing tried", held: []int{1, 2}, missing: []int{3, 4}},
		{name: "one pack tried", held: []int{1, 2}, grabs: []core.Grab{one}, missing: []int{3, 4}},
		{name: "two packs tried", held: []int{1, 2}, grabs: []core.Grab{one, two}},
		{name: "the same pack twice", held: []int{1, 2}, grabs: []core.Grab{one, one}, missing: []int{3, 4}},
		{
			name: "one of them failed", held: []int{1, 2}, missing: []int{3, 4},
			grabs: []core.Grab{one, taken("Mashle.S01.1080p.WEB-DL.x264-BAD", core.GrabFailed, noon)},
		},
		{
			name: "taken while the season came out", held: []int{1, 2}, missing: []int{3, 4},
			grabs: []core.Grab{one, taken("Mashle.S01.1080p.WEB-DL.x264-EARLY", core.GrabImported, aired.AddDate(0, 0, 5))},
		},
		{name: "a season emptied since", grabs: []core.Grab{one, two}, emptied: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			ctx := context.Background()
			db := openStore(t)
			episodes := make([]core.EpisodeMetadata, 0, 4)
			for number := 1; number <= 4; number++ {
				episodes = append(episodes, core.EpisodeMetadata{Number: number, Title: "Episode " + string(rune('0'+number)), ReleaseDate: aired})
			}
			show, err := db.CreateMedia(ctx, mustMedia(t, core.TitleMetadata{
				Kind: core.MediaKindSeries, TMDBID: 204832, Title: "Mashle", ReleaseDate: aired,
				Seasons: []core.SeasonMetadata{{Number: 1, Title: "Season 1", Episodes: episodes}},
			}, noon))
			if err != nil {
				t.Fatal(err)
			}
			version := show.Versions[0].ID
			for _, episode := range tc.held {
				unit := show.Units[episode] // the season comes first
				if _, err := db.SaveMediaFile(ctx, core.MediaFile{
					MediaID: show.ID, UnitID: unit.ID, VersionID: version, Path: unit.Title + ".mkv", Quality: core.QualityBluray1080p, ImportedAt: noon,
				}); err != nil {
					t.Fatal(err)
				}
			}
			for _, grab := range tc.grabs {
				grab.MediaID, grab.UnitID, grab.VersionID = show.ID, show.Units[0].ID, version
				if _, err := db.CreateGrab(ctx, grab); err != nil {
					t.Fatal(err)
				}
			}

			searcher := &fakeSearcher{results: []app.IndexerResult{{
				Indexer:  core.Indexer{ID: 1, Name: "Tracker"},
				Releases: []core.Release{{IndexerID: 1, Protocol: core.DownloadTorrent, Name: pack}},
			}}}
			releases := app.NewReleases(db, db, storedLibrary{db}, searcher, db, db, func() time.Time { return noon })
			found, err := releases.Recent(ctx)
			if err != nil {
				t.Fatal(err)
			}
			var missing []int
			for _, release := range found {
				missing = release.Decision.MissingEpisodes
			}
			if !slices.Equal(missing, tc.missing) || (len(found) > 0) != (tc.missing != nil || tc.emptied) {
				t.Errorf("taken for %v (%d releases); want %v", missing, len(found), tc.missing)
			}
		})
	}
}
