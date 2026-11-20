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

const (
	delayedWeb    = "The.Matrix.1999.720p.WEB-DL.H264-GRP"
	delayedBluray = "The.Matrix.1999.1080p.BluRay.x264-GRP"
	delayedFrench = "The.Matrix.1999.MULTi.1080p.BluRay.x264-GRP"
)

// TestRecentWaitsForTheBestWhileAProfileDelays covers the delay profile
// (EF-11): a release is held back while a better one may come out, taken at
// once when it is the best there can be, and taken with the best one
// available once the delay is over.
func TestRecentWaitsForTheBestWhileAProfileDelays(t *testing.T) {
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
	if _, err := db.CreateMedia(ctx, mustMedia(t, core.TitleMetadata{
		Kind: core.MediaKindMovie, TMDBID: 603, Title: "The Matrix", ReleaseDate: time.Date(1999, 3, 31, 0, 0, 0, 0, time.UTC),
	}, noon)); err != nil {
		t.Fatal(err)
	}

	profiles, err := db.QualityProfiles(ctx)
	if err != nil || len(profiles) == 0 {
		t.Fatalf("QualityProfiles() = %v, %v", profiles, err)
	}
	profile := movieDefault(t, profiles)
	profile.Cutoff = core.QualityBluray1080p
	if profile, err = profile.WithLanguages([]string{"fr"}, false); err != nil {
		t.Fatal(err)
	}
	if profile, err = profile.WithDelay(24); err != nil {
		t.Fatal(err)
	}
	if err := db.UpdateQualityProfile(ctx, profile); err != nil {
		t.Fatal(err)
	}

	now := noon
	searcher := &fakeSearcher{}
	releases := app.NewReleases(db, db, storedLibrary{db}, searcher, db, db, func() time.Time { return now })
	offer := func(published map[string]time.Time) []string {
		t.Helper()

		var offered []core.Release
		for name, at := range published {
			offered = append(offered, core.Release{IndexerID: 1, Protocol: core.DownloadTorrent, Name: name, PublishedAt: at})
		}
		// A French tracker: its MULTi holds French (ADR 0032).
		searcher.results = []app.IndexerResult{{Indexer: core.Indexer{ID: 1, Name: "Tracker", MultiLanguages: []string{"fr"}}, Releases: offered}}
		found, err := releases.Recent(ctx)
		if err != nil {
			t.Fatalf("Recent() error = %v", err)
		}
		names := []string{}
		for _, release := range found {
			names = append(names, release.Release.Name)
		}
		slices.Sort(names)

		return names
	}
	empty := []string{}

	// A release below the cutoff, in no wanted language, is held back.
	if got := offer(map[string]time.Time{delayedWeb: noon.Add(-time.Hour)}); !slices.Equal(got, empty) {
		t.Errorf("Recent() with a fresh release = %v, want it held back", got)
	}
	// So is one at the cutoff in another language.
	if got := offer(map[string]time.Time{delayedBluray: noon.Add(-time.Hour)}); !slices.Equal(got, empty) {
		t.Errorf("Recent() with a cutoff release in another language = %v, want it held back", got)
	}
	// A release at the cutoff in a wanted language is taken at once, and
	// frees the others for the same unit.
	if got, want := offer(map[string]time.Time{delayedWeb: noon.Add(-time.Hour), delayedFrench: noon}), []string{delayedWeb, delayedFrench}; !slices.Equal(got, want) {
		t.Errorf("Recent() with a settled release = %v, want %v", got, want)
	}

	// A better release comes out before the deadline: it is still held, but
	// the deadline does not move.
	if got := offer(map[string]time.Time{delayedWeb: noon.Add(-time.Hour), delayedBluray: noon.Add(5 * time.Hour)}); !slices.Equal(got, empty) {
		t.Errorf("Recent() with a better release before the deadline = %v, want both held back", got)
	}
	// The delay, counted from the oldest release, is over: both are offered,
	// the better one first.
	now = noon.Add(22 * time.Hour)
	if got := offer(map[string]time.Time{delayedWeb: noon.Add(-time.Hour), delayedBluray: noon.Add(5 * time.Hour)}); !slices.Equal(got, empty) {
		t.Errorf("Recent() just before the deadline = %v, want both held back", got)
	}
	now = noon.Add(23*time.Hour + time.Minute)
	found, err := releases.Recent(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 2 || found[0].Release.Name != delayedBluray {
		t.Errorf("Recent() at the deadline = %v, want the best release first of two", found)
	}
}

// TestRecentDelaysAnUpgradeOfAHeldFile checks that a file already held does
// not exempt a better release from the delay.
func TestRecentDelaysAnUpgradeOfAHeldFile(t *testing.T) {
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
	film, err := db.CreateMedia(ctx, mustMedia(t, core.TitleMetadata{
		Kind: core.MediaKindMovie, TMDBID: 603, Title: "The Matrix", ReleaseDate: time.Date(1999, 3, 31, 0, 0, 0, 0, time.UTC),
	}, noon))
	if err != nil {
		t.Fatal(err)
	}
	profiles, err := db.QualityProfiles(ctx)
	if err != nil || len(profiles) == 0 {
		t.Fatalf("QualityProfiles() = %v, %v", profiles, err)
	}
	profile := movieDefault(t, profiles)
	profile.Cutoff = core.QualityBluray1080p
	profile.UpgradesAllowed = true
	if profile, err = profile.WithDelay(12); err != nil {
		t.Fatal(err)
	}
	if err := db.UpdateQualityProfile(ctx, profile); err != nil {
		t.Fatal(err)
	}
	if _, err := db.SaveMediaFile(ctx, core.MediaFile{
		MediaID: film.ID, UnitID: film.Units[0].ID, VersionID: film.Versions[0].ID, Path: "a.mkv", Quality: core.QualityWebDL720p, ImportedAt: noon,
	}); err != nil {
		t.Fatal(err)
	}

	now := noon
	searcher := &fakeSearcher{results: []app.IndexerResult{{Indexer: core.Indexer{ID: 1, Name: "Tracker"}, Releases: []core.Release{
		{IndexerID: 1, Protocol: core.DownloadTorrent, Name: "The.Matrix.1999.1080p.WEB-DL.H264-GRP", PublishedAt: noon.Add(-time.Hour)},
	}}}}
	releases := app.NewReleases(db, db, storedLibrary{db}, searcher, db, db, func() time.Time { return now })
	if found, err := releases.Recent(ctx); err != nil || len(found) != 0 {
		t.Errorf("Recent() for an upgrade within the delay = %v, %v; want it held back", found, err)
	}
	// The release that reaches the cutoff is taken at once.
	searcher.results[0].Releases = append(searcher.results[0].Releases,
		core.Release{IndexerID: 1, Protocol: core.DownloadTorrent, Name: delayedBluray, PublishedAt: noon})
	if found, err := releases.Recent(ctx); err != nil || len(found) != 2 || !found[0].Decision.Upgrade {
		t.Errorf("Recent() with a release at the cutoff = %v, %v; want it taken as an upgrade", found, err)
	}
}

// movieDefault returns the profile the films follow when they are given none.
func movieDefault(t *testing.T, profiles []core.QualityProfile) core.QualityProfile {
	t.Helper()

	for _, profile := range profiles {
		if slices.Contains(profile.DefaultFor, core.MediaKindMovie) {
			return profile
		}
	}
	t.Fatal("no default profile for films")

	return core.QualityProfile{}
}

// TestRecentKeepsTheDelayWhenItsReleaseLeavesTheFeed checks that the delay
// counts from the first release seen for the unit, even once that release is
// no longer in the page of the feed, and starts again after a grab (ADR 0035).
func TestRecentKeepsTheDelayWhenItsReleaseLeavesTheFeed(t *testing.T) {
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
	profiles, err := db.QualityProfiles(ctx)
	if err != nil {
		t.Fatal(err)
	}
	profile := movieDefault(t, profiles)
	profile.Cutoff = core.QualityBluray1080p
	if profile, err = profile.WithDelay(24); err != nil {
		t.Fatal(err)
	}
	if err := db.UpdateQualityProfile(ctx, profile); err != nil {
		t.Fatal(err)
	}

	now := noon
	searcher := &fakeSearcher{}
	releases := app.NewReleases(db, db, storedLibrary{db}, searcher, db, db, func() time.Time { return now })
	offer := func(name string, published time.Time) []string {
		t.Helper()

		searcher.results = []app.IndexerResult{{Indexer: core.Indexer{ID: 1, Name: "Tracker"}, Releases: []core.Release{
			{IndexerID: 1, Protocol: core.DownloadTorrent, Name: name, PublishedAt: published},
		}}}
		found, err := releases.Recent(ctx)
		if err != nil {
			t.Fatalf("Recent() error = %v", err)
		}
		out := []string{}
		for _, release := range found {
			out = append(out, release.Release.Name)
		}

		return out
	}

	// The first release is seen at noon, and held back.
	if got := offer(delayedWeb, noon.Add(-time.Hour)); len(got) != 0 {
		t.Fatalf("Recent() with a fresh release = %v, want it held back", got)
	}
	// Twenty hours later it has left the page of the feed; another one is
	// there, just published. It is still within the delay of the first.
	const newer = "The.Matrix.1999.720p.WEB-DL.H264-NEW"
	now = noon.Add(20 * time.Hour)
	if got := offer(newer, now.Add(-time.Hour)); len(got) != 0 {
		t.Fatalf("Recent() within the delay = %v, want it held back", got)
	}
	// Once the delay counted from the first release is over, the newer one
	// is taken: the delay did not start again when the first left the feed.
	now = noon.Add(23*time.Hour + time.Minute)
	if got := offer(newer, noon.Add(19*time.Hour)); len(got) != 1 || got[0] != newer {
		t.Fatalf("Recent() once the first delay is over = %v, want %s", got, newer)
	}

	// The grab of a release for the film forgets the sighting: the next
	// release waits a full delay again.
	if _, err := db.CreateGrab(ctx, core.Grab{
		MediaID: film.ID, UnitID: film.Units[0].ID, VersionID: film.Versions[0].ID, Indexer: "Tracker", DownloadClient: "qBit",
		ReleaseName: newer, Protocol: core.DownloadTorrent, DownloadID: "ffff", Status: core.GrabFailed, GrabbedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	if got := offer(newer, noon.Add(19*time.Hour)); len(got) != 0 {
		t.Errorf("Recent() right after a grab = %v, want the next release held back again", got)
	}
}
