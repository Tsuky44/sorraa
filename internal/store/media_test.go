package store_test

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
	"github.com/Tsuky44/sorraa/internal/store"
)

func open(t *testing.T, path string) *store.Store {
	t.Helper()

	s, err := store.Open(context.Background(), path)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Errorf("Close() error = %v", err)
		}
	})

	return s
}

func movie(t *testing.T, tmdbID int64, title string) core.Media {
	t.Helper()

	return newMedia(t, core.TitleMetadata{
		Kind: core.MediaKindMovie, TMDBID: tmdbID, Title: title, ReleaseDate: time.Date(1999, 3, 31, 0, 0, 0, 0, time.UTC),
	})
}

func newMedia(t *testing.T, meta core.TitleMetadata) core.Media {
	t.Helper()

	media, err := core.NewMedia(meta, time.Date(2026, 10, 9, 10, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}

	return media
}

func series(t *testing.T) core.Media {
	t.Helper()

	return newMedia(t, core.TitleMetadata{
		Kind: core.MediaKindSeries, TMDBID: 1396, Title: "Breaking Bad", ReleaseDate: time.Date(2008, 1, 20, 0, 0, 0, 0, time.UTC),
		SeriesStatus: core.SeriesStatusContinuing,
		Seasons: []core.SeasonMetadata{
			{Number: 0, Title: "Specials", Episodes: []core.EpisodeMetadata{{Number: 1, Title: "Good Cop / Bad Cop"}}},
			{Number: 1, Title: "Season 1", Episodes: []core.EpisodeMetadata{
				{Number: 1, Title: "Pilot", ReleaseDate: time.Date(2008, 1, 20, 0, 0, 0, 0, time.UTC)},
				{Number: 2, Title: "Cat's in the Bag..."},
			}},
			{Number: 2, Title: "Season 2", Episodes: []core.EpisodeMetadata{{Number: 1, Title: "Seven Thirty-Seven"}}},
		},
	})
}

func TestCreateMediaRoundTrips(t *testing.T) {
	t.Parallel()
	s := open(t, filepath.Join(t.TempDir(), "sorraa.db"))
	ctx := context.Background()

	created, err := s.CreateMedia(ctx, movie(t, 603, "The Matrix"))
	if err != nil {
		t.Fatalf("CreateMedia() error = %v", err)
	}
	if created.ID == 0 || created.Units[0].ID == 0 || created.Versions[0].ID == 0 {
		t.Fatalf("CreateMedia() left an identifier unset: %+v", created)
	}

	got, err := s.Media(ctx, created.ID)
	if err != nil {
		t.Fatalf("Media() error = %v", err)
	}
	if !reflect.DeepEqual(got, created) {
		t.Errorf("Media() =\n%+v\nwant\n%+v", got, created)
	}
}

func TestCreateMediaRoundTripsASeries(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "sorraa.db")
	s := open(t, path)
	ctx := context.Background()

	created, err := s.CreateMedia(ctx, series(t))
	if err != nil {
		t.Fatalf("CreateMedia() error = %v", err)
	}
	for i, unit := range created.Units {
		if unit.ID == 0 {
			t.Fatalf("CreateMedia() left the identifier of unit %d unset: %+v", i, unit)
		}
	}

	got, err := s.Media(ctx, created.ID)
	if err != nil {
		t.Fatalf("Media() error = %v", err)
	}
	if !reflect.DeepEqual(got, created) {
		t.Errorf("Media() =\n%+v\nwant\n%+v", got, created)
	}

	// Every episode hangs from the season that carries its number, and
	// nothing else has a parent.
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	var episodes, attached int
	err = db.QueryRowContext(ctx, `
		SELECT count(*) FILTER (WHERE u.kind = 'episode'),
		       count(*) FILTER (WHERE u.kind = 'episode' AND p.kind = 'season'
		                          AND p.season_number = u.season_number AND p.media_id = u.media_id)
		FROM units u LEFT JOIN units p ON p.id = u.parent_id
		WHERE u.kind = 'episode' OR u.parent_id IS NULL`).Scan(&episodes, &attached)
	if err != nil {
		t.Fatal(err)
	}
	if episodes != 4 || attached != 4 {
		t.Errorf("%d of %d episodes hang from their season, want 4 of 4", attached, episodes)
	}
}

