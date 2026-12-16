package app_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
	"github.com/Tsuky44/sorraa/internal/fileops"
	"github.com/Tsuky44/sorraa/internal/store"
)

// tidyLibrary is a library with one profile for every kind, a root folder,
// and helpers to put titles, held files and files on disk in it.
type tidyLibrary struct {
	t       *testing.T
	db      *store.Store
	root    core.RootFolder
	profile core.QualityProfile
}

func newTidyLibrary(t *testing.T) *tidyLibrary {
	t.Helper()
	ctx := context.Background()
	db := openAppTestDB(t)
	root, err := db.CreateRootFolder(ctx, core.RootFolder{Path: t.TempDir(), DefaultFor: []core.MediaKind{core.MediaKindMovie, core.MediaKindSeries}})
	if err != nil {
		t.Fatal(err)
	}
	profile, err := core.NewQualityProfile("HD", []core.Quality{
		core.QualityRemux2160p, core.QualityBluray2160p, core.QualityWebDL2160p, core.QualityBluray1080p, core.QualityWebDL1080p,
	}, core.QualityBluray2160p, true, []core.MediaKind{core.MediaKindMovie, core.MediaKindSeries})
	if err != nil {
		t.Fatal(err)
	}
	if profile, err = db.CreateQualityProfile(ctx, profile); err != nil {
		t.Fatal(err)
	}

	return &tidyLibrary{t: t, db: db, root: root, profile: profile}
}

func (l *tidyLibrary) title(meta core.TitleMetadata) core.Media {
	l.t.Helper()
	media := mustMedia(l.t, meta, time.Now())
	media.Versions[0].RootFolderID = l.root.ID
	media, err := l.db.CreateMedia(context.Background(), media)
	if err != nil {
		l.t.Fatal(err)
	}

	return media
}

// hold has the library hold a file for a unit, on disk too.
func (l *tidyLibrary) hold(media core.Media, unit core.Unit, rel string, size int, quality core.Quality) core.MediaFile {
	l.t.Helper()
	l.write(rel, size)
	file, err := l.db.SaveMediaFile(context.Background(), core.MediaFile{
		MediaID: media.ID, UnitID: unit.ID, VersionID: media.Versions[0].ID, RootFolderID: l.root.ID, Path: rel,
		Size: int64(size), Quality: quality, Revision: 1, ImportedAt: time.Now(),
	})
	if err != nil {
		l.t.Fatal(err)
	}

	return file
}

func (l *tidyLibrary) write(rel string, size int) {
	l.t.Helper()
	full := filepath.Join(l.root.Path, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
		l.t.Fatal(err)
	}
	if err := os.WriteFile(full, make([]byte, size), 0o600); err != nil {
		l.t.Fatal(err)
	}
}

func (l *tidyLibrary) exists(rel string) bool {
	_, err := os.Stat(filepath.Join(l.root.Path, filepath.FromSlash(rel)))

	return err == nil
}

func (l *tidyLibrary) tidy() *app.LibraryTidy {
	files := fileops.New(l.db, time.Now)
	renamer := app.NewLibraryRenamer(l.db, fileops.Dirs{}, files, nil, discardLogger()).WithFormats(l.db).WithEvents(l.db, time.Now)

	return app.NewLibraryTidy(l.db, l.db, fileops.Dirs{}, files, time.Now, nil).
		WithScoring(l.db).WithIgnores(l.db).WithReplacement(l.db, renamer)
}

// scanned runs a scan in the background and returns its report.
func scanned(t *testing.T, tidy *app.LibraryTidy) *app.TidyReport {
	t.Helper()
	tidy.StartScan(context.Background(), false)
	tidy.Wait()
	scan, ok := tidy.LatestScan()
	if !ok || scan.Report == nil {
		t.Fatalf("LatestScan() = %+v, %v; want a report", scan, ok)
	}

	return scan.Report
}

func findingAt(report *app.TidyReport, rel string) (app.TidyItem, bool) {
	for _, item := range report.Items {
		if item.Path == rel {
			return item, true
		}
	}

	return app.TidyItem{}, false
}

