package app_test

import (
	"context"
	"io"
	"log/slog"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
	"github.com/Tsuky44/sorraa/internal/store"
)

// What profile 1 gives in the tests below: largePoints to what weighs
// largeBytes or more.
const (
	largeBytes  = 6000
	largePoints = 150
)

// scoreLargeFiles makes profile 1 give largePoints to what weighs largeBytes
// or more.
func scoreLargeFiles(t *testing.T, db *store.Store) {
	t.Helper()
	ctx := context.Background()

	gigabytes := strconv.FormatFloat(float64(largeBytes)/(1<<30), 'f', -1, 64)
	format, err := core.NewCustomFormat("Large", []core.Condition{{Kind: core.ConditionSize, Value: gigabytes + "-"}})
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
	if profile, err = profile.WithFormatScores(map[int64]int{format.ID: largePoints}, 0); err != nil {
		t.Fatal(err)
	}
	if err := db.UpdateQualityProfile(ctx, profile); err != nil {
		t.Fatal(err)
	}
}

// The score kept with an imported file counts its size, and so does the
// file an import weighs against the one held (ADR 0059): a release the
// library already holds gains nothing, at a search as at an import.
func TestAnImportedFileIsScoredWithItsSize(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newImporter(t)
	scoreLargeFiles(t, f.db)
	film := f.media(t, core.TitleMetadata{Kind: core.MediaKindMovie, TMDBID: 603, Title: "The Matrix", ReleaseDate: time.Date(1999, 3, 31, 0, 0, 0, 0, time.UTC)})
	unit := film.Units[0].ID

	const small = "The.Matrix.1999.1080p.BluRay.x264-SMALL"
	f.download(t, small+"/matrix.mkv", 5000)
	if result, err := f.importer.Import(ctx, f.completed(t, film, unit, small, "/remote/"+small).ID); err != nil || result.Grab.Status != core.GrabImported {
		t.Fatalf("import of the small file = %+v, %v", result, err)
	}
	if file := heldFile(t, f, film); file.FormatScore != 0 {
		t.Fatalf("the small file scores %d; want 0", file.FormatScore)
	}

	// The same quality at the size the profile prefers, taken against a file
	// the version no longer holds: compared again, its size makes it better.
	const large = "The.Matrix.1999.1080p.BluRay.x264-LARGE"
	f.download(t, large+"/matrix.mkv", 7000)
	stale := core.HeldFile{Quality: core.QualityWebDL720p, Revision: 1}
	scheduled := func(release string) core.Grab {
		return f.taken(t, film, unit, release, "/remote/"+release, &core.Choice{Trigger: core.TriggerScheduled, Held: &stale})
	}
	if result, err := f.importer.Import(ctx, scheduled(large).ID); err != nil || result.Grab.Status != core.GrabImported {
		t.Fatalf("import of the large file = %+v, %v; want it imported for its size", result, err)
	}
	if file := heldFile(t, f, film); file.Size != 7000 || file.FormatScore != largePoints {
		t.Fatalf("the version holds %+v; want the large file, scored %d", file, largePoints)
	}

	// The small one no longer replaces it, and the grab says the two scores.
	result, err := f.importer.Import(ctx, scheduled(small).ID)
	if err != nil || result.Grab.ImportFailure != core.ImportNotAnUpgrade {
		t.Fatalf("import of the small file over the large = %+v, %v; want it left out", result, err)
	}
	if !strings.Contains(result.Grab.Message, "formats 150") || !strings.Contains(result.Grab.Message, "formats 0") {
		t.Errorf("message = %q; want the scores 150 and 0", result.Grab.Message)
	}

	// An indexer offers the release the version holds: nothing to gain.
	searcher := &fakeSearcher{results: []app.IndexerResult{{Indexer: core.Indexer{ID: 1, Name: "Tracker"}, Releases: []core.Release{
		{IndexerID: 1, IndexerName: "Tracker", IndexerPriority: 25, Protocol: core.DownloadTorrent, Name: large, Size: 7000, Seeders: 50},
	}}}}
	releases := app.NewReleases(f.db, f.db, storedLibrary{f.db}, searcher, f.db, f.db, func() time.Time { return f.now })
	search, err := releases.Search(ctx, app.ReleaseSearchRequest{MediaID: film.ID})
	if err != nil || len(search.Releases) != 1 {
		t.Fatalf("Search() = %+v, %v; want the one release", search.Releases, err)
	}
	if decision := search.Releases[0].Decision; decision.FormatScore != largePoints || decision.Accepted || decision.Upgrade {
		t.Errorf("the release held already = %+v; want it scored %d and not taken", decision, largePoints)
	}
}