func TestCreateMediaRefusesADuplicateAndKeepsNothingOfIt(t *testing.T) {
	t.Parallel()
	s := open(t, filepath.Join(t.TempDir(), "sorraa.db"))
	ctx := context.Background()

	if _, err := s.CreateMedia(ctx, movie(t, 603, "The Matrix")); err != nil {
		t.Fatal(err)
	}
	_, err := s.CreateMedia(ctx, movie(t, 603, "The Matrix"))
	if !errors.Is(err, core.ErrMediaExists) {
		t.Fatalf("CreateMedia() error = %v, want %v", err, core.ErrMediaExists)
	}

	all, err := s.ListMedia(ctx, "", "", 0, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 1 || len(all[0].Units) != 1 || len(all[0].Versions) != 1 {
		t.Errorf("library after a refused duplicate = %+v, want the first film only", all)
	}
}

func TestMediaNotFound(t *testing.T) {
	t.Parallel()
	s := open(t, filepath.Join(t.TempDir(), "sorraa.db"))

	if _, err := s.Media(context.Background(), 42); !errors.Is(err, core.ErrMediaNotFound) {
		t.Errorf("Media() error = %v, want %v", err, core.ErrMediaNotFound)
	}
}

func TestListMediaPagesById(t *testing.T) {
	t.Parallel()
	s := open(t, filepath.Join(t.TempDir(), "sorraa.db"))
	ctx := context.Background()
	for i, title := range []string{"The Matrix", "The Matrix Reloaded", "The Matrix Revolutions"} {
		if _, err := s.CreateMedia(ctx, movie(t, int64(603+i), title)); err != nil {
			t.Fatal(err)
		}
	}

	page, err := s.ListMedia(ctx, "", "", 1, 1)
	if err != nil {
		t.Fatalf("ListMedia() error = %v", err)
	}
	if len(page) != 1 || page[0].Title != "The Matrix Reloaded" {
		t.Errorf("ListMedia(after 1, limit 1) = %+v, want the second film", page)
	}
}

func TestListMediaKeepsOneKind(t *testing.T) {
	t.Parallel()
	s := open(t, filepath.Join(t.TempDir(), "sorraa.db"))
	ctx := context.Background()
	for _, media := range []core.Media{movie(t, 603, "The Matrix"), series(t), movie(t, 604, "The Matrix Reloaded")} {
		if _, err := s.CreateMedia(ctx, media); err != nil {
			t.Fatal(err)
		}
	}

	films, err := s.ListMedia(ctx, core.MediaKindMovie, "", 1, 10)
	if err != nil {
		t.Fatalf("ListMedia() error = %v", err)
	}
	if len(films) != 1 || films[0].Title != "The Matrix Reloaded" {
		t.Errorf("ListMedia(movies after 1) = %+v, want the second film only", films)
	}

	shows, err := s.ListMedia(ctx, core.MediaKindSeries, "", 0, 10)
	if err != nil {
		t.Fatalf("ListMedia() error = %v", err)
	}
	if len(shows) != 1 || shows[0].Title != "Breaking Bad" || len(shows[0].Units) != 7 {
		t.Errorf("ListMedia(series) = %+v, want the series with its units", shows)
	}
}

func TestListMediaSearchesTheTitles(t *testing.T) {
	t.Parallel()
	s := open(t, filepath.Join(t.TempDir(), "sorraa.db"))
	ctx := context.Background()
	for i, title := range []string{"The Matrix", "Alien", "100% Wolf", "Snake_Eyes"} {
		if _, err := s.CreateMedia(ctx, movie(t, int64(603+i), title)); err != nil {
			t.Fatal(err)
		}
	}

	for search, want := range map[string]string{
		"matrix":  "The Matrix",
		"  ALIEN": "Alien",
		"%":       "100% Wolf",
		"_":       "Snake_Eyes",
	} {
		found, err := s.ListMedia(ctx, "", search, 0, 10)
		if err != nil {
			t.Fatalf("ListMedia(%q) error = %v", search, err)
		}
		if len(found) != 1 || found[0].Title != want {
			t.Errorf("ListMedia(%q) = %+v, want %q only", search, found, want)
		}
	}

	if found, err := s.ListMedia(ctx, core.MediaKindSeries, "matrix", 0, 10); err != nil || len(found) != 0 {
		t.Errorf("ListMedia(series, matrix) = %+v, %v, want nothing", found, err)
	}
}

func TestSetMonitored(t *testing.T) {
	t.Parallel()
	s := open(t, filepath.Join(t.TempDir(), "sorraa.db"))
	ctx := context.Background()
	created, err := s.CreateMedia(ctx, series(t))
	if err != nil {
		t.Fatal(err)
	}
	// Units: specials (0, 1), season 1 (2) and its episodes (3, 4), season 2.
	season1 := []int64{created.Units[2].ID, created.Units[3].ID, created.Units[4].ID}

	if err := s.SetMediaMonitored(ctx, created.ID, false); err != nil {
		t.Fatalf("SetMediaMonitored() error = %v", err)
	}
	if err := s.SetUnitsMonitored(ctx, created.ID, season1, false); err != nil {
		t.Fatalf("SetUnitsMonitored() error = %v", err)
	}

	got, err := s.Media(ctx, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Monitored {
		t.Errorf("the media is still monitored")
	}
	for i, unit := range got.Units {
		if want := i >= 5; unit.Monitored != want {
			t.Errorf("unit %d (season %d, episode %d) monitored = %v, want %v", i, unit.SeasonNumber, unit.EpisodeNumber, unit.Monitored, want)
		}
	}
}

func TestSetMonitoredOfWhatDoesNotExist(t *testing.T) {
	t.Parallel()
	s := open(t, filepath.Join(t.TempDir(), "sorraa.db"))
	ctx := context.Background()
	show, err := s.CreateMedia(ctx, series(t))
	if err != nil {
		t.Fatal(err)
	}
	film, err := s.CreateMedia(ctx, movie(t, 603, "The Matrix"))
	if err != nil {
		t.Fatal(err)
	}

	if err := s.SetMediaMonitored(ctx, 42, false); !errors.Is(err, core.ErrMediaNotFound) {
		t.Errorf("SetMediaMonitored() error = %v, want %v", err, core.ErrMediaNotFound)
	}
	// One unit of the list belongs to another media: nothing is changed.
	ids := []int64{show.Units[2].ID, film.Units[0].ID}
	if err := s.SetUnitsMonitored(ctx, show.ID, ids, false); !errors.Is(err, core.ErrUnitNotFound) {
		t.Errorf("SetUnitsMonitored() error = %v, want %v", err, core.ErrUnitNotFound)
	}
	got, err := s.Media(ctx, show.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Units[2].Monitored {
		t.Errorf("a refused change was half applied: %+v", got.Units[2])
	}
}

func TestOpenTwiceKeepsDataAndAppliesMigrationsOnce(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "sorraa.db")
	ctx := context.Background()

	first, err := store.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := first.CreateMedia(ctx, movie(t, 603, "The Matrix")); err != nil {
		t.Fatal(err)
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}

	second := open(t, path)
	all, err := second.ListMedia(ctx, "", "", 0, 10)
	if err != nil {
		t.Fatalf("ListMedia() error = %v", err)
	}
	if len(all) != 1 {
		t.Errorf("library after reopening holds %d media, want 1", len(all))
	}
}

func TestMediaTitles(t *testing.T) {
	t.Parallel()
	s := open(t, filepath.Join(t.TempDir(), "sorraa.db"))
	ctx := context.Background()

	if _, err := s.CreateMedia(ctx, movie(t, 603, "The Matrix")); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateMedia(ctx, series(t)); err != nil {
		t.Fatal(err)
	}
	got, err := s.MediaTitles(ctx)
	want := []core.MediaTitle{
		{ID: 1, Kind: core.MediaKindMovie, Title: "The Matrix", Year: 1999, TMDBID: 603},
		{ID: 2, Kind: core.MediaKindSeries, Title: "Breaking Bad", Year: 2008, TMDBID: 1396},
	}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("MediaTitles() = %+v, %v; want %+v, with their numbers", got, err, want)
	}
}

func TestCalendarListsUnitsByTheDayTheyComeOut(t *testing.T) {
	t.Parallel()
	s := open(t, filepath.Join(t.TempDir(), "sorraa.db"))
	ctx := context.Background()

	// The film came out on 1999-03-31; the pilot of the series on
	// 2008-01-20; its other episodes have no date.
	film, err := s.CreateMedia(ctx, movie(t, 603, "The Matrix"))
	if err != nil {
		t.Fatal(err)
	}
	show, err := s.CreateMedia(ctx, series(t))
	if err != nil {
		t.Fatal(err)
	}
	pilot := show.Units[3]
	if _, err := s.SaveMediaFile(ctx, core.MediaFile{
		MediaID: show.ID, UnitID: pilot.ID, VersionID: show.Versions[0].ID, Path: "a.mkv", Quality: core.QualityWebDL1080p, ImportedAt: time.Now(),
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetMediaMonitored(ctx, film.ID, false); err != nil {
		t.Fatal(err)
	}

	day := func(year int, month time.Month, d int) time.Time {
		return time.Date(year, month, d, 0, 0, 0, 0, time.UTC)
	}
	got, err := s.Calendar(ctx, day(1999, 1, 1), day(2008, 12, 31), 100)
	want := []core.CalendarEntry{
		{MediaID: film.ID, MediaTitle: "The Matrix", MediaKind: core.MediaKindMovie, TMDBID: film.TMDBID, UnitID: film.Units[0].ID, UnitKind: core.UnitKindMovie, Date: day(1999, 3, 31)},
		{
			MediaID: show.ID, MediaTitle: "Breaking Bad", MediaKind: core.MediaKindSeries, TMDBID: show.TMDBID, UnitID: pilot.ID, UnitKind: core.UnitKindEpisode,
			SeasonNumber: 1, EpisodeNumber: 1, Title: "Pilot", Date: day(2008, 1, 20), Monitored: true, Status: core.UnitStatusDownloaded,
		},
	}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("Calendar() = %+v, %v\nwant %+v", got, err, want)
	}

	// Both ends are included; outside them there is nothing.
	if one, err := s.Calendar(ctx, day(2008, 1, 20), day(2008, 1, 20), 100); err != nil || len(one) != 1 {
		t.Errorf("Calendar(the very day) = %+v, %v; want the pilot", one, err)
	}
	if none, err := s.Calendar(ctx, day(2008, 1, 21), day(2020, 1, 1), 100); err != nil || len(none) != 0 {
		t.Errorf("Calendar(afterwards) = %+v, %v; want nothing", none, err)
	}
}
