package app_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
	"github.com/Tsuky44/sorraa/internal/store"
)

// scoreGroup makes profile 1 give points to the releases of a group.
func scoreGroup(t *testing.T, db *store.Store, group string, points int) {
	t.Helper()
	ctx := context.Background()

	format, err := core.NewCustomFormat("Group "+group, []core.Condition{{Kind: core.ConditionGroup, Value: group}})
	if err != nil {
		t.Fatal(err)
	}
	if format, err = db.CreateCustomFormat(ctx, format); err != nil {
		t.Fatal(err)
	}
	profile, err := db.QualityProfile(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if profile, err = profile.WithFormatScores(map[int64]int{format.ID: points}, 0); err != nil {
		t.Fatal(err)
	}
	if err := db.UpdateQualityProfile(ctx, profile); err != nil {
		t.Fatal(err)
	}
}

// names lists the names of found releases, in their order.
func names(found []app.FoundRelease) []string {
	out := make([]string, 0, len(found))
	for _, release := range found {
		out = append(out, release.Release.Name)
	}

	return out
}

func TestASearchPutsAHealthyTorrentBeforeADyingOneThatScoresMore(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	db := openStore(t)
	noon := time.Date(2026, 10, 9, 12, 0, 0, 0, time.UTC)

	film, err := db.CreateMedia(ctx, mustMedia(t, core.TitleMetadata{
		Kind: core.MediaKindMovie, TMDBID: 603, Title: "The Matrix", ReleaseDate: time.Date(1999, 3, 31, 0, 0, 0, 0, time.UTC),
	}, noon))
	if err != nil {
		t.Fatal(err)
	}
	// One more point for the group of the dying torrent: before ADR 0034,
	// that point won over five hundred seeders.
	scoreGroup(t, db, "FEW", 1)

	const (
		dying   = "The.Matrix.1999.1080p.BluRay.x264-FEW"
		healthy = "The.Matrix.1999.1080p.BluRay.x264-MANY"
		usenet  = "The.Matrix.1999.1080p.BluRay.x264-NEWS"
		smaller = "The.Matrix.1999.720p.BluRay.x264-MANY"
	)
	searcher := &fakeSearcher{results: []app.IndexerResult{
		{Indexer: core.Indexer{ID: 1, Name: "Tracker"}, Releases: []core.Release{
			{IndexerID: 1, IndexerName: "Tracker", IndexerPriority: 25, Protocol: core.DownloadTorrent, Name: dying, Seeders: 1},
			{IndexerID: 1, IndexerName: "Tracker", IndexerPriority: 25, Protocol: core.DownloadTorrent, Name: healthy, Seeders: 500},
			{IndexerID: 1, IndexerName: "Tracker", IndexerPriority: 25, Protocol: core.DownloadTorrent, Name: smaller, Seeders: 900},
		}},
		{Indexer: core.Indexer{ID: 2, Name: "Usenet"}, Releases: []core.Release{
			{IndexerID: 2, IndexerName: "Usenet", IndexerPriority: 10, Protocol: core.DownloadUsenet, Name: usenet},
		}},
	}}
	releases := app.NewReleases(db, db, storedLibrary{db}, searcher, db, db, func() time.Time { return noon })

	search, err := releases.Search(ctx, app.ReleaseSearchRequest{MediaID: film.ID})
	if err != nil {
		t.Fatal(err)
	}
	// The quality first, whatever the health; within 1080p the healthy
	// torrent and the usenet release, which tells no seeders, stand
	// together and the indexer asked first settles; the dying torrent
	// comes last of its quality despite its point.
	if want := []string{usenet, healthy, dying, smaller}; !slices.Equal(names(search.Releases), want) {
		t.Errorf("order = %v\nwant %v", names(search.Releases), want)
	}
	for _, found := range search.Releases {
		if found.Release.Name == dying && (found.Decision.Health != core.HealthWeak || found.Decision.FormatScore != 1) {
			t.Errorf("the dying torrent was weighed %+v, want weak and scoring 1", found.Decision)
		}
	}
}

func TestASearchForAnEpisodeRanksASeasonPackAfterTheEpisode(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	db := openStore(t)
	noon := time.Date(2026, 10, 9, 12, 0, 0, 0, time.UTC)
	aired := noon.AddDate(-1, 0, 0)

	show, err := db.CreateMedia(ctx, mustMedia(t, core.TitleMetadata{
		Kind: core.MediaKindSeries, TMDBID: 1396, Title: "Breaking Bad", ReleaseDate: aired,
		Seasons: []core.SeasonMetadata{{Number: 1, Title: "Season 1", Episodes: []core.EpisodeMetadata{
			{Number: 1, Title: "Pilot", ReleaseDate: aired}, {Number: 2, Title: "Second", ReleaseDate: aired},
		}}},
	}, noon))
	if err != nil {
		t.Fatal(err)
	}
	const (
		pack    = "Breaking.Bad.S01.1080p.BluRay.x264-GRP"
		episode = "Breaking.Bad.S01E01.720p.WEB-DL.x264-GRP"
	)
	searcher := &fakeSearcher{results: []app.IndexerResult{{
		Indexer: core.Indexer{ID: 1, Name: "Tracker"},
		Releases: []core.Release{
			{IndexerID: 1, Protocol: core.DownloadTorrent, Name: pack, Seeders: 50},
			{IndexerID: 1, Protocol: core.DownloadTorrent, Name: episode, Seeders: 50},
		},
	}}}
	releases := app.NewReleases(db, db, storedLibrary{db}, searcher, db, db, func() time.Time { return noon })
	pilot := show.Units[1]

	// By default the pack is taken, but the episode, of a lower quality,
	// comes first.
	search, err := releases.Search(ctx, app.ReleaseSearchRequest{MediaID: show.ID, UnitID: pilot.ID})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{episode, pack}; !slices.Equal(names(search.Releases), want) || !search.Releases[1].Decision.Accepted || !search.Releases[1].Decision.AfterEpisodes {
		t.Fatalf("order = %v, decisions %+v; want the episode first and the pack accepted after it", names(search.Releases), search.Releases)
	}

	// A profile that takes only the episode says why it leaves the pack.
	profile, err := db.QualityProfile(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	rules := profile.Rules
	rules.PackForEpisode = core.PackRejected
	if profile, err = profile.WithRules(rules); err != nil {
		t.Fatal(err)
	}
	if err := db.UpdateQualityProfile(ctx, profile); err != nil {
		t.Fatal(err)
	}
	search, err = releases.Search(ctx, app.ReleaseSearchRequest{MediaID: show.ID, UnitID: pilot.ID})
	if err != nil {
		t.Fatal(err)
	}
	if got := search.Releases[1].Decision; got.Accepted || !slices.Equal(reasonsOf(got), []core.RejectionReason{core.RejectPackForEpisode}) {
		t.Errorf("pack decision = %+v, want it rejected as a pack for one episode", got)
	}

	// The season itself is still served by the pack.
	search, err = releases.Search(ctx, app.ReleaseSearchRequest{MediaID: show.ID, UnitID: show.Units[0].ID})
	if err != nil {
		t.Fatal(err)
	}
	if search.Releases[0].Release.Name != pack || !search.Releases[0].Decision.Accepted {
		t.Errorf("season search = %v, want the pack accepted first", names(search.Releases))
	}
}

func reasonsOf(decision core.Decision) []core.RejectionReason {
	out := []core.RejectionReason{}
	for _, rejection := range decision.Rejections {
		out = append(out, rejection.Reason)
	}

	return out
}
