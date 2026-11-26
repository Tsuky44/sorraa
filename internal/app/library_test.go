package app_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
)

var now = time.Date(2026, 10, 9, 10, 0, 0, 0, time.UTC)

type titleKey struct {
	kind core.MediaKind
	id   int64
}

type fakeMetadata struct {
	titles map[titleKey]core.TitleMetadata
	err    error
}

func (f fakeMetadata) Title(_ context.Context, kind core.MediaKind, tmdbID int64) (core.TitleMetadata, error) {
	if f.err != nil {
		return core.TitleMetadata{}, f.err
	}
	meta, ok := f.titles[titleKey{kind, tmdbID}]
	if !ok {
		return core.TitleMetadata{}, core.ErrTitleNotFound
	}

	return meta, nil
}

func (f fakeMetadata) Resolve(_ context.Context, kind core.MediaKind, ref core.TitleRef) (int64, error) {
	if f.err != nil {
		return 0, f.err
	}
	if ref.TMDBID != 0 {
		return ref.TMDBID, nil
	}
	for key, meta := range f.titles {
		if key.kind == kind && (ref.TVDBID != 0 && meta.TVDBID == ref.TVDBID || ref.IMDBID != "" && meta.IMDBID == ref.IMDBID) {
			return key.id, nil
		}
	}

	return 0, core.ErrTitleNotFound
}

func (f fakeMetadata) Lookup(ctx context.Context, kind core.MediaKind, ref core.TitleRef) (core.TitleMetadata, error) {
	id, err := f.Resolve(ctx, kind, ref)
	if err != nil {
		return core.TitleMetadata{}, err
	}
	meta, err := f.Title(ctx, kind, id)
	meta.Seasons = nil

	return meta, err
}

func (f fakeMetadata) Search(_ context.Context, kind core.MediaKind, query string) ([]core.TitleMetadata, error) {
	if f.err != nil {
		return nil, f.err
	}
	found := []core.TitleMetadata{}
	for _, id := range []int64{603, 604, 605} {
		if meta, ok := f.titles[titleKey{kind, id}]; ok && strings.Contains(strings.ToLower(meta.Title), strings.ToLower(query)) {
			found = append(found, meta)
		}
	}

	return found, nil
}

// fakeStore keeps media in memory, in insertion order, ids from 1.
type fakeStore struct {
	media []core.Media
	// revision moves at every read: the fake never lets the library keep
	// its summaries.
	revision int64
}

func (f *fakeStore) LibraryRevision(context.Context) (int64, error) {
	f.revision++

	return f.revision, nil
}

// MediaSummariesSince says every media changed: the fake is summarised
// whole at every listing.
func (f *fakeStore) MediaSummariesSince(context.Context, time.Time, int64) (core.LibraryChanges, error) {
	return core.LibraryChanges{All: true}, nil
}

func (f *fakeStore) CreateMedia(_ context.Context, media core.Media) (core.Media, error) {
	for _, existing := range f.media {
		if existing.Kind == media.Kind && existing.TMDBID == media.TMDBID {
			return core.Media{}, core.ErrMediaExists
		}
	}
	media.ID = int64(len(f.media) + 1)
	media.Units = slices.Clone(media.Units)
	for i := range media.Units {
		media.Units[i].ID = media.ID*100 + int64(i)
	}
	f.media = append(f.media, media)

	return media, nil
}

func (f *fakeStore) Media(_ context.Context, id int64) (core.Media, error) {
	for _, media := range f.media {
		if media.ID == id {
			return media, nil
		}
	}

	return core.Media{}, core.ErrMediaNotFound
}

func (f *fakeStore) ListMedia(_ context.Context, kind core.MediaKind, _ string, afterID int64, limit int) ([]core.Media, error) {
	var page []core.Media
	for _, media := range f.media {
		if media.ID > afterID && len(page) < limit && (kind == "" || media.Kind == kind) {
			page = append(page, media)
		}
	}

	return page, nil
}

// MediaSummaries summarises what the fake keeps of each media: its own
// fields and versions, nothing held.
func (f *fakeStore) MediaSummaries(context.Context, time.Time) ([]core.MediaSummary, error) {
	summaries := make([]core.MediaSummary, 0, len(f.media))
	for _, media := range f.media {
		summary := core.MediaSummary{
			MediaID: media.ID, Kind: media.Kind, Title: media.Title, OriginalTitle: media.OriginalTitle, Year: media.Year,
			Monitored: media.Monitored, AddedAt: media.AddedAt, TMDBID: media.TMDBID, TVDBID: media.TVDBID, IMDBID: media.IMDBID,
		}
		for _, version := range media.Versions {
			summary.Versions = append(summary.Versions, core.VersionSummary{
				ID: version.ID, RootFolderID: version.RootFolderID, QualityProfileID: version.QualityProfileID,
			})
		}
		summaries = append(summaries, summary)
	}

	return summaries, nil
}