func TestAFileOfAFolderIsScoredWithItsSize(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newFolderImporter(t)
	scoreLargeFiles(t, f.db)
	const film = "The Matrix (1999)/The.Matrix.1999.1080p.BluRay.x264-GRP.mkv"
	f.file(t, film, 7000)

	result, err := f.importer.Import(ctx, app.FolderImport{RootFolderID: f.root.ID, Folder: film, Kind: core.MediaKindMovie, TMDBID: 603})
	if err != nil {
		t.Fatalf("Import() error = %v", err)
	}
	media, err := storedLibrary{f.db}.Media(ctx, result.Media.ID)
	if err != nil {
		t.Fatal(err)
	}
	if file, found := media.FileOf(media.Units[0].ID, media.Versions[0].ID); !found || file.FormatScore != largePoints {
		t.Errorf("the film registered = %+v (%v); want it scored %d", file, found, largePoints)
	}
}

func TestANameReadAgainIsScoredWithTheSizeOfItsFile(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newImporter(t)
	scoreLargeFiles(t, f.db)

	// Its [FR+EN] was not read when it came in.
	twisters := hold(t, f, "Twisters", 2024, core.MediaFile{
		Path: "Twisters (2024)/Twisters (2024) [FR+EN] - Bluray-2160p.mkv", Quality: core.QualityBluray2160p, Languages: []string{}, Size: 7000,
	})
	if _, err := newNameReader(f).ReadNames(ctx); err != nil {
		t.Fatal(err)
	}
	if file := heldFile(t, f, twisters); file.FormatScore != largePoints {
		t.Errorf("Twisters scores %d; want %d, what its size is worth", file.FormatScore, largePoints)
	}
}

// legacyFiles is the files recorded before their score counted their size,
// and what each was given since.
type legacyFiles struct {
	files []core.MediaFile
	given map[int64]int
}

func (l *legacyFiles) MediaFilesSizeNotScored(_ context.Context, afterID int64) ([]core.MediaFile, error) {
	var page []core.MediaFile
	for _, file := range l.files {
		if _, done := l.given[file.ID]; !done && file.ID > afterID {
			page = append(page, file)
		}
	}

	return page, nil
}

func (l *legacyFiles) ScoreMediaFileSize(_ context.Context, fileID int64, points int) error {
	l.given[fileID] = points

	return nil
}

// The files recorded before ADR 0059 are given what their size is worth,
// once, whatever else their score holds.
func TestTheScoresKeptBeforeAreGivenTheirSizeOnce(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newImporter(t)
	scoreLargeFiles(t, f.db)

	// Renamed since it came in: its score holds what its first name said.
	large := heldFile(t, f, hold(t, f, "Heat", 1995, core.MediaFile{
		Path: "Heat (1995) - Bluray-1080p.mkv", Quality: core.QualityBluray1080p, Languages: []string{"fr"}, Size: 7000, FormatScore: 700,
	}))
	// Its tracks were read: the reading of names leaves it alone, this does not.
	probed := heldFile(t, f, hold(t, f, "Dune", 2021, core.MediaFile{
		Path: "Dune (2021) - WEBDL-2160p.mkv", Quality: core.QualityWebDL2160p, Languages: []string{"en"}, Size: 9000, TracksProbed: true,
	}))
	small := heldFile(t, f, hold(t, f, "Amélie", 2001, core.MediaFile{
		Path: "Amélie (2001) - WEBDL-1080p.mkv", Quality: core.QualityWebDL1080p, Languages: []string{"fr"}, Size: 5000,
	}))
	legacy := &legacyFiles{files: []core.MediaFile{large, probed, small}, given: map[int64]int{}}
	scores := app.NewSizeScores(legacy, storedLibrary{f.db}, f.db, f.db, slog.New(slog.NewTextHandler(io.Discard, nil)))

	scoring, err := scores.ScoreSizes(ctx)
	if err != nil || scoring != (app.SizeScoring{Files: 3, Changed: 2}) {
		t.Fatalf("ScoreSizes() = %+v, %v; want three files, two changed", scoring, err)
	}
	if want := map[int64]int{large.ID: largePoints, probed.ID: largePoints, small.ID: 0}; !reflect.DeepEqual(legacy.given, want) {
		t.Errorf("given = %v; want %v", legacy.given, want)
	}

	// Every file is marked: the job has nothing left to do.
	if err := scores.ScoreJob(ctx, ""); err != nil {
		t.Fatal(err)
	}
	if scoring, err = scores.ScoreSizes(ctx); err != nil || scoring != (app.SizeScoring{}) {
		t.Errorf("ScoreSizes() again = %+v, %v; want nothing left", scoring, err)
	}
}
