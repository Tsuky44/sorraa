package app_test

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
	"github.com/Tsuky44/sorraa/internal/store"
)

type browseFixture struct {
	library *app.Library
	db      *store.Store
	// ids by title.
	ids map[string]int64
}

// newBrowse is a library on a real store holding four films, out from 1999
// to 2021 and one to come, and a series of two episodes out of which one
// is held. The films 1 and 2 are held, The Matrix in Remux 2160p.
func newBrowse(t *testing.T) browseFixture {
	t.Helper()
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
	day := func(year int, month time.Month, d int) time.Time {
		return time.Date(year, month, d, 0, 0, 0, 0, time.UTC)
	}
	f := browseFixture{
		library: app.NewLibrary(&fakeMetadata{}, db, fakeFolders{}, db, func() time.Time { return now }),
		db:      db,
		ids:     map[string]int64{},
	}
	add := func(meta core.TitleMetadata) core.Media {
		t.Helper()
		media, err := core.NewMedia(meta, now)
		if err != nil {
			t.Fatal(err)
		}
		created, err := db.CreateMedia(ctx, media)
		if err != nil {
			t.Fatal(err)
		}
		f.ids[meta.Title] = created.ID

		return created
	}
	hold := func(media core.Media, unit core.Unit, quality core.Quality, size int64) {
		t.Helper()
		if _, err := db.SaveMediaFile(ctx, core.MediaFile{
			MediaID: media.ID, UnitID: unit.ID, VersionID: media.Versions[0].ID, RootFolderID: 1,
			Path: media.Title + unit.Title + ".mkv", Size: size, Quality: quality, ImportedAt: now,
		}); err != nil {
			t.Fatal(err)
		}
	}
	movie := func(id int64, title string, release time.Time) core.TitleMetadata {
		return core.TitleMetadata{Kind: core.MediaKindMovie, TMDBID: id, Title: title, ReleaseDate: release}
	}
	matrix := add(movie(603, "The Matrix", day(1999, 3, 31)))
	hold(matrix, matrix.Units[0], core.QualityRemux2160p, 60<<30)
	dune := add(movie(438631, "Dune", day(2021, 9, 15)))
	hold(dune, dune.Units[0], core.QualityWebDL1080p, 8<<30)
	add(movie(1, "Amélie", day(2001, 4, 25)))
	add(movie(2, "Zootopia 3", day(2030, 1, 1)))
	show := add(core.TitleMetadata{
		Kind: core.MediaKindSeries, TMDBID: 1396, Title: "Breaking Bad", ReleaseDate: day(2008, 1, 20),
		Seasons: []core.SeasonMetadata{{Number: 1, Title: "Season 1", Episodes: []core.EpisodeMetadata{
			{Number: 1, Title: "Pilot", ReleaseDate: day(2008, 1, 20)},
			{Number: 2, Title: "Cat's in the Bag...", ReleaseDate: day(2008, 1, 27)},
		}}},
	})
	hold(show, show.Units[1], core.QualityWebDL720p, 1<<30)

	return f
}

func (f browseFixture) titles(items []core.Media) []string {
	out := make([]string, 0, len(items))
	for _, item := range items {
		out = append(out, item.Title)
	}

	return out
}

func TestBrowseKeepsSortsAndPages(t *testing.T) {
	t.Parallel()
	f := newBrowse(t)
	ctx := context.Background()
	query := app.LibraryQuery{
		Criteria: core.LibraryCriteria{Kind: core.MediaKindMovie},
		Sort:     core.LibrarySort{Field: core.LibrarySortYear, Descending: true},
		Limit:    2,
	}

	first, err := f.library.Browse(ctx, query)
	if err != nil {
		t.Fatalf("Browse() error = %v", err)
	}
	if got, want := f.titles(first.Items), []string{"Zootopia 3", "Dune"}; !slices.Equal(got, want) {
		t.Errorf("first page = %v, want %v", got, want)
	}
	if first.Total != 4 || first.NextAfterID != f.ids["Dune"] {
		t.Errorf("total %d, next %d; want 4 and Dune's id", first.Total, first.NextAfterID)
	}
	if len(first.Summaries) != 2 || first.Summaries[1].MediaID != f.ids["Dune"] || first.Summaries[1].SizeOnDisk() != 8<<30 {
		t.Errorf("summaries = %+v, want Dune's beside it, with its size", first.Summaries)
	}
	if first.Items[1].Units[0].Status != core.UnitStatusDownloaded {
		t.Errorf("the media of a page are completed: status %q", first.Items[1].Units[0].Status)
	}

	query.AfterID = first.NextAfterID
	last, err := f.library.Browse(ctx, query)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := f.titles(last.Items), []string{"Amélie", "The Matrix"}; !slices.Equal(got, want) || last.NextAfterID != 0 {
		t.Errorf("last page = %v (next %d), want %v and no next", got, last.NextAfterID, want)
	}
}

