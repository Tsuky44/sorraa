package app_test

import (
	"context"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
	"github.com/Tsuky44/sorraa/internal/store"
)

func openStore(t *testing.T) *store.Store {
	t.Helper()

	db, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "sorraa.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("close store: %v", err)
		}
	})

	return db
}

func TestASeasonPackIsWeighedAgainstTheEpisodesHeld(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	db := openStore(t)
	noon := time.Date(2026, 10, 9, 12, 0, 0, 0, time.UTC)
	aired := noon.AddDate(-1, 0, 0)

	show, err := db.CreateMedia(ctx, mustMedia(t, core.TitleMetadata{
		Kind: core.MediaKindSeries, TMDBID: 1396, Title: "Breaking Bad", ReleaseDate: aired,
		Seasons: []core.SeasonMetadata{{Number: 1, Title: "Season 1", Episodes: []core.EpisodeMetadata{
			{Number: 1, Title: "Pilot", ReleaseDate: aired}, {Number: 2, Title: "Second", ReleaseDate: aired}, {Number: 3, Title: "Third", ReleaseDate: aired},
		}}},
	}, noon))
	if err != nil {
		t.Fatal(err)
	}
	season := show.Units[0]
	hold := func(episode int, quality core.Quality) {
		t.Helper()

		unit := show.Units[episode] // the season comes first
		if _, err := db.SaveMediaFile(ctx, core.MediaFile{
			MediaID: show.ID, UnitID: unit.ID, VersionID: show.Versions[0].ID, Path: unit.Title + ".mkv", Quality: quality, ImportedAt: noon,
		}); err != nil {
			t.Fatal(err)
		}
	}
	const pack = "Breaking.Bad.S01.1080p.BluRay.x264-GRP"
	searcher := &fakeSearcher{results: []app.IndexerResult{{
		Indexer:  core.Indexer{ID: 1, Name: "Tracker"},
		Releases: []core.Release{{IndexerID: 1, Protocol: core.DownloadTorrent, Name: pack}},
	}}}
	now := noon
	releases := app.NewReleases(db, db, storedLibrary{db}, searcher, db, db, func() time.Time { return now })
	decided := func() *core.Decision {
		t.Helper()

		found, err := releases.Recent(ctx)
		if err != nil {
			t.Fatal(err)
		}
		for _, release := range found {
			if release.Release.Name == pack {
				return &release.Decision
			}
		}

		return nil
	}
	taken := func() []core.EpisodeVerdict {
		t.Helper()

		if decision := decided(); decision != nil {
			return decision.Episodes
		}

		return nil
	}

	// One episode held of three: the pack improves it and brings the two
	// others, which the profile counts with it (ADR 0072).
	hold(1, core.QualityWebDL1080p)
	if got := decided(); got == nil || len(got.Episodes) != 1 || !slices.Equal(got.MissingEpisodes, []int{2, 3}) {
		t.Errorf("decision = %+v; want the pack taken for episode 1 improved and 2 and 3 missing", got)
	}

	// Two improve, one is already as good as the pack.
	hold(2, core.QualityWebDL1080p)
	hold(3, core.QualityBluray1080p)
	want := []core.EpisodeVerdict{
		{Episode: 1, Change: core.EpisodeUpgraded, Held: core.QualityWebDL1080p},
		{Episode: 2, Change: core.EpisodeUpgraded, Held: core.QualityWebDL1080p},
		{Episode: 3, Change: core.EpisodeUnchanged, Held: core.QualityBluray1080p, Reason: core.RejectCutoffMet},
	}
	if got := taken(); !slices.Equal(got, want) {
		t.Fatalf("verdicts = %+v\nwant %+v", got, want)
	}

	// An upgrade of the season that went wrong rests for the day.
	if err := db.PauseUpgrade(ctx, core.UpgradePause{MediaID: show.ID, UnitID: season.ID, VersionID: show.Versions[0].ID, Reason: core.PauseDownloadFailed, PausedAt: noon}); err != nil {
		t.Fatal(err)
	}
	if got := taken(); got != nil {
		t.Errorf("a paused season was taken again: %+v", got)
	}
	// An interactive search still shows it, and says why.
	search, err := releases.Search(ctx, app.ReleaseSearchRequest{MediaID: show.ID, UnitID: season.ID})
	if err != nil || len(search.Releases) != 1 {
		t.Fatalf("Search() = %+v, %v", search.Releases, err)
	}
	rejections := search.Releases[0].Decision.Rejections
	if len(rejections) != 1 || rejections[0].Reason != core.RejectUpgradePaused || !rejections[0].Until.Equal(noon.Add(24*time.Hour)) {
		t.Errorf("rejections = %+v; want the pause until the next day", rejections)
	}

	// The pause is over a day later.
	now = noon.Add(24 * time.Hour)
	if got := taken(); got == nil {
		t.Error("the pack is still held back after the pause")
	}
}

