package store_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
)

func TestMediaSummariesCountWhatEachMediaHolds(t *testing.T) {
	t.Parallel()
	s := open(t, filepath.Join(t.TempDir(), "sorraa.db"))
	ctx := context.Background()
	at := time.Date(2026, 10, 9, 12, 0, 0, 0, time.UTC)

	film, err := s.CreateMedia(ctx, movie(t, 603, "The Matrix"))
	if err != nil {
		t.Fatal(err)
	}
	show, err := s.CreateMedia(ctx, series(t))
	if err != nil {
		t.Fatal(err)
	}
	save := func(media core.Media, unit core.Unit, path string, size int64, quality core.Quality, languages ...string) {
		t.Helper()
		if _, err := s.SaveMediaFile(ctx, core.MediaFile{
			MediaID: media.ID, UnitID: unit.ID, VersionID: media.Versions[0].ID, RootFolderID: 1, Path: path, Size: size,
			Quality: quality, Languages: languages, ImportedAt: at,
		}); err != nil {
			t.Fatal(err)
		}
	}
	save(film, film.Units[0], "The Matrix.mkv", 40<<30, core.QualityRemux2160p, "en")
	// Units of the series: the specials season, its episode, season 1, the
	// pilot (out on 2008-01-20), episode 2 (no date), season 2, its episode
	// (no date). The pilot and episode 2 share one file.
	save(show, show.Units[3], "S01E01-E02.mkv", 2<<30, core.QualityWebDL1080p, "fr", "multi")
	save(show, show.Units[4], "S01E01-E02.mkv", 2<<30, core.QualityWebDL1080p, "fr", "multi")
	save(show, show.Units[1], "S00E01.mkv", 1<<30, core.QualityHDTV720p, "en")

	got, err := s.MediaSummaries(ctx, time.Date(2026, 11, 26, 20, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("MediaSummaries() error = %v", err)
	}
	want := []core.MediaSummary{
		{
			MediaID: film.ID, Kind: core.MediaKindMovie, Title: "The Matrix", Year: 1999, Monitored: true, AddedAt: film.AddedAt, TMDBID: 603,
			Overview: film.Overview, PosterPath: film.PosterPath,
			Versions: []core.VersionSummary{{ID: film.Versions[0].ID, Name: core.DefaultVersionName}},
			Units:    1, Released: 1, Held: 1, LastRelease: time.Date(1999, 3, 31, 0, 0, 0, 0, time.UTC),
			FileGroups:     []core.FileGroup{{VersionID: film.Versions[0].ID, Quality: core.QualityRemux2160p, Units: 1, Files: 1, Size: 40 << 30}},
			AudioLanguages: []string{"en"},
		},
		{
			MediaID: show.ID, Kind: core.MediaKindSeries, Title: "Breaking Bad", Year: 2008, Monitored: true, AddedAt: show.AddedAt, TMDBID: 1396,
			Overview: show.Overview, PosterPath: show.PosterPath, SeriesStatus: core.SeriesStatusContinuing,
			Versions: []core.VersionSummary{{ID: show.Versions[0].ID, Name: core.DefaultVersionName}},
			Seasons:  2, Units: 3, Released: 1, Held: 1, LastRelease: time.Date(2008, 1, 20, 0, 0, 0, 0, time.UTC),
			FileGroups: []core.FileGroup{
				{VersionID: show.Versions[0].ID, Quality: core.QualityHDTV720p, Units: 1, Files: 1, Size: 1 << 30},
				{VersionID: show.Versions[0].ID, Quality: core.QualityWebDL1080p, Units: 2, Files: 1, Size: 2 << 30},
			},
			AudioLanguages: []string{"en", "fr"},
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("MediaSummaries() =\n%+v\nwant\n%+v", got, want)
	}

	// A day before the pilot, nothing of the series was out.
	early, err := s.MediaSummaries(ctx, time.Date(2008, 1, 19, 23, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if series := early[1]; series.Released != 0 || series.Held != 0 || !series.NextRelease.Equal(time.Date(2008, 1, 20, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("before the pilot: released %d, held %d, next %v", series.Released, series.Held, series.NextRelease)
	}
}

func TestLibraryRevisionMovesWithWhatTheSummariesRead(t *testing.T) {
	t.Parallel()
	s := open(t, filepath.Join(t.TempDir(), "sorraa.db"))
	ctx := context.Background()
	last, err := s.LibraryRevision(ctx)
	if err != nil {
		t.Fatal(err)
	}
	after := func(what string, change func() error, wantMoved bool) {
		t.Helper()
		if err := change(); err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		revision, err := s.LibraryRevision(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if moved := revision != last; moved != wantMoved {
			t.Errorf("%s: revision %d then %d, moved = %t, want %t", what, last, revision, moved, wantMoved)
		}
		last = revision
	}

	var film core.Media
	after("a media added", func() (err error) { film, err = s.CreateMedia(ctx, movie(t, 603, "The Matrix")); return err }, true)
	after("a media no longer monitored", func() error { return s.SetMediaMonitored(ctx, film.ID, false) }, true)
	// The summaries do not read the monitoring of a unit (ADR 0049).
	after("a unit no longer monitored", func() error { return s.SetUnitsMonitored(ctx, film.ID, []int64{film.Units[0].ID}, false) }, false)
	var file core.MediaFile
	after("a file held", func() (err error) {
		file, err = s.SaveMediaFile(ctx, core.MediaFile{
			MediaID: film.ID, UnitID: film.Units[0].ID, VersionID: film.Versions[0].ID, RootFolderID: 1,
			Path: "The Matrix.mkv", Size: 1 << 30, Quality: core.QualityWebDL1080p, ImportedAt: time.Now(),
		})

		return err
	}, true)
	// What a probe reads beside the languages is no part of the summaries;
	// the languages are.
	after("a file probed, its languages as they were", func() error {
		probed := file
		probed.MediaInfo = core.MediaInfo{Version: core.MediaInfoVersion, DurationSeconds: 8160}

		return s.SaveMediaFileTracks(ctx, probed)
	}, false)
	after("a file probed, its languages read", func() error {
		probed := file
		probed.Languages, probed.TracksProbed = []string{"en", "fr"}, true

		return s.SaveMediaFileTracks(ctx, probed)
	}, true)
	after("a file removed", func() error { return s.DeleteMediaFile(ctx, film.ID, file.ID) }, true)
	var profile core.QualityProfile
	after("a profile added", func() (err error) {
		profile, err = s.CreateQualityProfile(ctx, core.QualityProfile{
			Name: "Mine", Qualities: []core.Quality{core.QualityWebDL1080p}, Cutoff: core.QualityWebDL1080p,
		})

		return err
	}, true)
	after("a version given the profile", func() error {
		return s.SetVersionQualityProfile(ctx, film.ID, film.Versions[0].ID, profile.ID)
	}, true)
	after("a saved filter", func() error {
		_, err := s.AddLibraryFilter(ctx, core.LibraryFilter{Name: "Films"})

		return err
	}, false)
	after("a media removed", func() error { return s.DeleteMedia(ctx, film.ID) }, true)
}

func TestMediaSummariesSinceReadsWhatChanged(t *testing.T) {
	t.Parallel()
	s := open(t, filepath.Join(t.TempDir(), "sorraa.db"))
	ctx := context.Background()
	now := time.Date(2026, 11, 27, 9, 0, 0, 0, time.UTC)
	matrix, err := s.CreateMedia(ctx, movie(t, 603, "The Matrix"))
	if err != nil {
		t.Fatal(err)
	}
	dune, err := s.CreateMedia(ctx, movie(t, 438631, "Dune"))
	if err != nil {
		t.Fatal(err)
	}
	since, err := s.LibraryRevision(ctx)
	if err != nil {
		t.Fatal(err)
	}
	read := func() core.LibraryChanges {
		t.Helper()
		changes, err := s.MediaSummariesSince(ctx, now, since)
		if err != nil {
			t.Fatal(err)
		}

		return changes
	}
	if changes := read(); changes.All || len(changes.MediaIDs) != 0 || len(changes.Summaries) != 0 {
		t.Fatalf("nothing changed: %+v", changes)
	}

	if _, err := s.SaveMediaFile(ctx, core.MediaFile{
		MediaID: dune.ID, UnitID: dune.Units[0].ID, VersionID: dune.Versions[0].ID, RootFolderID: 1,
		Path: "Dune.mkv", Size: 8 << 30, Quality: core.QualityWebDL1080p, Languages: []string{"fr"}, ImportedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteMedia(ctx, matrix.ID); err != nil {
		t.Fatal(err)
	}
	changes := read()
	if changes.All || !slices.Equal(changes.MediaIDs, []int64{matrix.ID, dune.ID}) || len(changes.Summaries) != 1 {
		t.Fatalf("a file held, a media removed: %+v", changes)
	}
	whole, err := s.MediaSummaries(ctx, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(whole) != 1 || !reflect.DeepEqual(changes.Summaries[0], whole[0]) {
		t.Errorf("summary read again = %+v, want the one read whole %+v", changes.Summaries[0], whole)
	}

	if _, err := s.CreateQualityProfile(ctx, core.QualityProfile{
		Name: "Mine", Qualities: []core.Quality{core.QualityWebDL1080p}, Cutoff: core.QualityWebDL1080p,
	}); err != nil {
		t.Fatal(err)
	}
	if changes := read(); !changes.All {
		t.Errorf("a profile added: %+v, want every media read again", changes)
	}
}

// A migration that rebuilds a table drops its triggers: this says so before
// a summary of the library is kept past a change.
func TestEveryTableTheSummariesReadMovesTheRevision(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "sorraa.db")
	open(t, path)
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path)+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })

	rows, err := db.QueryContext(context.Background(),
		`SELECT name FROM sqlite_master WHERE type = 'trigger' AND sql LIKE '%UPDATE library_revision SET revision = revision + 1%'`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	triggers := map[string]bool{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		triggers[name] = true
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{
		"media", "units", "versions", "media_files", "quality_profiles", "quality_profile_qualities", "quality_profile_defaults",
	} {
		for _, event := range []string{"insert", "update", "delete"} {
			if name := fmt.Sprintf("%s_%s_moves_library_revision", table, event); !triggers[name] {
				t.Errorf("no trigger %s", name)
			}
		}
	}
}

func TestLibraryFiltersAreSavedByName(t *testing.T) {
	t.Parallel()
	s := open(t, filepath.Join(t.TempDir(), "sorraa.db"))
	ctx := context.Background()
	yes, size, minutes := true, int64(50<<30), 90
	criteria := core.LibraryCriteria{
		Kind: core.MediaKindSeries, Search: "star", Monitored: &yes,
		States: []core.LibraryState{core.LibraryStateIncomplete}, QualityProfileIDs: []int64{5},
		Qualities: []core.Quality{core.QualityWebDL2160p}, RootFolderIDs: []int64{2}, SizeMin: &size,
		YearFrom: 2000, YearTo: 2026, OriginalLanguages: []string{"fr"}, AudioLanguages: []string{"fr", "en"},
		AddedFrom: time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC), AddedWithinDays: 30, RuntimeMax: &minutes,
	}

	big, err := s.AddLibraryFilter(ctx, core.LibraryFilter{Name: "Séries incomplètes", Criteria: criteria})
	if err != nil || big.ID == 0 {
		t.Fatalf("AddLibraryFilter() = %+v, %v", big, err)
	}
	films, err := s.AddLibraryFilter(ctx, core.LibraryFilter{Name: "Films 4K", Criteria: core.LibraryCriteria{Kind: core.MediaKindMovie}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddLibraryFilter(ctx, core.LibraryFilter{Name: "films 4k"}); !errors.Is(err, core.ErrLibraryFilterExists) {
		t.Errorf("a second filter named alike: error = %v, want ErrLibraryFilterExists", err)
	}

	listed, err := s.ListLibraryFilters(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if want := []core.LibraryFilter{films, big}; !reflect.DeepEqual(listed, want) {
		t.Errorf("ListLibraryFilters() = %+v, want %+v", listed, want)
	}

	films.Name, films.Criteria = "Films", core.LibraryCriteria{}
	if _, err := s.ReplaceLibraryFilter(ctx, films); err != nil {
		t.Fatal(err)
	}
	if got, err := s.LibraryFilter(ctx, films.ID); err != nil || !reflect.DeepEqual(got, films) {
		t.Errorf("LibraryFilter() = %+v, %v; want %+v", got, err, films)
	}
	films.Name = "Séries incomplètes"
	if _, err := s.ReplaceLibraryFilter(ctx, films); !errors.Is(err, core.ErrLibraryFilterExists) {
		t.Errorf("renamed like another: error = %v, want ErrLibraryFilterExists", err)
	}

	if err := s.RemoveLibraryFilter(ctx, films.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.LibraryFilter(ctx, films.ID); !errors.Is(err, core.ErrLibraryFilterNotFound) {
		t.Errorf("after removal: error = %v, want ErrLibraryFilterNotFound", err)
	}
	if err := s.RemoveLibraryFilter(ctx, films.ID); !errors.Is(err, core.ErrLibraryFilterNotFound) {
		t.Errorf("second removal: error = %v, want ErrLibraryFilterNotFound", err)
	}
	if _, err := s.ReplaceLibraryFilter(ctx, core.LibraryFilter{ID: 999, Name: "Ghost"}); !errors.Is(err, core.ErrLibraryFilterNotFound) {
		t.Errorf("replacing an unknown filter: error = %v, want ErrLibraryFilterNotFound", err)
	}
}