func TestBrowseJudgesWhatIsHeld(t *testing.T) {
	t.Parallel()
	f := newBrowse(t)
	ctx := context.Background()
	big := int64(10 << 30)
	tests := []struct {
		name     string
		criteria core.LibraryCriteria
		want     []string
	}{
		{"incomplete", core.LibraryCriteria{States: []core.LibraryState{core.LibraryStateIncomplete}}, []string{"Amélie", "Breaking Bad"}},
		{"complete", core.LibraryCriteria{States: []core.LibraryState{core.LibraryStateComplete}}, []string{"Dune", "The Matrix"}},
		{"to come", core.LibraryCriteria{States: []core.LibraryState{core.LibraryStateUpcoming}}, []string{"Zootopia 3"}},
		{"below the cutoff of the default profile, or outside it", core.LibraryCriteria{States: []core.LibraryState{core.LibraryStateCutoffUnmet}}, []string{"Breaking Bad", "Dune", "The Matrix"}},
		{"held in 2160p remux", core.LibraryCriteria{Qualities: []core.Quality{core.QualityRemux2160p}}, []string{"The Matrix"}},
		{"larger than 10 GiB", core.LibraryCriteria{SizeMin: &big}, []string{"The Matrix"}},
		{"released from 2000 to 2010", core.LibraryCriteria{YearFrom: 2000, YearTo: 2010}, []string{"Amélie", "Breaking Bad"}},
		{"title with an accent", core.LibraryCriteria{Search: "AMÉ"}, []string{"Amélie"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			page, err := f.library.Browse(ctx, app.LibraryQuery{Criteria: tt.criteria, Sort: core.LibrarySort{Field: core.LibrarySortTitle}})
			if err != nil {
				t.Fatal(err)
			}
			if got := f.titles(page.Items); !slices.Equal(got, tt.want) || page.Total != len(tt.want) {
				t.Errorf("Browse() = %v (total %d), want %v", got, page.Total, tt.want)
			}
		})
	}
}

func TestBrowseCursorOfARemovedMedia(t *testing.T) {
	t.Parallel()
	f := newBrowse(t)
	ctx := context.Background()
	gone := f.ids["Dune"]
	if err := f.db.DeleteMedia(ctx, gone); err != nil {
		t.Fatal(err)
	}

	// In the order of addition the page goes on after where it was.
	page, err := f.library.Browse(ctx, app.LibraryQuery{AfterID: gone})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := f.titles(page.Items), []string{"Amélie", "Zootopia 3", "Breaking Bad"}; !slices.Equal(got, want) {
		t.Errorf("after a removed media = %v, want %v", got, want)
	}
	// Sorted otherwise, its place is lost.
	if _, err := f.library.Browse(ctx, app.LibraryQuery{AfterID: gone, Sort: core.LibrarySort{Field: core.LibrarySortTitle}}); !errors.Is(err, core.ErrInvalid) {
		t.Errorf("sorted after a removed media: error = %v, want ErrInvalid", err)
	}
}

func TestBrowseRefusesWhatItCannotDo(t *testing.T) {
	t.Parallel()
	f := newBrowse(t)
	ctx := context.Background()
	for name, query := range map[string]app.LibraryQuery{
		"unknown state": {Criteria: core.LibraryCriteria{States: []core.LibraryState{"lost"}}},
		"unknown sort":  {Sort: core.LibrarySort{Field: "rating"}},
		"limit too big": {Limit: app.MaxPageSize + 1},
		"negative id":   {AfterID: -1},
	} {
		if _, err := f.library.Browse(ctx, query); !errors.Is(err, core.ErrInvalid) {
			t.Errorf("%s: error = %v, want ErrInvalid", name, err)
		}
	}
}