func breakingBad(l *tidyLibrary) core.Media {
	return l.title(core.TitleMetadata{
		Kind: core.MediaKindSeries, TMDBID: 1396, Title: "Breaking Bad", OriginalTitle: "Breaking Bad", OriginalLanguage: "en",
		ReleaseDate: time.Date(2008, 1, 20, 0, 0, 0, 0, time.UTC),
		Seasons: []core.SeasonMetadata{{Number: 1, Episodes: []core.EpisodeMetadata{
			{Number: 1, Title: "Pilot"}, {Number: 2, Title: "Cat's in the Bag"},
		}}},
	})
}

func episodeOf(t *testing.T, media core.Media, number int) core.Unit {
	t.Helper()
	for _, unit := range media.Units {
		if unit.Kind == core.UnitKindEpisode && unit.EpisodeNumber == number {
			return unit
		}
	}
	t.Fatalf("no episode %d", number)

	return core.Unit{}
}

func TestLibraryTidySaysWhyEachPairKeepsTheFileItKeeps(t *testing.T) {
	t.Parallel()
	l := newTidyLibrary(t)
	series := breakingBad(l)
	pilot, cat := episodeOf(t, series, 1), episodeOf(t, series, 2)
	heldPilot := l.hold(series, pilot, "Breaking Bad (2008)/Season 01/Breaking Bad - S01E01 - Pilot WEBDL-1080p.mkv", 5000, core.QualityWebDL1080p)
	l.hold(series, cat, "Breaking Bad (2008)/Season 01/Breaking Bad - S01E02 - Cat WEBDL-1080p.mkv", 4000, core.QualityWebDL1080p)
	// A better copy, one the profile does not take, and the same file twice.
	l.write("Breaking Bad (2008)/Season 01 (2160p)/Breaking.Bad.S01E01.2160p.WEB-DL.mkv", 9000)
	l.write("Breaking Bad (2008)/Saison 1/Breaking.Bad.S01E02.720p.HDTV.mkv", 2000)
	l.write("Breaking Bad (2008)/Saison 01/Breaking Bad - S01E02 - Cat WEBDL-1080p.mkv", 4000)
	l.write("Breaking Bad (2008)/Season 01/Extras/Making Of.mkv", 800)

	report := scanned(t, l.tidy())

	better, ok := findingAt(report, "Breaking Bad (2008)/Season 01 (2160p)/Breaking.Bad.S01E01.2160p.WEB-DL.mkv")
	if !ok {
		t.Fatalf("no finding for the 2160p copy in %+v", report.Items)
	}
	if better.Category != app.TidyDuplicate || better.KeptBecause != app.TidyKeptLibraryFile || !better.FoundBetter || len(better.FoundRejections) != 0 {
		t.Errorf("2160p copy = %+v, want a duplicate of the library file that the profile would take", better)
	}
	if better.KeptMediaFileID != heldPilot.ID || better.KeptRootFolderID != l.root.ID || better.KeptRootPath != l.root.Path {
		t.Errorf("kept file = %d in %d %q, want the library file %d", better.KeptMediaFileID, better.KeptRootFolderID, better.KeptRootPath, heldPilot.ID)
	}
	if better.SeasonNumber != 1 || better.EpisodeNumber != 1 || better.UnitTitle != "Pilot" || better.MediaTitle != "Breaking Bad" {
		t.Errorf("unit = S%dE%d %q of %q", better.SeasonNumber, better.EpisodeNumber, better.UnitTitle, better.MediaTitle)
	}
	if better.CandidateQuality != core.QualityWebDL2160p || better.CandidateResolution != 2160 || !better.CandidateScored ||
		better.ProfileName != "HD" || better.KeptResolution != 1080 {
		t.Errorf("facts = %s %dp scored %v by %q, kept %dp", better.CandidateQuality, better.CandidateResolution, better.CandidateScored,
			better.ProfileName, better.KeptResolution)
	}

	worse, ok := findingAt(report, "Breaking Bad (2008)/Saison 1/Breaking.Bad.S01E02.720p.HDTV.mkv")
	if !ok || worse.FoundBetter || !slices.ContainsFunc(worse.FoundRejections, func(r core.Rejection) bool {
		return r.Reason == core.RejectQualityNotAccepted
	}) {
		t.Errorf("720p copy = %+v, want kept against for a quality the profile does not take", worse)
	}

	copied, ok := findingAt(report, "Breaking Bad (2008)/Saison 01/Breaking Bad - S01E02 - Cat WEBDL-1080p.mkv")
	if !ok || copied.KeptBecause != app.TidyKeptIdenticalCopy || copied.FoundBetter || len(copied.FoundRejections) != 0 {
		t.Errorf("identical copy = %+v, want kept as an identical copy", copied)
	}

	extra, ok := findingAt(report, "Breaking Bad (2008)/Season 01/Extras/Making Of.mkv")
	if !ok || extra.Category != app.TidyExtra || extra.MediaID != series.ID {
		t.Errorf("extra = %+v, want an extra about the series whose folder holds it", extra)
	}
}