func TestSizeAndSeedersAreWeighedWhenTheLengthIsKnown(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	db := openStore(t)
	noon := time.Date(2026, 10, 9, 12, 0, 0, 0, time.UTC)

	profile, err := db.QualityProfile(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	profile, err = profile.WithRules(core.ReleaseRules{
		SizeLimits:             []core.SizeLimit{{Quality: core.QualityBluray1080p, MaxPerMinute: 60}},
		MinSeeders:             3,
		RejectUndersized:       true,
		PackUpgradeMinEpisodes: 2,
		UpgradePauseHours:      24,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.UpdateQualityProfile(ctx, profile); err != nil {
		t.Fatal(err)
	}

	const gigabyte = 1 << 30
	film := core.TitleMetadata{Kind: core.MediaKindMovie, TMDBID: 603, Title: "The Matrix", ReleaseDate: time.Date(1999, 3, 31, 0, 0, 0, 0, time.UTC)}
	withRuntime := mustMedia(t, film, noon)
	withRuntime.RuntimeMinutes = 100
	withRuntime, err = db.CreateMedia(ctx, withRuntime)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := db.Media(ctx, withRuntime.ID); err != nil || got.RuntimeMinutes != 100 {
		t.Fatalf("the runtime was kept as %d (%v), want 100", got.RuntimeMinutes, err)
	}

	offer := func(name string, size int64, seeders int) core.Release {
		return core.Release{IndexerID: 1, Protocol: core.DownloadTorrent, Name: name, Size: size, Seeders: seeders}
	}
	searcher := &fakeSearcher{results: []app.IndexerResult{{Indexer: core.Indexer{ID: 1, Name: "Tracker"}, Releases: []core.Release{
		offer("The.Matrix.1999.1080p.BluRay.x264-GOOD", 4*gigabyte, 50),
		offer("The.Matrix.1999.1080p.BluRay.x264-HUGE", 20*gigabyte, 50),
		offer("The.Matrix.1999.1080p.BluRay.x264-TINY", 100<<20, 50),
		offer("The.Matrix.1999.1080p.BluRay.x264-DEAD", 4*gigabyte, 1),
	}}}}
	releases := app.NewReleases(db, db, storedLibrary{db}, searcher, db, db, func() time.Time { return noon })

	search, err := releases.Search(ctx, app.ReleaseSearchRequest{MediaID: withRuntime.ID})
	if err != nil {
		t.Fatal(err)
	}
	got := map[string][]core.RejectionReason{}
	for _, found := range search.Releases {
		reasons := []core.RejectionReason{}
		for _, rejection := range found.Decision.Rejections {
			reasons = append(reasons, rejection.Reason)
		}
		got[found.Release.Name[len("The.Matrix.1999.1080p.BluRay.x264-"):]] = reasons
	}
	want := map[string][]core.RejectionReason{
		"GOOD": {},
		"HUGE": {core.RejectSizeTooLarge},
		"TINY": {core.RejectUndersizedForQuality},
		"DEAD": {core.RejectSeedersTooLow},
	}
	for name, reasons := range want {
		if !slices.Equal(got[name], reasons) {
			t.Errorf("%s: rejections %v, want %v", name, got[name], reasons)
		}
	}

	// Without the length of the film, only the health is looked at.
	unknown := film
	unknown.TMDBID = 604
	unknown.Title = "The Matrix Reloaded"
	unknownMedia, err := db.CreateMedia(ctx, mustMedia(t, unknown, noon))
	if err != nil {
		t.Fatal(err)
	}
	searcher.results[0].Releases = []core.Release{offer("The.Matrix.Reloaded.1999.1080p.BluRay.x264-TINY", 100<<20, 50)}
	again, err := releases.Search(ctx, app.ReleaseSearchRequest{MediaID: unknownMedia.ID})
	if err != nil {
		t.Fatal(err)
	}
	for _, rejection := range again.Releases[0].Decision.Rejections {
		if rejection.Reason == core.RejectUndersizedForQuality || rejection.Reason == core.RejectSizeTooLarge {
			t.Errorf("a size rule was applied without a known length: %+v", rejection)
		}
	}
}

// A season search finds releases of single episodes too. Top Gear France S01
// on 2026-12-16: S01E01, held already, was said accepted as if nothing were
// held for it.
func TestASeasonSearchWeighsAnEpisodeAgainstItsFile(t *testing.T) {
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
	pilot := show.Units[1] // the season comes first
	if _, err := db.SaveMediaFile(ctx, core.MediaFile{
		MediaID: show.ID, UnitID: pilot.ID, VersionID: show.Versions[0].ID, Path: "Pilot.mkv", Quality: core.QualityBluray1080p, ImportedAt: noon,
	}); err != nil {
		t.Fatal(err)
	}
	const held, missing = "Breaking.Bad.S01E01.1080p.WEB.x264-GRP", "Breaking.Bad.S01E02.1080p.WEB.x264-GRP"
	searcher := &fakeSearcher{results: []app.IndexerResult{{
		Indexer: core.Indexer{ID: 1, Name: "Tracker"},
		Releases: []core.Release{
			{IndexerID: 1, Protocol: core.DownloadTorrent, Name: held},
			{IndexerID: 1, Protocol: core.DownloadTorrent, Name: missing},
		},
	}}}
	releases := app.NewReleases(db, db, storedLibrary{db}, searcher, db, db, func() time.Time { return noon })

	search, err := releases.Search(ctx, app.ReleaseSearchRequest{MediaID: show.ID, UnitID: show.Units[0].ID})
	if err != nil {
		t.Fatal(err)
	}
	accepted := map[string]core.Decision{}
	for _, release := range search.Releases {
		accepted[release.Release.Name] = release.Decision
	}
	if decision := accepted[held]; decision.Accepted || len(decision.Rejections) == 0 {
		t.Errorf("%s = %+v; want it refused, a better file is held", held, decision)
	}
	if decision := accepted[missing]; !decision.Accepted {
		t.Errorf("%s refused: %+v; nothing is held for it", missing, decision.Rejections)
	}
}