func (f *fakeStore) MediaIDByRef(_ context.Context, kind core.MediaKind, ref core.TitleRef) (int64, error) {
	for _, media := range f.media {
		if media.Kind == kind && (ref.TMDBID != 0 && media.TMDBID == ref.TMDBID || ref.TVDBID != 0 && media.TVDBID == ref.TVDBID ||
			ref.IMDBID != "" && media.IMDBID == ref.IMDBID) {
			return media.ID, nil
		}
	}

	return 0, nil
}

func (f *fakeStore) SetMediaMonitored(_ context.Context, mediaID int64, monitored bool) error {
	for i := range f.media {
		if f.media[i].ID == mediaID {
			f.media[i].Monitored = monitored

			return nil
		}
	}

	return core.ErrMediaNotFound
}

func (f *fakeStore) SetUnitsMonitored(_ context.Context, mediaID int64, unitIDs []int64, monitored bool) error {
	for i := range f.media {
		if f.media[i].ID != mediaID {
			continue
		}
		for j := range f.media[i].Units {
			if slices.Contains(unitIDs, f.media[i].Units[j].ID) {
				f.media[i].Units[j].Monitored = monitored
			}
		}

		return nil
	}

	return core.ErrMediaNotFound
}

func (f *fakeStore) SetVersionRootFolder(_ context.Context, mediaID, versionID, rootFolderID int64) error {
	for i := range f.media {
		if f.media[i].ID != mediaID {
			continue
		}
		for j := range f.media[i].Versions {
			if f.media[i].Versions[j].ID == versionID {
				f.media[i].Versions[j].RootFolderID = rootFolderID
			}
		}

		return nil
	}

	return core.ErrMediaNotFound
}

func (f *fakeStore) SetVersionQualityProfile(_ context.Context, mediaID, versionID, profileID int64) error {
	for i := range f.media {
		if f.media[i].ID != mediaID {
			continue
		}
		for j := range f.media[i].Versions {
			if f.media[i].Versions[j].ID == versionID {
				f.media[i].Versions[j].QualityProfileID = profileID
			}
		}

		return nil
	}

	return core.ErrMediaNotFound
}

// fakeProfiles knows one profile, 5, the default of films.
type fakeProfiles struct{}

func (fakeProfiles) QualityProfiles(context.Context) ([]core.QualityProfile, error) {
	return []core.QualityProfile{{ID: 5, Name: "HD", DefaultFor: []core.MediaKind{core.MediaKindMovie}}}, nil
}

// fakeFolders sends films to folder 7 by default and knows no folder 42.
type fakeFolders struct{}

func (fakeFolders) Choose(_ context.Context, kind core.MediaKind, requested int64) (int64, error) {
	switch {
	case requested == 42:
		return 0, core.ErrRootFolderNotFound
	case requested != 0:
		return requested, nil
	case kind == core.MediaKindMovie:
		return 7, nil
	default:
		return 0, nil
	}
}

func newLibrary(metadata fakeMetadata) (*app.Library, *fakeStore) {
	store := &fakeStore{}

	return app.NewLibrary(metadata, store, fakeFolders{}, fakeProfiles{}, func() time.Time { return now }), store
}

var matrix = fakeMetadata{titles: map[titleKey]core.TitleMetadata{
	{core.MediaKindMovie, 603}: {
		Kind: core.MediaKindMovie, TMDBID: 603, Title: "The Matrix", ReleaseDate: time.Date(1999, 3, 31, 0, 0, 0, 0, time.UTC),
	},
	{core.MediaKindMovie, 604}: {Kind: core.MediaKindMovie, TMDBID: 604, Title: "The Matrix Reloaded"},
	{core.MediaKindMovie, 605}: {Kind: core.MediaKindMovie, TMDBID: 605, Title: "The Matrix Revolutions"},
	{core.MediaKindSeries, 603}: {
		Kind: core.MediaKindSeries, TMDBID: 603, Title: "A series sharing a film's id",
		Seasons: []core.SeasonMetadata{{Number: 1, Episodes: []core.EpisodeMetadata{{Number: 1}, {Number: 2}}}},
	},
}}