func TestLibraryTidyTakesNoFilmOfACollectionFolderForTheTitleOfTheFolder(t *testing.T) {
	t.Parallel()
	l := newTidyLibrary(t)
	marvel := l.title(core.TitleMetadata{
		Kind: core.MediaKindMovie, TMDBID: 1, Title: "Marvel", ReleaseDate: time.Date(1969, 5, 1, 0, 0, 0, 0, time.UTC),
	})
	l.hold(marvel, marvel.Units[0], "Marvel (1969) [EN+FR].mkv", 7000, core.QualityBluray1080p)
	l.write("Marvel/Avengers (2012) MULTi VFF 2160p BluRay x265.mkv", 6000)
	l.write("Marvel/Marvel.1969.720p.BluRay.mkv", 3000)

	report := scanned(t, l.tidy())

	if avengers, ok := findingAt(report, "Marvel/Avengers (2012) MULTi VFF 2160p BluRay x265.mkv"); !ok || avengers.Category != app.TidyOrphan || avengers.KeptPath != "" {
		t.Errorf("Avengers = %+v, want an orphan, no copy of Marvel (1969)", avengers)
	}
	if same, ok := findingAt(report, "Marvel/Marvel.1969.720p.BluRay.mkv"); !ok || same.Category != app.TidyDuplicate || same.MediaID != marvel.ID {
		t.Errorf("Marvel 1969 in the folder = %+v, want a duplicate of the film", same)
	}
}

