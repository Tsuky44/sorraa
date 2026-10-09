package core_test

import (
	"errors"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
)

func TestNewMovie(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 10, 9, 12, 0, 0, 0, time.FixedZone("CEST", 2*60*60))
	release := time.Date(1999, 3, 31, 0, 0, 0, 0, time.UTC)

	tests := []struct {
		name    string
		meta    core.MovieMetadata
		want    core.Media
		wantErr error
	}{
		{
			name: "a film becomes one monitored movie unit in the default version",
			meta: core.MovieMetadata{TMDBID: 603, Title: " The Matrix ", OriginalTitle: "The Matrix", ReleaseDate: release},
			want: core.Media{
				Kind: core.MediaKindMovie, Title: "The Matrix", OriginalTitle: "The Matrix", Year: 1999,
				TMDBID: 603, Monitored: true, AddedAt: now.UTC(),
				Units:    []core.Unit{{Kind: core.UnitKindMovie, Title: "The Matrix", ReleaseDate: release, Monitored: true}},
				Versions: []core.Version{{Name: core.DefaultVersionName}},
			},
		},
		{
			name: "an unknown release date leaves the year at zero",
			meta: core.MovieMetadata{TMDBID: 1, Title: "Untitled"},
			want: core.Media{
				Kind: core.MediaKindMovie, Title: "Untitled", TMDBID: 1, Monitored: true, AddedAt: now.UTC(),
				Units:    []core.Unit{{Kind: core.UnitKindMovie, Title: "Untitled", Monitored: true}},
				Versions: []core.Version{{Name: core.DefaultVersionName}},
			},
		},
		{name: "a film without a title is refused", meta: core.MovieMetadata{TMDBID: 603, Title: "  "}, wantErr: core.ErrInvalid},
		{name: "a film without a TMDb id is refused", meta: core.MovieMetadata{Title: "The Matrix"}, wantErr: core.ErrInvalid},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := core.NewMovie(tt.meta, now)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("NewMovie() error = %v, want %v", err, tt.wantErr)
			}
			if tt.wantErr != nil {
				return
			}
			if !equalMedia(got, tt.want) {
				t.Errorf("NewMovie() =\n%+v\nwant\n%+v", got, tt.want)
			}
		})
	}
}

func equalMedia(a, b core.Media) bool {
	if len(a.Units) != len(b.Units) || len(a.Versions) != len(b.Versions) {
		return false
	}
	for i := range a.Units {
		if a.Units[i] != b.Units[i] {
			return false
		}
	}
	for i := range a.Versions {
		if a.Versions[i] != b.Versions[i] {
			return false
		}
	}
	a.Units, b.Units, a.Versions, b.Versions = nil, nil, nil, nil

	return a.ID == b.ID && a.Kind == b.Kind && a.Title == b.Title && a.OriginalTitle == b.OriginalTitle &&
		a.Year == b.Year && a.Overview == b.Overview && a.PosterPath == b.PosterPath && a.TMDBID == b.TMDBID &&
		a.Monitored == b.Monitored && a.AddedAt.Equal(b.AddedAt)
}