func TestLibraryFiltersCheckWhatTheySave(t *testing.T) {
	t.Parallel()
	f := newBrowse(t)
	ctx := context.Background()
	filters := app.NewLibraryFilters(f.db)

	saved, err := filters.Add(ctx, " Films 4K ", core.LibraryCriteria{Kind: core.MediaKindMovie, Qualities: []core.Quality{core.QualityRemux2160p}})
	if err != nil || saved.Name != "Films 4K" {
		t.Fatalf("Add() = %+v, %v", saved, err)
	}
	if _, err := filters.Add(ctx, "Broken", core.LibraryCriteria{Kind: "book"}); !errors.Is(err, core.ErrInvalid) {
		t.Errorf("Add(invalid criteria) error = %v, want ErrInvalid", err)
	}
	if _, err := filters.Replace(ctx, saved.ID, "Films 4K", core.LibraryCriteria{YearFrom: 1}); !errors.Is(err, core.ErrInvalid) {
		t.Errorf("Replace(invalid criteria) error = %v, want ErrInvalid", err)
	}
	if _, err := filters.Replace(ctx, 999, "Ghost", core.LibraryCriteria{}); !errors.Is(err, core.ErrLibraryFilterNotFound) {
		t.Errorf("Replace(unknown) error = %v, want ErrLibraryFilterNotFound", err)
	}
	listed, err := filters.List(ctx)
	if err != nil || len(listed) != 1 || listed[0].Criteria.Qualities[0] != core.QualityRemux2160p {
		t.Errorf("List() = %+v, %v", listed, err)
	}
	if err := filters.Remove(ctx, saved.ID); err != nil {
		t.Fatal(err)
	}
}

// countingStore counts how many times the library summarises the whole
// store, and how many times only what changed in it.
type countingStore struct {
	*store.Store

	reads   int
	changes int
}

func (c *countingStore) MediaSummaries(ctx context.Context, at time.Time) ([]core.MediaSummary, error) {
	c.reads++

	return c.Store.MediaSummaries(ctx, at)
}

func (c *countingStore) MediaSummariesSince(ctx context.Context, at time.Time, revision int64) (core.LibraryChanges, error) {
	c.changes++

	return c.Store.MediaSummariesSince(ctx, at, revision)
}