func TestLibraryTidyLeavesOutWhatIsIgnored(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	db, root := tidyFixture(t)
	clock := func() time.Time { return time.Date(2026, 11, 27, 10, 12, 0, 0, time.UTC) }
	tidy := app.NewLibraryTidy(db, db, fileops.Dirs{}, fileops.New(db, time.Now), clock, nil).WithIgnores(db)
	const copy720 = "The Matrix (1999)/The.Matrix.1999.720p.avi"

	report := scanned(t, tidy)
	if _, ok := findingAt(report, copy720); !ok {
		t.Fatalf("no finding for %s", copy720)
	}

	added, err := tidy.Ignore(ctx, []app.TidyIgnoreItem{
		{RootFolderID: root.ID, Path: copy720, Category: app.TidyDuplicate, MediaTitle: "The Matrix", KeptPath: "The Matrix (1999)/The Matrix (1999) Bluray-1080p.mkv"},
		{RootFolderID: root.ID, Path: "Old Movie (2015)", IsDir: true, Category: app.TidyEmptyDir},
	})
	if err != nil || added != 2 {
		t.Fatalf("Ignore() = %d, %v; want 2", added, err)
	}
	// The report read again has them out at once.
	if latest, _ := tidy.LatestScan(); latest.Report.Ignored != 2 || len(latest.Report.Items) != 1 || latest.Found[app.TidyDuplicate] != 0 {
		t.Errorf("report after Ignore() = %+v, found %v", latest.Report, latest.Found)
	}
	if again, err := tidy.Ignore(ctx, []app.TidyIgnoreItem{{RootFolderID: root.ID, Path: copy720, Category: app.TidyDuplicate}}); err != nil || again != 0 {
		t.Errorf("Ignore(again) = %d, %v; want 0", again, err)
	}
	for _, wrong := range []app.TidyIgnoreItem{
		{RootFolderID: root.ID, Path: "../outside.mkv", Category: app.TidyOrphan},
		{RootFolderID: root.ID, Path: "x.mkv", Category: "unknown"},
	} {
		if _, err := tidy.Ignore(ctx, []app.TidyIgnoreItem{wrong}); !errors.Is(err, core.ErrInvalid) {
			t.Errorf("Ignore(%+v) error = %v, want ErrInvalid", wrong, err)
		}
	}

	// A new scan leaves them out too, and counts them.
	report = scanned(t, tidy)
	if _, ok := findingAt(report, copy720); ok || report.Ignored != 2 || len(report.Items) != 1 {
		t.Errorf("scan with ignored findings = %+v", report)
	}

	page, err := tidy.Ignored(ctx, 0, 1)
	if err != nil || page.Total != 2 || len(page.Items) != 1 || page.Items[0].Path != "Old Movie (2015)" || page.Next == 0 {
		t.Fatalf("Ignored(first page) = %+v, %v", page, err)
	}
	rest, err := tidy.Ignored(ctx, page.Next, 1)
	if err != nil || len(rest.Items) != 1 || rest.Next != 0 || rest.Items[0].Path != copy720 ||
		rest.Items[0].MediaTitle != "The Matrix" || !rest.Items[0].IgnoredAt.Equal(clock()) {
		t.Fatalf("Ignored(last page) = %+v, %v", rest, err)
	}

	// No longer ignored, it comes back at the next scan.
	if err := tidy.Unignore(ctx, rest.Items[0].ID); err != nil {
		t.Fatal(err)
	}
	if err := tidy.Unignore(ctx, rest.Items[0].ID); !errors.Is(err, core.ErrTidyIgnoreNotFound) {
		t.Errorf("Unignore(gone) error = %v, want ErrTidyIgnoreNotFound", err)
	}
	if report := scanned(t, tidy); report.Ignored != 1 {
		t.Errorf("scan after Unignore() ignored %d, want 1", report.Ignored)
	} else if _, ok := findingAt(report, copy720); !ok {
		t.Errorf("the finding no longer ignored did not come back")
	}
	if err := tidy.ClearIgnored(ctx); err != nil {
		t.Fatal(err)
	}
	if report := scanned(t, tidy); report.Ignored != 0 || len(report.Items) != 3 {
		t.Errorf("scan after ClearIgnored() = %+v", report)
	}
}

func TestLibraryTidyInvertsAPairOutsideTheLibrary(t *testing.T) {
	t.Parallel()
	l := newTidyLibrary(t)
	l.write("Inception.2010.1080p.mkv", 9000)
	l.write("Inception.2010.720p.mkv", 3000)
	tidy := l.tidy()

	report := scanned(t, tidy)
	smaller, ok := findingAt(report, "Inception.2010.720p.mkv")
	if !ok || smaller.Category != app.TidyDuplicate || smaller.KeptPath != "Inception.2010.1080p.mkv" || smaller.KeptBecause != app.TidyKeptLarger ||
		smaller.KeptRootFolderID != l.root.ID || smaller.KeptMediaFileID != 0 {
		t.Fatalf("720p = %+v, want a duplicate of the larger copy", smaller)
	}

	// Inverted: the kept copy goes, the other one stays, alone.
	deleted, err := tidy.Delete(context.Background(), app.TidyDeleteRequest{Items: []app.TidyDeleteItem{
		{RootFolderID: smaller.KeptRootFolderID, Path: smaller.KeptPath},
	}})
	if err != nil || deleted.Deleted != 1 || len(deleted.Failed) != 0 {
		t.Fatalf("Delete() = %+v, %v", deleted, err)
	}
	if l.exists("Inception.2010.1080p.mkv") || !l.exists("Inception.2010.720p.mkv") {
		t.Error("the kept copy should be gone and the other left")
	}
	latest, _ := tidy.LatestScan()
	left, ok := findingAt(latest.Report, "Inception.2010.720p.mkv")
	if !ok || left.Category != app.TidyOrphan || left.KeptPath != "" || len(latest.Report.Items) != 1 || latest.Report.Counts[app.TidyOrphan] != 1 {
		t.Errorf("report after inverting = %+v", latest.Report)
	}
}

