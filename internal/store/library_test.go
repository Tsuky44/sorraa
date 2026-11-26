package store_test

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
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
			Versions: []core.VersionSummary{{ID: film.Versions[0].ID}},
			Units:    1, Released: 1, Held: 1, LastRelease: time.Date(1999, 3, 31, 0, 0, 0, 0, time.UTC),
			FileGroups:     []core.FileGroup{{VersionID: film.Versions[0].ID, Quality: core.QualityRemux2160p, Units: 1, Files: 1, Size: 40 << 30}},
			AudioLanguages: []string{"en"},
		},
		{
			MediaID: show.ID, Kind: core.MediaKindSeries, Title: "Breaking Bad", Year: 2008, Monitored: true, AddedAt: show.AddedAt, TMDBID: 1396,
			Versions: []core.VersionSummary{{ID: show.Versions[0].ID}},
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