func TestItemsAreReadFromMemoryUntilTheLibraryChanges(t *testing.T) {
	t.Parallel()
	f := newBrowse(t)
	ctx := context.Background()
	counted := &countingStore{Store: f.db}
	clock := now
	library := app.NewLibrary(&fakeMetadata{}, counted, fakeFolders{}, f.db, func() time.Time { return clock })
	byTitle := app.LibraryQuery{Sort: core.LibrarySort{Field: core.LibrarySortTitle}}
	items := func(query app.LibraryQuery) app.ItemPage {
		t.Helper()
		page, err := library.Items(ctx, query)
		if err != nil {
			t.Fatalf("Items() error = %v", err)
		}

		return page
	}
	find := func(page app.ItemPage, title string) core.MediaSummary {
		t.Helper()
		for _, item := range page.Items {
			if item.Title == title {
				return item
			}
		}
		t.Fatalf("no %s in %+v", title, page.Items)

		return core.MediaSummary{}
	}

	first := items(byTitle)
	if first.Total != 5 || len(first.Items) != 5 || first.Items[0].Title != "Amélie" {
		t.Fatalf("Items() = %+v, want the five media by title", first)
	}
	if dune := find(first, "Dune"); dune.SizeOnDisk() != 8<<30 || dune.Versions[0].EffectiveQualityProfileID == 0 {
		t.Errorf("Dune = %+v, want its size and the profile of its version", dune)
	}
	items(app.LibraryQuery{Criteria: core.LibraryCriteria{Kind: core.MediaKindSeries}})
	if counted.reads != 1 {
		t.Errorf("two pages, nothing changed: the library was summarised %d times, want 1", counted.reads)
	}

	// A change of a media has that media read again, not the library.
	if err := f.db.SetMediaMonitored(ctx, f.ids["Dune"], false); err != nil {
		t.Fatal(err)
	}
	if dune := find(items(byTitle), "Dune"); dune.Monitored || counted.reads != 1 || counted.changes != 1 {
		t.Errorf("after a change: Dune monitored = %t, summarised %d times whole and %d in part; want false, 1 and 1",
			dune.Monitored, counted.reads, counted.changes)
	}
	if dune := find(items(byTitle), "Dune"); dune.SizeOnDisk() != 8<<30 || dune.Versions[0].EffectiveQualityProfileID == 0 {
		t.Errorf("Dune read again = %+v, want its size and the profile of its version", dune)
	}

	// Requests arriving together after a change share one read.
	if err := f.db.SetMediaMonitored(ctx, f.ids["Dune"], true); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			if _, err := library.Items(ctx, byTitle); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if counted.reads != 1 || counted.changes != 2 {
		t.Errorf("eight requests after a change: summarised %d times whole and %d in part, want 1 and 2", counted.reads, counted.changes)
	}

	// A media removed leaves the listing; one added comes into it.
	if err := f.db.DeleteMedia(ctx, f.ids["Amélie"]); err != nil {
		t.Fatal(err)
	}
	added, err := core.NewMedia(core.TitleMetadata{Kind: core.MediaKindMovie, TMDBID: 27205, Title: "Inception", ReleaseDate: time.Date(2010, 7, 16, 0, 0, 0, 0, time.UTC)}, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.CreateMedia(ctx, added); err != nil {
		t.Fatal(err)
	}
	if page := items(byTitle); page.Total != 5 || page.Items[0].Title != "Breaking Bad" || find(page, "Inception").Released != 1 || counted.reads != 1 {
		t.Errorf("after a removal and an addition: %+v, summarised whole %d times; want five media without Amélie, Inception out, 1", page, counted.reads)
	}

	// A change of the quality profiles weighs every media again.
	if _, err := f.db.CreateQualityProfile(ctx, core.QualityProfile{
		Name: "Mine", Qualities: []core.Quality{core.QualityWebDL1080p}, Cutoff: core.QualityWebDL1080p,
	}); err != nil {
		t.Fatal(err)
	}
	items(byTitle)
	if counted.reads != 2 {
		t.Errorf("after a new profile: summarised whole %d times, want 2", counted.reads)
	}

	// Nothing written, but a day went by: what is out is counted again.
	if zootopia := find(items(byTitle), "Zootopia 3"); zootopia.Released != 0 {
		t.Fatalf("Zootopia 3 released = %d before its date", zootopia.Released)
	}
	clock = time.Date(2030, 1, 2, 9, 0, 0, 0, time.UTC)
	if zootopia := find(items(byTitle), "Zootopia 3"); zootopia.Released != 1 || counted.reads != 3 {
		t.Errorf("the day after its release: released = %d, summarised %d times; want 1 and 3", zootopia.Released, counted.reads)
	}
}

func TestItemsPagesOfUpToFiveHundred(t *testing.T) {
	t.Parallel()
	f := newBrowse(t)
	ctx := context.Background()

	page, err := f.library.Items(ctx, app.LibraryQuery{Sort: core.LibrarySort{Field: core.LibrarySortTitle}, Limit: 2})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 2 || page.Total != 5 || page.NextAfterID != page.Items[1].MediaID {
		t.Errorf("Items(limit 2) = %+v, want two of five and a cursor", page)
	}
	if _, err := f.library.Items(ctx, app.LibraryQuery{Limit: app.MaxItemPageSize}); err != nil {
		t.Errorf("Items(limit %d) error = %v", app.MaxItemPageSize, err)
	}
	if _, err := f.library.Items(ctx, app.LibraryQuery{Limit: app.MaxItemPageSize + 1}); !errors.Is(err, core.ErrInvalid) {
		t.Errorf("Items(limit %d) error = %v, want ErrInvalid", app.MaxItemPageSize+1, err)
	}
}
