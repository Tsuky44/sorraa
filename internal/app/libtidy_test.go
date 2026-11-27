package app_test

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
	"github.com/Tsuky44/sorraa/internal/fileops"
	"github.com/Tsuky44/sorraa/internal/store"
)

func openAppTestDB(t *testing.T) *store.Store {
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

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func TestLibraryTidyDetectsDuplicatesSamplesExtrasOrphansAndEmptyDirs(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	db := openAppTestDB(t)
	rootDir := t.TempDir()

	root, err := db.CreateRootFolder(ctx, core.RootFolder{Path: rootDir, DefaultFor: []core.MediaKind{core.MediaKindMovie, core.MediaKindSeries}})
	if err != nil {
		t.Fatal(err)
	}

	movieMeta := core.TitleMetadata{
		Kind: core.MediaKindMovie, TMDBID: 603, Title: "The Matrix", OriginalTitle: "The Matrix",
		ReleaseDate: time.Date(1999, 3, 31, 0, 0, 0, 0, time.UTC),
	}
	movie, err := core.NewMedia(movieMeta, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	movie.Versions[0].RootFolderID = root.ID
	movie, err = db.CreateMedia(ctx, movie)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.SaveMediaFile(ctx, core.MediaFile{
		MediaID: movie.ID, UnitID: movie.Units[0].ID, VersionID: movie.Versions[0].ID,
		RootFolderID: root.ID, Path: "The Matrix (1999)/The Matrix (1999) Bluray-1080p.mkv",
		Size: 10000, Quality: core.QualityBluray1080p, ImportedAt: time.Now(),
	}); err != nil {
		t.Fatal(err)
	}

	seriesMeta := core.TitleMetadata{
		Kind: core.MediaKindSeries, TMDBID: 1396, Title: "Breaking Bad", OriginalTitle: "Breaking Bad",
		ReleaseDate: time.Date(2008, 1, 20, 0, 0, 0, 0, time.UTC),
		Seasons: []core.SeasonMetadata{{
			Number:   1,
			Episodes: []core.EpisodeMetadata{{Number: 1, Title: "Pilot"}},
		}},
	}
	series, err := core.NewMedia(seriesMeta, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	series.Versions[0].RootFolderID = root.ID
	series, err = db.CreateMedia(ctx, series)
	if err != nil {
		t.Fatal(err)
	}
	ep1 := series.Units[1]
	if _, err := db.SaveMediaFile(ctx, core.MediaFile{
		MediaID: series.ID, UnitID: ep1.ID, VersionID: series.Versions[0].ID,
		RootFolderID: root.ID, Path: "Breaking Bad (2008)/Season 01/Breaking Bad - S01E01 - Pilot.mkv",
		Size: 5000, Quality: core.QualityWebDL1080p, ImportedAt: time.Now(),
	}); err != nil {
		t.Fatal(err)
	}

	writeDisk := func(rel string, size int) {
		t.Helper()
		full := filepath.Join(rootDir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, make([]byte, size), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	// Held files.
	writeDisk("The Matrix (1999)/The Matrix (1999) Bluray-1080p.mkv", 10000)
	writeDisk("Breaking Bad (2008)/Season 01/Breaking Bad - S01E01 - Pilot.mkv", 5000)
	// Movie duplicate (same folder) + movie duplicate (another file matching title & year).
	writeDisk("The Matrix (1999)/The.Matrix.1999.720p.avi", 2000)
	writeDisk("The.Matrix.1999.DVDRip.mp4", 1500)
	// Series episode duplicate.
	writeDisk("Breaking Bad (2008)/Breaking.Bad.S01E01.HDTV.avi", 1200)
	// Sample & Extra.
	writeDisk("The Matrix (1999)/The.Matrix.1999.sample.mkv", 100)
	writeDisk("The Matrix (1999)/Extras/Making Of.mkv", 800)
	// Unlinked orphan pair (two untracked files for Inception: bigger kept as orphan, smaller as duplicate).
	writeDisk("Inception.2010.1080p.mkv", 9000)
	writeDisk("Inception.2010.720p.mkv", 3000)
	// Empty / video-less dir.
	writeDisk("Old Movie (2015)/movie.nfo", 50)

	files := fileops.New(db, time.Now)
	invalidated := false
	tidy := app.NewLibraryTidy(db, db, fileops.Dirs{}, files, time.Now, func() { invalidated = true })

	report, err := tidy.Scan(ctx)
	if err != nil {
		t.Fatalf("Scan() error = %v", err)
	}

	byPath := map[string]app.TidyItem{}
	for _, item := range report.Items {
		byPath[item.Path] = item
	}

	assertCat := func(path string, want app.TidyCategory) {
		t.Helper()
		got, ok := byPath[path]
		if !ok {
			t.Fatalf("missing tidy item %q in %+v", path, report.Items)
		}
		if got.Category != want {
			t.Errorf("%q category = %q, want %q", path, got.Category, want)
		}
	}
	assertCat("The Matrix (1999)/The.Matrix.1999.720p.avi", app.TidyDuplicate)
	assertCat("The.Matrix.1999.DVDRip.mp4", app.TidyDuplicate)
	assertCat("Breaking Bad (2008)/Breaking.Bad.S01E01.HDTV.avi", app.TidyDuplicate)
	assertCat("The Matrix (1999)/The.Matrix.1999.sample.mkv", app.TidySample)
	assertCat("The Matrix (1999)/Extras/Making Of.mkv", app.TidyExtra)
	assertCat("Inception.2010.720p.mkv", app.TidyDuplicate)
	assertCat("Inception.2010.1080p.mkv", app.TidyOrphan)
	assertCat("Old Movie (2015)", app.TidyEmptyDir)

	if dup := byPath["The Matrix (1999)/The.Matrix.1999.720p.avi"]; dup.KeptPath != "The Matrix (1999)/The Matrix (1999) Bluray-1080p.mkv" || dup.MediaID != movie.ID {
		t.Errorf("movie duplicate metadata = %+v", dup)
	}
	if _, trackedListed := byPath["The Matrix (1999)/The Matrix (1999) Bluray-1080p.mkv"]; trackedListed {
		t.Error("tracked file must never appear in tidy items")
	}

	// Safety: refusing to delete a held file when MediaFileID is 0.
	badDel, err := tidy.Delete(ctx, app.TidyDeleteRequest{
		Items: []app.TidyDeleteItem{{RootFolderID: root.ID, Path: "The Matrix (1999)/The Matrix (1999) Bluray-1080p.mkv"}},
	})
	if err != nil {
		t.Fatalf("Delete() error = %v", err)
	}
	if len(badDel.Failed) != 1 || badDel.Deleted != 0 {
		t.Errorf("Delete(held) = %+v, want 1 failure and 0 deleted", badDel)
	}

	// Trash deletion for a duplicate & delete for an empty dir.
	del, err := tidy.Delete(ctx, app.TidyDeleteRequest{
		Permanent: false,
		Items: []app.TidyDeleteItem{
			{RootFolderID: root.ID, Path: "The.Matrix.1999.DVDRip.mp4"},
			{RootFolderID: root.ID, Path: "Old Movie (2015)", IsDir: true},
		},
	})
	if err != nil {
		t.Fatalf("Delete() error = %v", err)
	}
	if del.Deleted != 2 || len(del.Failed) != 0 || del.BytesFreed != 1550 || !invalidated {
		t.Errorf("Delete() = %+v, invalidated=%v", del, invalidated)
	}
	if _, err := os.Stat(filepath.Join(rootDir, "The.Matrix.1999.DVDRip.mp4")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("trashed duplicate still exists: %v", err)
	}
	if _, err := os.Stat(filepath.Join(rootDir, "Old Movie (2015)")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("deleted empty dir still exists: %v", err)
	}
}

func TestLibraryTidyDetectsIdenticalQualityAcrossVersions(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	db := openAppTestDB(t)
	rootDir := t.TempDir()

	root, err := db.CreateRootFolder(ctx, core.RootFolder{Path: rootDir, DefaultFor: []core.MediaKind{core.MediaKindMovie}})
	if err != nil {
		t.Fatal(err)
	}

	movie, err := core.NewMedia(core.TitleMetadata{
		Kind: core.MediaKindMovie, TMDBID: 550, Title: "Fight Club",
		ReleaseDate: time.Date(1999, 10, 15, 0, 0, 0, 0, time.UTC),
	}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	movie.Versions = []core.Version{
		{Name: "Default", RootFolderID: root.ID},
		{Name: "Copy", RootFolderID: root.ID},
	}
	movie, err = db.CreateMedia(ctx, movie)
	if err != nil {
		t.Fatal(err)
	}

	for _, pair := range []struct {
		vIdx int
		path string
		size int64
	}{
		{0, "Fight Club (1999) Bluray-1080p.mkv", 10000},
		{1, "Fight Club (1999) Copy Bluray-1080p.mkv", 8000},
	} {
		full := filepath.Join(rootDir, pair.path)
		if err := os.WriteFile(full, make([]byte, pair.size), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := db.SaveMediaFile(ctx, core.MediaFile{
			MediaID: movie.ID, UnitID: movie.Units[0].ID, VersionID: movie.Versions[pair.vIdx].ID,
			RootFolderID: root.ID, Path: pair.path, Size: pair.size, Quality: core.QualityBluray1080p, ImportedAt: time.Now(),
		}); err != nil {
			t.Fatal(err)
		}
	}

	tidy := app.NewLibraryTidy(db, db, fileops.Dirs{}, fileops.New(db, time.Now), time.Now, nil)
	report, err := tidy.Scan(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Items) != 1 || report.Items[0].Category != app.TidyIdenticalVersion || report.Items[0].MediaFileID == 0 {
		t.Fatalf("Scan() = %+v, want 1 identical_quality item with MediaFileID", report.Items)
	}

	del, err := tidy.Delete(ctx, app.TidyDeleteRequest{
		Permanent: true,
		Items:     []app.TidyDeleteItem{{RootFolderID: root.ID, Path: report.Items[0].Path, MediaFileID: report.Items[0].MediaFileID}},
	})
	if err != nil || del.Deleted != 1 {
		t.Fatalf("Delete(identical_quality) = %+v, %v", del, err)
	}
	updated, err := db.Media(ctx, movie.ID)
	if err != nil || len(updated.Files) != 1 {
		t.Fatalf("media files after delete = %d, err=%v; want 1", len(updated.Files), err)
	}
}

// tidyFixture is a root folder holding a film the library holds, a second
// copy of it, a sample and a folder without a video.
func tidyFixture(t *testing.T) (*store.Store, core.RootFolder) {
	t.Helper()
	ctx := context.Background()
	db := openAppTestDB(t)
	rootDir := t.TempDir()
	root, err := db.CreateRootFolder(ctx, core.RootFolder{Path: rootDir, DefaultFor: []core.MediaKind{core.MediaKindMovie}})
	if err != nil {
		t.Fatal(err)
	}
	movie, err := core.NewMedia(core.TitleMetadata{
		Kind: core.MediaKindMovie, TMDBID: 603, Title: "The Matrix",
		ReleaseDate: time.Date(1999, 3, 31, 0, 0, 0, 0, time.UTC),
	}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	movie.Versions[0].RootFolderID = root.ID
	movie, err = db.CreateMedia(ctx, movie)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.SaveMediaFile(ctx, core.MediaFile{
		MediaID: movie.ID, UnitID: movie.Units[0].ID, VersionID: movie.Versions[0].ID,
		RootFolderID: root.ID, Path: "The Matrix (1999)/The Matrix (1999) Bluray-1080p.mkv",
		Size: 10000, Quality: core.QualityBluray1080p, ImportedAt: time.Now(),
	}); err != nil {
		t.Fatal(err)
	}
	for rel, size := range map[string]int{
		"The Matrix (1999)/The Matrix (1999) Bluray-1080p.mkv": 10000,
		"The Matrix (1999)/The.Matrix.1999.720p.avi":           2000,
		"The Matrix (1999)/The.Matrix.1999.sample.mkv":         100,
		"The Matrix (1999)/poster.jpg":                         30,
		"Old Movie (2015)/movie.nfo":                           50,
		"Old Movie (2015)/fanart.jpg":                          70,
	} {
		full := filepath.Join(rootDir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, make([]byte, size), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	return db, root
}

// countingDisk counts the sizes asked of the disk.
type countingDisk struct {
	fileops.Dirs
	sized atomic.Int64
}

func (d *countingDisk) ScanFolder(root, rel string, sized func(string) bool) ([]core.DiskEntry, error) {
	return d.Dirs.ScanFolder(root, rel, func(path string) bool {
		if sized(path) {
			d.sized.Add(1)

			return true
		}

		return false
	})
}

func (d *countingDisk) FileSize(path string) (int64, error) {
	d.sized.Add(1)

	return d.Dirs.FileSize(path)
}

func TestLibraryTidyWeighsOnlyWhatItReports(t *testing.T) {
	t.Parallel()
	db, _ := tidyFixture(t)
	disk := &countingDisk{}
	report, err := app.NewLibraryTidy(db, db, disk, nil, time.Now, nil).Scan(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	sizes := map[string]int64{}
	for _, item := range report.Items {
		sizes[item.Path] = item.Size
	}
	want := map[string]int64{
		"The Matrix (1999)/The.Matrix.1999.720p.avi":   2000,
		"The Matrix (1999)/The.Matrix.1999.sample.mkv": 100,
		"Old Movie (2015)": 120,
	}
	if len(sizes) != len(want) {
		t.Errorf("items = %v, want %v", sizes, want)
	}
	for path, size := range want {
		if sizes[path] != size {
			t.Errorf("size of %q = %d, want %d", path, sizes[path], size)
		}
	}
	// The held film and the poster beside it are never weighed: two
	// unknown videos and the two files of the folder without a video.
	if got := disk.sized.Load(); got != 4 {
		t.Errorf("sizes asked = %d, want 4", got)
	}
}

func TestLibraryTidyScanRunsInTheBackgroundAndKeepsItsReport(t *testing.T) {
	t.Parallel()
	db, root := tidyFixture(t)
	tidy := app.NewLibraryTidy(db, db, fileops.Dirs{}, fileops.New(db, time.Now), time.Now, nil)
	if _, ok := tidy.LatestScan(); ok {
		t.Fatal("LatestScan() before any scan reports one")
	}

	started := tidy.StartScan(context.Background(), false)
	if started.Status != app.TidyScanRunning || started.ID == 0 {
		t.Fatalf("StartScan() = %+v, want a running scan", started)
	}
	tidy.Wait()

	scan, ok := tidy.LatestScan()
	if !ok || scan.ID != started.ID || scan.Status != app.TidyScanDone || scan.Report == nil {
		t.Fatalf("LatestScan() = %+v, %v; want the scan done with its report", scan, ok)
	}
	if scan.Media != 1 || len(scan.Roots) != 1 || scan.Roots[0].Folders != 2 || scan.Roots[0].FoldersDone != 2 || scan.Roots[0].Files != 6 {
		t.Errorf("progress = media %d, roots %+v; want 1 media, 2 of 2 folders and 6 files read", scan.Media, scan.Roots)
	}
	if scan.Found[app.TidyDuplicate] != 1 || scan.Found[app.TidySample] != 1 || scan.Found[app.TidyEmptyDir] != 1 || scan.EndedAt.IsZero() {
		t.Errorf("found = %v, ended %v", scan.Found, scan.EndedAt)
	}

	// What is deleted leaves the report read again.
	if _, err := tidy.Delete(context.Background(), app.TidyDeleteRequest{Permanent: true, Items: []app.TidyDeleteItem{
		{RootFolderID: root.ID, Path: "The Matrix (1999)/The.Matrix.1999.720p.avi"},
	}}); err != nil {
		t.Fatal(err)
	}
	after, _ := tidy.LatestScan()
	if len(after.Report.Items) != 2 || after.Report.Counts[app.TidyDuplicate] != 0 || after.Report.TotalBytes != 220 {
		t.Errorf("report after deletion = %+v", after.Report)
	}
	if len(scan.Report.Items) != 3 {
		t.Errorf("a report read before the deletion changed: %d items", len(scan.Report.Items))
	}

	schedule, err := tidy.Schedule(context.Background())
	if err != nil || schedule.Every != app.TidyNever || schedule.LastScanAt.IsZero() || !schedule.NextScanAt.IsZero() {
		t.Errorf("Schedule() = %+v, %v; want never, with the last scan", schedule, err)
	}
}

func TestLibraryTidyScheduleStartsAScanWhenDue(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	db, _ := tidyFixture(t)
	now := time.Date(2026, 11, 27, 3, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	tidy := app.NewLibraryTidy(db, db, fileops.Dirs{}, nil, clock, nil)

	if _, err := tidy.SetSchedule(ctx, "hourly"); !errors.Is(err, core.ErrInvalid) {
		t.Errorf("SetSchedule(hourly) error = %v, want ErrInvalid", err)
	}
	if err := tidy.ScheduleJob(ctx, ""); err != nil {
		t.Fatal(err)
	}
	if _, ok := tidy.LatestScan(); ok {
		t.Fatal("a scan started while the schedule is off")
	}

	schedule, err := tidy.SetSchedule(ctx, app.TidyDaily)
	if err != nil || schedule.Every != app.TidyDaily || !schedule.NextScanAt.Equal(now) {
		t.Fatalf("SetSchedule(day) = %+v, %v; want due now", schedule, err)
	}
	if err := tidy.ScheduleJob(ctx, ""); err != nil {
		t.Fatal(err)
	}
	tidy.Wait()
	scan, ok := tidy.LatestScan()
	if !ok || !scan.Scheduled || scan.Status != app.TidyScanDone {
		t.Fatalf("LatestScan() = %+v, %v; want a scheduled scan done", scan, ok)
	}

	schedule, err = tidy.Schedule(ctx)
	if err != nil || !schedule.LastScanAt.Equal(now) || !schedule.NextScanAt.Equal(now.Add(24*time.Hour)) {
		t.Fatalf("Schedule() after the scan = %+v, %v; want the next one a day later", schedule, err)
	}
	if err := tidy.ScheduleJob(ctx, ""); err != nil {
		t.Fatal(err)
	}
	if again, _ := tidy.LatestScan(); again.ID != scan.ID {
		t.Errorf("a scan started before it was due: %d", again.ID)
	}
}
