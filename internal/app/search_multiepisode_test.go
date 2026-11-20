package app_test

import (
	"context"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
	"github.com/Tsuky44/sorraa/internal/store"
)

// A release of several episodes is for each of them: none of them is taken
// again while it downloads, and it is not taken while one of them is.
func TestRecentKnowsEveryEpisodeOfARelease(t *testing.T) {
	t.Parallel()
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
	noon := time.Date(2026, 10, 9, 12, 0, 0, 0, time.UTC)
	aired := noon.AddDate(-1, 0, 0)
	var episodes []core.EpisodeMetadata
	for number := 1; number <= 4; number++ {
		episodes = append(episodes, core.EpisodeMetadata{Number: number, Title: "Episode", ReleaseDate: aired})
	}
	show, err := db.CreateMedia(ctx, mustMedia(t, core.TitleMetadata{
		Kind: core.MediaKindSeries, TMDBID: 1396, Title: "Breaking Bad", ReleaseDate: aired,
		Seasons: []core.SeasonMetadata{{Number: 1, Title: "Season 1", Episodes: episodes}},
	}, noon))
	if err != nil {
		t.Fatal(err)
	}
	episode := func(number int) int64 {
		for _, unit := range show.Units {
			if unit.Kind == core.UnitKindEpisode && unit.EpisodeNumber == number {
				return unit.ID
			}
		}
		t.Fatalf("no episode %d", number)

		return 0
	}

	feed := []string{
		"Breaking.Bad.S01E01E02.1080p.WEB-DL.H264-GRP",
		"Breaking.Bad.S01E02.1080p.WEB-DL.H264-GRP",
		"Breaking.Bad.S01E03E04.1080p.WEB-DL.H264-GRP",
		"Breaking.Bad.S01E04.1080p.WEB-DL.H264-GRP",
	}
	var offered []core.Release
	for _, name := range feed {
		offered = append(offered, core.Release{IndexerID: 1, Protocol: core.DownloadTorrent, Name: name})
	}
	searcher := &fakeSearcher{results: []app.IndexerResult{{Indexer: core.Indexer{ID: 1, Name: "Tracker"}, Releases: offered}}}
	releases := app.NewReleases(db, db, storedLibrary{db}, searcher, db, db, func() time.Time { return noon })

	// The first two episodes download as one release, taken for the first;
	// the fourth downloads alone.
	for _, grab := range []core.Grab{
		{UnitID: episode(1), ReleaseName: "Breaking.Bad.S01E01E02.720p.HDTV.x264-OLD"},
		{UnitID: episode(4), ReleaseName: "Breaking.Bad.S01E04.720p.HDTV.x264-OLD"},
	} {
		grab.MediaID, grab.VersionID, grab.Protocol, grab.Status, grab.GrabbedAt = show.ID, show.Versions[0].ID, core.DownloadTorrent, core.GrabDownloading, noon
		if _, err := db.CreateGrab(ctx, grab); err != nil {
			t.Fatal(err)
		}
	}

	found, err := releases.Recent(ctx)
	if err != nil {
		t.Fatalf("Recent() error = %v", err)
	}
	got := []string{}
	for _, release := range found {
		got = append(got, release.Release.Name)
	}
	slices.Sort(got)
	// Nothing for the second episode, which downloads with the first;
	// nothing for the third either, whose release brings the fourth again.
	if want := []string{}; !reflect.DeepEqual(got, want) {
		t.Errorf("Recent() = %v, want %v", got, want)
	}
}