func TestLibraryTidyReplacesALibraryFileByItsDuplicate(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	l := newTidyLibrary(t)
	film := l.title(core.TitleMetadata{
		Kind: core.MediaKindMovie, TMDBID: 603, Title: "The Matrix", ReleaseDate: time.Date(1999, 3, 31, 0, 0, 0, 0, time.UTC),
	})
	held := l.hold(film, film.Units[0], "The Matrix (1999)/The Matrix (1999) Bluray-1080p.mkv", 10000, core.QualityBluray1080p)
	const found = "The Matrix (1999)/The.Matrix.1999.2160p.BluRay.REMUX.mkv"
	l.write(found, 20000)
	l.write("The Matrix (1999)/notes.nfo", 10)
	tidy := l.tidy()

	item, ok := findingAt(scanned(t, tidy), found)
	if !ok || item.KeptMediaFileID != held.ID {
		t.Fatalf("finding = %+v, want a duplicate of the library file", item)
	}

	// Checked first: what is not a video, or not there, replaces nothing.
	for _, wrong := range []string{"The Matrix (1999)/notes.nfo", "The Matrix (1999)/gone.mkv"} {
		refused, err := tidy.Delete(ctx, app.TidyDeleteRequest{Items: []app.TidyDeleteItem{{
			RootFolderID: item.KeptRootFolderID, Path: item.KeptPath, MediaFileID: item.KeptMediaFileID,
			Replacement: &app.TidyReplacement{RootFolderID: item.RootFolderID, Path: wrong},
		}}})
		if err != nil || refused.Deleted != 0 || len(refused.Failed) != 1 {
			t.Errorf("replacing by %s = %+v, %v; want one failure", wrong, refused, err)
		}
	}
	if !l.exists(held.Path) {
		t.Fatal("a refused replacement removed the library file")
	}

	replaced, err := tidy.Delete(ctx, app.TidyDeleteRequest{Items: []app.TidyDeleteItem{{
		RootFolderID: item.KeptRootFolderID, Path: item.KeptPath, MediaFileID: item.KeptMediaFileID,
		Replacement: &app.TidyReplacement{RootFolderID: item.RootFolderID, Path: item.Path},
	}}})
	if err != nil || replaced.Deleted != 1 || replaced.Replaced != 1 || replaced.BytesFreed != 10000 || len(replaced.Failed) != 0 {
		t.Fatalf("Delete(replacement) = %+v, %v", replaced, err)
	}

	media, err := l.db.Media(ctx, film.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(media.Files) != 1 {
		t.Fatalf("files = %+v, want one", media.Files)
	}
	now := media.Files[0]
	if now.Quality != core.QualityRemux2160p || now.Size != 20000 || now.Path == found || now.Path == held.Path || !l.exists(now.Path) {
		t.Errorf("library file = %+v, want the remux, renamed by the templates", now)
	}
	if l.exists(held.Path) || l.exists(found) {
		t.Errorf("the old file and the name found should be gone: old %v, found %v", l.exists(held.Path), l.exists(found))
	}
	if latest, _ := tidy.LatestScan(); latest.Report.Counts[app.TidyDuplicate] != 0 {
		t.Errorf("report after the replacement = %+v", latest.Report)
	}

	// The same request again replaces nothing: the library file is gone.
	again, err := tidy.Delete(ctx, app.TidyDeleteRequest{Items: []app.TidyDeleteItem{{
		RootFolderID: item.KeptRootFolderID, Path: item.KeptPath, MediaFileID: item.KeptMediaFileID,
		Replacement: &app.TidyReplacement{RootFolderID: item.RootFolderID, Path: now.Path},
	}}})
	if err != nil || again.Deleted != 0 || len(again.Failed) != 1 {
		t.Errorf("Delete(stale replacement) = %+v, %v; want one failure", again, err)
	}
}

func TestLibraryTidyReplacesAnEpisodeOnlyByThatEpisode(t *testing.T) {
	t.Parallel()
	l := newTidyLibrary(t)
	series := breakingBad(l)
	pilot := l.hold(series, episodeOf(t, series, 1), "Breaking Bad (2008)/Season 01/Breaking Bad - S01E01 - Pilot WEBDL-1080p.mkv", 5000, core.QualityWebDL1080p)
	l.write("Breaking Bad (2008)/Season 01 (2160p)/Breaking.Bad.S01E02.2160p.WEB-DL.mkv", 9000)

	refused, err := l.tidy().Delete(context.Background(), app.TidyDeleteRequest{Items: []app.TidyDeleteItem{{
		RootFolderID: l.root.ID, Path: pilot.Path, MediaFileID: pilot.ID,
		Replacement: &app.TidyReplacement{RootFolderID: l.root.ID, Path: "Breaking Bad (2008)/Season 01 (2160p)/Breaking.Bad.S01E02.2160p.WEB-DL.mkv"},
	}}})
	if err != nil || refused.Deleted != 0 || len(refused.Failed) != 1 || !l.exists(pilot.Path) {
		t.Errorf("replacing the pilot by episode 2 = %+v, %v; want refused, the pilot left", refused, err)
	}
}

func TestARemovalRunIsToldByItsSummary(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	l := newTidyLibrary(t)
	film := l.title(core.TitleMetadata{
		Kind: core.MediaKindMovie, TMDBID: 603, Title: "The Matrix", ReleaseDate: time.Date(1999, 3, 31, 0, 0, 0, 0, time.UTC),
	})
	l.hold(film, film.Units[0], "The Matrix (1999)/The Matrix (1999) Bluray-1080p.mkv", 10000, core.QualityBluray1080p)
	const found = "The Matrix (1999)/The.Matrix.1999.2160p.BluRay.REMUX.mkv"
	l.write(found, 20000)
	tidy := l.tidy().WithEvents(l.db)
	item, ok := findingAt(scanned(t, tidy), found)
	if !ok {
		t.Fatal("no duplicate found")
	}

	if _, err := tidy.StartDeletion(ctx, app.TidyDeleteRequest{Items: []app.TidyDeleteItem{
		{
			RootFolderID: item.KeptRootFolderID, Path: item.KeptPath, MediaFileID: item.KeptMediaFileID,
			Replacement: &app.TidyReplacement{RootFolderID: item.RootFolderID, Path: item.Path},
		},
		{RootFolderID: 999, Path: "Nowhere/gone.mkv"},
	}}); err != nil {
		t.Fatal(err)
	}
	tidy.Wait()

	events, err := l.db.EventsAfter(ctx, 0, 20)
	if err != nil {
		t.Fatal(err)
	}
	var files []core.EventKind
	var summary *core.LibraryTidySummary
	for _, event := range events {
		switch event.Kind {
		case core.EventImported, core.EventRenamed:
			if !event.Bulk {
				t.Errorf("%s event = %+v, want it marked as part of the removal run", event.Kind, event.Event)
			}
			files = append(files, event.Kind)
		case core.EventLibraryTidied:
			summary = event.LibraryTidy
		}
	}
	if len(files) != 2 || summary == nil {
		t.Fatalf("events = %+v, want the file renamed and imported, and the summary", events)
	}
	if summary.Deleted != 1 || summary.Replaced != 1 || summary.Failed != 1 || summary.Total != 2 || summary.BytesFreed != 10000 ||
		!slices.Equal(summary.Titles, []string{"The Matrix"}) || !slices.Equal(summary.Failures, []string{"gone.mkv"}) || summary.Stopped {
		t.Errorf("summary = %+v, want The Matrix replaced and gone.mkv failed, of 2", summary)
	}
	if _, ok := tidy.LiveTidy(); ok {
		t.Error("LiveTidy once over = found, want none")
	}
}
