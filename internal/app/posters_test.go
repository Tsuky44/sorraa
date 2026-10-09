package app_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"testing"

	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
)

// fakePosterSource serves the posters it holds and counts how often it is
// asked.
type fakePosterSource struct {
	posters map[string][]byte
	err     error
	calls   int
}

func (f *fakePosterSource) Poster(_ context.Context, file string) ([]byte, error) {
	f.calls++
	if f.err != nil {
		return nil, f.err
	}
	data, ok := f.posters[file]
	if !ok {
		return nil, core.ErrPosterNotFound
	}

	return data, nil
}

type fakeCache struct {
	files    map[string][]byte
	writeErr error
}

func (f *fakeCache) Read(name string) ([]byte, error) {
	data, ok := f.files[name]
	if !ok {
		return nil, fmt.Errorf("read %s: %w", name, fs.ErrNotExist)
	}

	return data, nil
}

func (f *fakeCache) Write(name string, data []byte) error {
	if f.writeErr != nil {
		return f.writeErr
	}
	f.files[name] = data

	return nil
}

func newPosters(source *fakePosterSource, cache *fakeCache) *app.Posters {
	return app.NewPosters(source, cache, slog.New(slog.NewTextHandler(io.Discard, nil)))
}

func TestPosterIsFetchedOnceThenServedFromTheCache(t *testing.T) {
	t.Parallel()
	source := &fakePosterSource{posters: map[string][]byte{"poster603.jpg": []byte("jpeg bytes")}}
	cache := &fakeCache{files: map[string][]byte{}}
	posters := newPosters(source, cache)

	for range 2 {
		got, err := posters.Poster(context.Background(), "poster603.jpg")
		if err != nil {
			t.Fatalf("Poster() error = %v", err)
		}
		if string(got.Data) != "jpeg bytes" || got.ContentType != "image/jpeg" {
			t.Errorf("Poster() = %q (%s)", got.Data, got.ContentType)
		}
	}
	if source.calls != 1 {
		t.Errorf("the source was asked %d times, want once", source.calls)
	}

	// What is cached outlives the source.
	source.err = core.ErrMetadataUnavailable
	if _, err := posters.Poster(context.Background(), "poster603.jpg"); err != nil {
		t.Errorf("Poster() of a cached poster with the source down: error = %v", err)
	}
}

func TestPosterIsServedEvenWhenItCannotBeCached(t *testing.T) {
	t.Parallel()
	source := &fakePosterSource{posters: map[string][]byte{"poster.png": []byte("png bytes")}}
	posters := newPosters(source, &fakeCache{files: map[string][]byte{}, writeErr: errors.New("disk full")})

	got, err := posters.Poster(context.Background(), "poster.png")
	if err != nil || string(got.Data) != "png bytes" || got.ContentType != "image/png" {
		t.Errorf("Poster() = %q (%s), %v; want the poster", got.Data, got.ContentType, err)
	}
}

func TestPosterErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		file    string
		source  *fakePosterSource
		wantErr error
	}{
		{name: "a poster the source does not have", file: "absent.jpg", source: &fakePosterSource{}, wantErr: core.ErrPosterNotFound},
		{name: "a source that cannot answer", file: "poster.jpg", source: &fakePosterSource{err: core.ErrMetadataUnavailable}, wantErr: core.ErrMetadataUnavailable},
		{name: "a name that is a path", file: "../poster.jpg", source: &fakePosterSource{}, wantErr: core.ErrInvalid},
		{name: "a name that is not an image", file: "poster.exe", source: &fakePosterSource{}, wantErr: core.ErrInvalid},
		{name: "a name without extension", file: "poster", source: &fakePosterSource{}, wantErr: core.ErrInvalid},
		{name: "an empty name", file: "", source: &fakePosterSource{}, wantErr: core.ErrInvalid},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			cache := &fakeCache{files: map[string][]byte{}}

			_, err := newPosters(tt.source, cache).Poster(context.Background(), tt.file)
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("Poster() error = %v, want %v", err, tt.wantErr)
			}
			if len(cache.files) != 0 {
				t.Errorf("a failed lookup cached %v", cache.files)
			}
			if errors.Is(tt.wantErr, core.ErrInvalid) && tt.source.calls != 0 {
				t.Errorf("the source was asked for an invalid name")
			}
		})
	}
}