func TestAddMedia(t *testing.T) {
	t.Parallel()
	library, store := newLibrary(matrix)

	got, err := library.AddMedia(context.Background(), core.MediaKindMovie, 603, 0)
	if err != nil {
		t.Fatalf("AddMedia() error = %v", err)
	}

	if got.ID != 1 || got.Title != "The Matrix" || got.Year != 1999 || !got.AddedAt.Equal(now) {
		t.Errorf("AddMedia() = %+v", got)
	}
	if len(store.media) != 1 {
		t.Errorf("store holds %d media, want 1", len(store.media))
	}
}

func TestAddMediaTakesASeriesWithItsSeasonsAndEpisodes(t *testing.T) {
	t.Parallel()
	library, store := newLibrary(matrix)
	// The film with the same TMDb id does not stand in the way: films and
	// series are numbered apart.
	store.media = []core.Media{{ID: 1, Kind: core.MediaKindMovie, TMDBID: 603}}

	got, err := library.AddMedia(context.Background(), core.MediaKindSeries, 603, 0)
	if err != nil {
		t.Fatalf("AddMedia() error = %v", err)
	}

	if got.Kind != core.MediaKindSeries || len(got.Units) != 3 {
		t.Errorf("AddMedia() = %+v, want a series of one season and two episodes", got)
	}
}

func TestAddMediaKeepsTheTitleUnderARootFolder(t *testing.T) {
	t.Parallel()
	library, _ := newLibrary(matrix)
	ctx := context.Background()

	film, err := library.AddMedia(ctx, core.MediaKindMovie, 603, 0)
	if err != nil || film.Versions[0].RootFolderID != 7 {
		t.Errorf("a film without a folder asked: version %+v, %v; want the default folder 7", film.Versions, err)
	}
	sequel, err := library.AddMedia(ctx, core.MediaKindMovie, 604, 3)
	if err != nil || sequel.Versions[0].RootFolderID != 3 {
		t.Errorf("a film with folder 3 asked: version %+v, %v", sequel.Versions, err)
	}
	show, err := library.AddMedia(ctx, core.MediaKindSeries, 603, 0)
	if err != nil || show.Versions[0].RootFolderID != 0 {
		t.Errorf("a series without default folder: version %+v, %v; want no folder", show.Versions, err)
	}
}

func TestAddMediaErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		metadata fakeMetadata
		kind     core.MediaKind
		id       int64
		folder   int64
		wantErr  error
	}{
		{name: "a root folder that is not declared is refused", metadata: matrix, kind: core.MediaKindMovie, id: 604, folder: 42, wantErr: core.ErrRootFolderNotFound},
		{name: "a film already in the library is refused", metadata: matrix, kind: core.MediaKindMovie, id: 603, wantErr: core.ErrMediaExists},
		{name: "a film the source does not know is not found", metadata: matrix, kind: core.MediaKindMovie, id: 999, wantErr: core.ErrTitleNotFound},
		{name: "a series the source does not know is not found", metadata: matrix, kind: core.MediaKindSeries, id: 604, wantErr: core.ErrTitleNotFound},
		{name: "a non-positive id is invalid", metadata: matrix, kind: core.MediaKindMovie, id: 0, wantErr: core.ErrInvalid},
		{name: "an unknown kind is invalid", metadata: matrix, kind: "book", id: 603, wantErr: core.ErrInvalid},
		{
			name:     "an unavailable source is reported as such",
			metadata: fakeMetadata{err: core.ErrMetadataUnavailable},
			kind:     core.MediaKindMovie,
			id:       604,
			wantErr:  core.ErrMetadataUnavailable,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			library, store := newLibrary(tt.metadata)
			store.media = []core.Media{{ID: 1, Kind: core.MediaKindMovie, TMDBID: 603}}

			_, err := library.AddMedia(context.Background(), tt.kind, tt.id, tt.folder)
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("AddMedia() error = %v, want %v", err, tt.wantErr)
			}
			if len(store.media) != 1 {
				t.Errorf("store holds %d media after a refused add, want 1", len(store.media))
			}
		})
	}
}

func TestSearchTitles(t *testing.T) {
	t.Parallel()
	library, _ := newLibrary(matrix)

	got, err := library.SearchTitles(context.Background(), core.MediaKindMovie, "  matrix re ")
	if err != nil {
		t.Fatalf("SearchTitles() error = %v", err)
	}
	if len(got) != 2 || got[0].TMDBID != 604 || got[1].TMDBID != 605 {
		t.Errorf("SearchTitles() = %+v, want the two sequels, the query trimmed", got)
	}
}

func TestSearchTitlesErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		metadata fakeMetadata
		kind     core.MediaKind
		query    string
		wantErr  error
	}{
		{name: "an empty query is invalid", metadata: matrix, kind: core.MediaKindMovie, query: "   ", wantErr: core.ErrInvalid},
		{name: "an oversized query is invalid", metadata: matrix, kind: core.MediaKindMovie, query: strings.Repeat("é", app.MaxSearchQueryLength+1), wantErr: core.ErrInvalid},
		{name: "an unknown kind is invalid", metadata: matrix, kind: "book", query: "dune", wantErr: core.ErrInvalid},
		{
			name:     "an unavailable source is reported as such",
			metadata: fakeMetadata{err: core.ErrMetadataUnavailable},
			kind:     core.MediaKindMovie,
			query:    "matrix",
			wantErr:  core.ErrMetadataUnavailable,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			library, _ := newLibrary(tt.metadata)

			_, err := library.SearchTitles(context.Background(), tt.kind, tt.query)
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("SearchTitles() error = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

func TestMonitoring(t *testing.T) {
	t.Parallel()
	library, _ := newLibrary(matrix)
	ctx := context.Background()
	show, err := library.AddMedia(ctx, core.MediaKindSeries, 603, 0)
	if err != nil {
		t.Fatal(err)
	}
	season, episode := show.Units[0], show.Units[2]

	got, err := library.SetUnitMonitored(ctx, show.ID, season.ID, false)
	if err != nil {
		t.Fatalf("SetUnitMonitored(season) error = %v", err)
	}
	for _, unit := range got.Units {
		if unit.Monitored {
			t.Errorf("unit %d is still monitored after its season was dropped", unit.ID)
		}
	}

	got, err = library.SetUnitMonitored(ctx, show.ID, episode.ID, true)
	if err != nil {
		t.Fatalf("SetUnitMonitored(episode) error = %v", err)
	}
	if !got.Units[2].Monitored || got.Units[0].Monitored || got.Units[1].Monitored {
		t.Errorf("monitoring one episode changed more than it: %+v", got.Units)
	}

	got, err = library.SetMediaMonitored(ctx, show.ID, false)
	if err != nil || got.Monitored || !got.Units[2].Monitored {
		t.Errorf("SetMediaMonitored() = %+v, %v; want the media dropped, its units untouched", got, err)
	}

	if _, err := library.SetUnitMonitored(ctx, show.ID, 9999, true); !errors.Is(err, core.ErrUnitNotFound) {
		t.Errorf("SetUnitMonitored(unknown unit) error = %v, want %v", err, core.ErrUnitNotFound)
	}
	if _, err := library.SetMediaMonitored(ctx, 42, true); !errors.Is(err, core.ErrMediaNotFound) {
		t.Errorf("SetMediaMonitored(unknown media) error = %v, want %v", err, core.ErrMediaNotFound)
	}
}

func TestMediaCarriesTheStatusOfItsUnits(t *testing.T) {
	t.Parallel()
	library, _ := newLibrary(matrix)
	ctx := context.Background()

	added, err := library.AddMedia(ctx, core.MediaKindMovie, 603, 0)
	if err != nil {
		t.Fatal(err)
	}
	read, err := library.Media(ctx, added.ID)
	if err != nil {
		t.Fatal(err)
	}
	page, err := library.ListMedia(ctx, "", "", 0, 0)
	if err != nil {
		t.Fatal(err)
	}

	// Released in 1999 and not in the library yet: missing, wherever it is read.
	for name, media := range map[string]core.Media{"added": added, "read": read, "listed": page.Items[0]} {
		if got := media.Units[0].Status; got != core.UnitStatusMissing {
			t.Errorf("%s film status = %q, want %q", name, got, core.UnitStatusMissing)
		}
	}
}

func TestListMediaPaginates(t *testing.T) {
	t.Parallel()
	library, _ := newLibrary(matrix)
	for _, id := range []int64{603, 604, 605} {
		if _, err := library.AddMedia(context.Background(), core.MediaKindMovie, id, 0); err != nil {
			t.Fatal(err)
		}
	}

	first, err := library.ListMedia(context.Background(), "", "", 0, 2)
	if err != nil {
		t.Fatalf("ListMedia() error = %v", err)
	}
	if len(first.Items) != 2 || first.NextAfterID != 2 {
		t.Fatalf("first page = %d items, next %d; want 2 items, next 2", len(first.Items), first.NextAfterID)
	}

	last, err := library.ListMedia(context.Background(), "", "", first.NextAfterID, 2)
	if err != nil {
		t.Fatalf("ListMedia() error = %v", err)
	}
	if len(last.Items) != 1 || last.Items[0].TMDBID != 605 || last.NextAfterID != 0 {
		t.Errorf("last page = %+v, want the third film and no cursor", last)
	}
}

func TestListMediaFiltersByKind(t *testing.T) {
	t.Parallel()
	library, _ := newLibrary(matrix)
	ctx := context.Background()
	for _, kind := range []core.MediaKind{core.MediaKindMovie, core.MediaKindSeries} {
		if _, err := library.AddMedia(ctx, kind, 603, 0); err != nil {
			t.Fatal(err)
		}
	}

	page, err := library.ListMedia(ctx, core.MediaKindSeries, "", 0, 0)
	if err != nil {
		t.Fatalf("ListMedia() error = %v", err)
	}
	if len(page.Items) != 1 || page.Items[0].Kind != core.MediaKindSeries {
		t.Errorf("ListMedia(series) = %+v, want the series only", page.Items)
	}

	if _, err := library.ListMedia(ctx, "book", "", 0, 0); !errors.Is(err, core.ErrInvalid) {
		t.Errorf("ListMedia(unknown kind) error = %v, want %v", err, core.ErrInvalid)
	}
}

func TestListMediaRejectsAnUnboundedPage(t *testing.T) {
	t.Parallel()
	library, _ := newLibrary(matrix)

	for _, limit := range []int{-1, app.MaxPageSize + 1} {
		if _, err := library.ListMedia(context.Background(), "", "", 0, limit); !errors.Is(err, core.ErrInvalid) {
			t.Errorf("ListMedia(limit %d) error = %v, want %v", limit, err, core.ErrInvalid)
		}
	}
}

func (f *fakeStore) AddAlias(_ context.Context, mediaID int64, title string) error {
	for i := range f.media {
		if f.media[i].ID == mediaID {
			f.media[i].Aliases = append(f.media[i].Aliases, title)

			return nil
		}
	}

	return core.ErrMediaNotFound
}

func (f *fakeStore) RemoveAlias(_ context.Context, mediaID int64, title string) (bool, error) {
	for i := range f.media {
		if f.media[i].ID != mediaID {
			continue
		}
		before := len(f.media[i].Aliases)
		f.media[i].Aliases = slices.DeleteFunc(f.media[i].Aliases, func(alias string) bool { return alias == title })

		return len(f.media[i].Aliases) < before, nil
	}

	return false, core.ErrMediaNotFound
}

func (f *fakeStore) SetEpisodeOrder(_ context.Context, mediaID int64, groupID string) error {
	for i := range f.media {
		if f.media[i].ID != mediaID {
			continue
		}
		if groupID != "" && !slices.ContainsFunc(f.media[i].EpisodeGroups, func(g core.EpisodeGroup) bool { return g.ID == groupID }) {
			return core.ErrInvalid
		}
		f.media[i].EpisodeGroupID = groupID

		return nil
	}

	return core.ErrMediaNotFound
}

func TestLibraryAliasesAndEpisodeOrder(t *testing.T) {
	t.Parallel()

	store := &fakeStore{media: []core.Media{{ID: 1, Kind: core.MediaKindSeries, Title: "Attack on Titan", EpisodeGroups: []core.EpisodeGroup{{ID: "prod"}}}}}
	library := app.NewLibrary(&fakeMetadata{}, store, fakeFolders{}, fakeProfiles{}, func() time.Time { return now })
	ctx := context.Background()

	media, err := library.AddAlias(ctx, 1, "  Shingeki   no Kyojin ")
	if err != nil || !slices.Equal(media.Aliases, []string{"Shingeki no Kyojin"}) {
		t.Fatalf("AddAlias() = %v, %v", media.Aliases, err)
	}
	if _, err := library.AddAlias(ctx, 1, "   "); !errors.Is(err, core.ErrInvalid) {
		t.Errorf("AddAlias(blank) error = %v, want ErrInvalid", err)
	}
	if _, err := library.RemoveAlias(ctx, 1, "Unknown"); !errors.Is(err, core.ErrInvalid) {
		t.Errorf("RemoveAlias(unknown) error = %v, want ErrInvalid", err)
	}
	if media, err = library.RemoveAlias(ctx, 1, "Shingeki no Kyojin"); err != nil || len(media.Aliases) != 0 {
		t.Errorf("RemoveAlias() = %v, %v", media.Aliases, err)
	}

	if media, err = library.SetEpisodeOrder(ctx, 1, "prod"); err != nil || media.EpisodeGroupID != "prod" {
		t.Errorf("SetEpisodeOrder() = %q, %v", media.EpisodeGroupID, err)
	}
	if _, err := library.SetEpisodeOrder(ctx, 1, "nope"); !errors.Is(err, core.ErrInvalid) {
		t.Errorf("SetEpisodeOrder(nope) error = %v, want ErrInvalid", err)
	}
}
