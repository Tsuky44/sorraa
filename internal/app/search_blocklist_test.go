package app_test

import (
	"context"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
)

func TestASearchRecognisesABlockedReleaseUnderAnotherName(t *testing.T) {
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
	// A torrent and a usenet release failed, as their grabs record them.
	const hash = "0123456789abcdef0123456789abcdef01234567"
	for _, grab := range []core.Grab{
		{
			MediaID: film.ID, Indexer: "Tracker", ReleaseName: "The.Matrix.1999.1080p.BluRay.x264-BAD", GUID: "https://tracker.example/t/1",
			Protocol: core.DownloadTorrent, DownloadID: "0123456789ABCDEF0123456789ABCDEF01234567",
		},
		{
			MediaID: film.ID, Indexer: "Usenet", ReleaseName: "The.Matrix.1999.1080p.WEB-DL.x264-NEWS", GUID: "a1b2c3",
			Protocol: core.DownloadUsenet, DownloadID: "SABnzbd_nzo_1",
		},
	} {
		if err := db.BlockRelease(ctx, grab.Blocked(noon)); err != nil {
			t.Fatal(err)
		}
	}

	const (
		renamed   = "The.Matrix.1999.1080p.BluRay.x264-REPOST"
		posted    = "The.Matrix.1999.1080p.WEB-DL.x264-NEWS.REPOST"
		elsewhere = "The.Matrix.1999.1080p.WEB-DL.x264-ELSEWHERE"
	)
	searcher := &fakeSearcher{results: []app.IndexerResult{
		{Indexer: core.Indexer{ID: 1, Name: "Other tracker"}, Releases: []core.Release{
			{IndexerID: 1, IndexerName: "Other tracker", Protocol: core.DownloadTorrent, Name: renamed, InfoHash: hash, Seeders: 50},
		}},
		{Indexer: core.Indexer{ID: 2, Name: "Usenet"}, Releases: []core.Release{
			{IndexerID: 2, IndexerName: "Usenet", Protocol: core.DownloadUsenet, Name: posted, GUID: "a1b2c3"},
		}},
		{Indexer: core.Indexer{ID: 3, Name: "Other usenet"}, Releases: []core.Release{
			{IndexerID: 3, IndexerName: "Other usenet", Protocol: core.DownloadUsenet, Name: elsewhere, GUID: "a1b2c3"},
		}},
	}}
	releases := app.NewReleases(db, db, storedLibrary{db}, searcher, db, db, func() time.Time { return noon })

	search, err := releases.Search(ctx, app.ReleaseSearchRequest{MediaID: film.ID})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{renamed: true, posted: true, elsewhere: false}
	for _, found := range search.Releases {
		blocked := !found.Decision.Accepted && len(found.Decision.Rejections) == 1 &&
			found.Decision.Rejections[0].Reason == core.RejectBlocklisted
		if blocked != want[found.Release.Name] {
			t.Errorf("%s: decision %+v, want blocklisted %v", found.Release.Name, found.Decision, want[found.Release.Name])
		}
	}
}
