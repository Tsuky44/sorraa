package app_test

import (
	"context"
	"io"
	"log/slog"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
	"github.com/Tsuky44/sorraa/internal/store"
)

// Each version of a media is served by the feeds, with its own profile: the
// 1080p version takes the 1080p release, the 2160p version the 2160p one.
func TestRecentServesEveryVersion(t *testing.T) {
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
	uhd, err := core.NewQualityProfile("UHD", []core.Quality{core.QualityBluray2160p, core.QualityWebDL2160p}, core.QualityBluray2160p, true, nil)
	if err != nil {
		t.Fatal(err)
	}
	if uhd, err = db.CreateQualityProfile(ctx, uhd); err != nil {
		t.Fatal(err)
	}
	media := mustMedia(t, core.TitleMetadata{Kind: core.MediaKindMovie, TMDBID: 603, Title: "The Matrix", ReleaseDate: time.Date(1999, 3, 31, 0, 0, 0, 0, time.UTC)}, noon)
	media.Versions = append(media.Versions, core.Version{Name: "4K", QualityProfileID: uhd.ID})
	film, err := db.CreateMedia(ctx, media)
	if err != nil {
		t.Fatal(err)
	}
	if len(film.Versions) != 2 {
		t.Fatalf("the film has versions %+v, want two", film.Versions)
	}

	var offered []core.Release
	for i, name := range []string{"The.Matrix.1999.1080p.BluRay.x264-GRP", "The.Matrix.1999.2160p.BluRay.x265-GRP"} {
		offered = append(offered, core.Release{
			IndexerID: 1, Protocol: core.DownloadTorrent, Name: name, Seeders: 10,
			DownloadURL: "magnet:?xt=urn:btih:" + string(rune('a'+i)) + "111111111111111111111111111111111111111",
		})
	}
	searcher := &fakeSearcher{results: []app.IndexerResult{{Indexer: core.Indexer{ID: 1, Name: "Tracker"}, Releases: offered}}}
	releases := app.NewReleases(db, db, storedLibrary{db}, searcher, db, db, func() time.Time { return noon })

	found, err := releases.Recent(ctx)
	if err != nil {
		t.Fatalf("Recent() error = %v", err)
	}
	got := map[int64][]string{}
	for _, release := range found {
		got[release.VersionID] = append(got[release.VersionID], release.Release.Name)
	}
	standard, fourK := film.Versions[0].ID, film.Versions[1].ID
	if !slices.Equal(got[standard], []string{"The.Matrix.1999.1080p.BluRay.x264-GRP"}) ||
		!slices.Equal(got[fourK], []string{"The.Matrix.1999.2160p.BluRay.x265-GRP"}) {
		t.Errorf("Recent() by version = %v; want the 1080p release for version %d, the 2160p one for version %d", got, standard, fourK)
	}

	// Reading the feeds takes one release for each version.
	clients := &fakeClients{clients: map[int64]core.DownloadClient{1: {ID: 1, Name: "qBit", MovieCategory: "films"}}}
	grabs := app.NewGrabs(releases, magnets{}, clients, db, db, storedLibrary{db}, func() time.Time { return noon }, slog.New(slog.NewTextHandler(io.Discard, nil)))
	taken, err := grabs.SyncFeeds(ctx)
	if err != nil {
		t.Fatalf("SyncFeeds() error = %v", err)
	}
	byVersion := map[int64]string{}
	for _, grab := range taken {
		byVersion[grab.VersionID] = grab.ReleaseName
	}
	if byVersion[standard] != "The.Matrix.1999.1080p.BluRay.x264-GRP" || byVersion[fourK] != "The.Matrix.1999.2160p.BluRay.x265-GRP" {
		t.Errorf("SyncFeeds() took %v by version, want one release for each", byVersion)
	}
}
