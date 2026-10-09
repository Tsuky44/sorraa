package app_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
)

var now = time.Date(2026, 10, 9, 10, 0, 0, 0, time.UTC)

type fakeMetadata struct {
	movies map[int64]core.MovieMetadata
	err    error
}

func (f fakeMetadata) Movie(_ context.Context, tmdbID int64) (core.MovieMetadata, error) {
	if f.err != nil {
		return core.MovieMetadata{}, f.err
	}
	meta, ok := f.movies[tmdbID]
	if !ok {
		return core.MovieMetadata{}, core.ErrTitleNotFound
	}

	return meta, nil
}

// fakeStore keeps media in memory, in insertion order, ids from 1.
type fakeStore struct {
	media []core.Media
}

func (f *fakeStore) CreateMedia(_ context.Context, media core.Media) (core.Media, error) {
	for _, existing := range f.media {
		if existing.Kind == media.Kind && existing.TMDBID == media.TMDBID {
			return core.Media{}, core.ErrMediaExists
		}
	}
	media.ID = int64(len(f.media) + 1)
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

func (f *fakeStore) ListMedia(_ context.Context, afterID int64, limit int) ([]core.Media, error) {
	var page []core.Media
	for _, media := range f.media {
		if media.ID > afterID && len(page) < limit {
			page = append(page, media)
		}
	}

	return page, nil
}

func newLibrary(metadata fakeMetadata) (*app.Library, *fakeStore) {
	store := &fakeStore{}

	return app.NewLibrary(metadata, store, func() time.Time { return now }), store
}

var matrix = fakeMetadata{movies: map[int64]core.MovieMetadata{
	603: {TMDBID: 603, Title: "The Matrix", ReleaseDate: time.Date(1999, 3, 31, 0, 0, 0, 0, time.UTC)},
	604: {TMDBID: 604, Title: "The Matrix Reloaded"},
	605: {TMDBID: 605, Title: "The Matrix Revolutions"},
}}

func TestAddMovie(t *testing.T) {
	t.Parallel()
	library, store := newLibrary(matrix)

	got, err := library.AddMovie(context.Background(), 603)
	if err != nil {
		t.Fatalf("AddMovie() error = %v", err)
	}

	if got.ID != 1 || got.Title != "The Matrix" || got.Year != 1999 || !got.AddedAt.Equal(now) {
		t.Errorf("AddMovie() = %+v", got)
	}
	if len(store.media) != 1 {
		t.Errorf("store holds %d media, want 1", len(store.media))
	}
}

func TestAddMovieErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		metadata fakeMetadata
		id       int64
		wantErr  error
	}{
		{name: "a film already in the library is refused", metadata: matrix, id: 603, wantErr: core.ErrMediaExists},
		{name: "a film the source does not know is not found", metadata: matrix, id: 999, wantErr: core.ErrTitleNotFound},
		{name: "a non-positive id is invalid", metadata: matrix, id: 0, wantErr: core.ErrInvalid},
		{
			name:     "an unavailable source is reported as such",
			metadata: fakeMetadata{err: core.ErrMetadataUnavailable},
			id:       604,
			wantErr:  core.ErrMetadataUnavailable,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			library, store := newLibrary(tt.metadata)
			store.media = []core.Media{{ID: 1, Kind: core.MediaKindMovie, TMDBID: 603}}

			_, err := library.AddMovie(context.Background(), tt.id)
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("AddMovie() error = %v, want %v", err, tt.wantErr)
			}
			if len(store.media) != 1 {
				t.Errorf("store holds %d media after a refused add, want 1", len(store.media))
			}
		})
	}
}

func TestListMediaPaginates(t *testing.T) {
	t.Parallel()
	library, _ := newLibrary(matrix)
	for _, id := range []int64{603, 604, 605} {
		if _, err := library.AddMovie(context.Background(), id); err != nil {
			t.Fatal(err)
		}
	}

	first, err := library.ListMedia(context.Background(), 0, 2)
	if err != nil {
		t.Fatalf("ListMedia() error = %v", err)
	}
	if len(first.Items) != 2 || first.NextAfterID != 2 {
		t.Fatalf("first page = %d items, next %d; want 2 items, next 2", len(first.Items), first.NextAfterID)
	}

	last, err := library.ListMedia(context.Background(), first.NextAfterID, 2)
	if err != nil {
		t.Fatalf("ListMedia() error = %v", err)
	}
	if len(last.Items) != 1 || last.Items[0].TMDBID != 605 || last.NextAfterID != 0 {
		t.Errorf("last page = %+v, want the third film and no cursor", last)
	}
}

func TestListMediaRejectsAnUnboundedPage(t *testing.T) {
	t.Parallel()
	library, _ := newLibrary(matrix)

	for _, limit := range []int{-1, app.MaxPageSize + 1} {
		if _, err := library.ListMedia(context.Background(), 0, limit); !errors.Is(err, core.ErrInvalid) {
			t.Errorf("ListMedia(limit %d) error = %v, want %v", limit, err, core.ErrInvalid)
		}
	}
}
