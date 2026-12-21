package app_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
)

// Two releases of The Matrix that would replace each other for ever: the
// first says WEB in its name and scores for its size, but its file says
// WEBRip, which the profile ranks under the WEB-DL of the second.
const (
	liar     = "The.Matrix.1999.1080p.WEB.x264-LIAR"
	liarFile = "The.Matrix.1999.1080p.WEBRip.x264-LIAR.mkv"
	fair     = "The.Matrix.1999.1080p.WEB-DL.x264-FAIR"
)

func liarAndFair(t *testing.T) (importFixture, core.Media, *app.Releases) {
	t.Helper()

	f := newImporter(t)
	scoreLargeFiles(t, f.db)
	film := f.media(t, core.TitleMetadata{Kind: core.MediaKindMovie, TMDBID: 603, Title: "The Matrix", ReleaseDate: time.Date(1999, 3, 31, 0, 0, 0, 0, time.UTC)})
	f.download(t, liar+"/"+liarFile, 7000)
	f.download(t, fair+"/"+fair+".mkv", 5000)
	searcher := &fakeSearcher{results: []app.IndexerResult{{Indexer: core.Indexer{ID: 1, Name: "Tracker"}, Releases: []core.Release{
		{IndexerID: 1, IndexerName: "Tracker", Protocol: core.DownloadTorrent, Name: liar, Size: 7000, Seeders: 50},
		{IndexerID: 1, IndexerName: "Tracker", Protocol: core.DownloadTorrent, Name: fair, Size: 5000, Seeders: 50},
	}}}}

	return f, film, app.NewReleases(f.db, f.db, storedLibrary{f.db}, searcher, f.db, f.db, func() time.Time { return f.now })
}

func TestTwoReleasesDoNotReplaceEachOtherForEver(t *testing.T) {
	t.Parallel()

	looks := map[string]func(context.Context, *app.Releases, int64) ([]app.FoundRelease, error){
		"search": func(ctx context.Context, releases *app.Releases, mediaID int64) ([]app.FoundRelease, error) {
			search, err := releases.Search(ctx, app.ReleaseSearchRequest{MediaID: mediaID})

			return search.Releases, err
		},
		"feed": func(ctx context.Context, releases *app.Releases, _ int64) ([]app.FoundRelease, error) {
			return releases.Recent(ctx)
		},
	}
	for name, look := range looks {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ctx := context.Background()
			f, film, releases := liarAndFair(t)
			unit := film.Units[0].ID

			// best is the release sorraa would take now, or nil.
			best := func() *app.FoundRelease {
				t.Helper()
				found, err := look(ctx, releases, film.ID)
				if err != nil {
					t.Fatal(err)
				}
				for i := range found {
					if found[i].Decision.Accepted {
						return &found[i]
					}
				}

				return nil
			}

			var taken []string
			for release := best(); release != nil && len(taken) < 6; release = best() {
				taken = append(taken, release.Release.Name)
				grab := f.taken(t, film, unit, release.Release.Name, "/remote/"+release.Release.Name,
					&core.Choice{Trigger: core.TriggerScheduled, Decision: release.Decision, Held: release.Weighed.Held})
				if result, err := f.importer.Import(ctx, grab.ID); err != nil || result.Grab.Status != core.GrabImported {
					t.Fatalf("import of %s = %+v, %v", release.Release.Name, result, err)
				}
			}
			if want := []string{liar, fair}; !slices.Equal(taken, want) {
				t.Fatalf("taken in turn: %v; want %v and no more", taken, want)
			}
			file := heldFile(t, f, film)
			if file.Quality != core.QualityWebDL1080p || file.ReleaseName != fair {
				t.Errorf("the version holds %+v; want the WEB-DL", file)
			}

			// Once nothing is held, a release tried before is taken again.
			if err := f.db.DeleteMediaFile(ctx, film.ID, file.ID); err != nil {
				t.Fatal(err)
			}
			if release := best(); release == nil || release.Release.Name != liar {
				t.Errorf("with no file held, the best release is %+v; want %s", release, liar)
			}
		})
	}
}

// The choice made when a release was taken stands for the file that was
// chosen, not for one of another quality (ADR 0082).
func TestAnImportWeighsAgainAFileThatIsNotWhatItsReleaseSaid(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f, film, _ := liarAndFair(t)
	unit := film.Units[0].ID
	imported := func(grab core.Grab) core.ImportFailure {
		t.Helper()
		result, err := f.importer.Import(ctx, grab.ID)
		if err != nil {
			t.Fatal(err)
		}

		return result.Grab.ImportFailure
	}

	// A lesser file still gives way: the WEBRip is not the WEB-DL announced,
	// but it is better than what is held.
	const lesser = "The.Matrix.1999.720p.HDTV.x264-OLD"
	f.download(t, lesser+"/"+lesser+".mkv", 3000)
	for _, release := range []string{lesser, liar} {
		if failure := imported(f.completed(t, film, unit, release, "/remote/"+release)); failure != "" {
			t.Fatalf("import of %s failed as %s", release, failure)
		}
	}
	if file := heldFile(t, f, film); file.Quality != core.QualityWebRip1080p {
		t.Fatalf("the version holds %+v; want the WEBRip", file)
	}

	// The WEB-DL replaces it, and another release that is a WEBRip under the
	// name of a WEB does not come back over it.
	const other = "The.Matrix.1999.1080p.WEB.x264-OTHER"
	f.download(t, other+"/The.Matrix.1999.1080p.WEBRip.x264-OTHER.mkv", 7000)
	if failure := imported(f.completed(t, film, unit, fair, "/remote/"+fair)); failure != "" {
		t.Fatalf("import of the WEB-DL failed as %s", failure)
	}
	if failure := imported(f.completed(t, film, unit, other, "/remote/"+other)); failure != core.ImportNotAnUpgrade {
		t.Fatalf("import failure = %q; want %q", failure, core.ImportNotAnUpgrade)
	}
	if file := heldFile(t, f, film); file.Quality != core.QualityWebDL1080p || file.ReleaseName != fair {
		t.Errorf("the version holds %+v; want the WEB-DL left in place", file)
	}

	// Left out once, it is not downloaded again to be left out again.
	searcher := &fakeSearcher{results: []app.IndexerResult{{Indexer: core.Indexer{ID: 1, Name: "Tracker"}, Releases: []core.Release{
		{IndexerID: 1, IndexerName: "Tracker", Protocol: core.DownloadTorrent, Name: other, Size: 7000, Seeders: 50},
	}}}}
	releases := app.NewReleases(f.db, f.db, storedLibrary{f.db}, searcher, f.db, f.db, func() time.Time { return f.now })
	search, err := releases.Search(ctx, app.ReleaseSearchRequest{MediaID: film.ID})
	if err != nil || len(search.Releases) != 1 {
		t.Fatalf("Search() = %+v, %v; want the one release", search.Releases, err)
	}
	if decision := search.Releases[0].Decision; !slices.ContainsFunc(decision.Rejections, func(rejection core.Rejection) bool {
		return rejection.Reason == core.RejectSuperseded
	}) {
		t.Errorf("the release left out = %+v; want it superseded", decision)
	}
}
