package tmdb_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/connector/metadata/tmdb"
	"github.com/Tsuky44/sorraa/internal/core"
)

const token = "test-token"

// recorded maps the paths TMDb answers to the file holding the answer.
var recorded = map[string]string{
	"/movie/603":        "testdata/movie_603.json",
	"/tv/1396":          "testdata/tv_1396.json",
	"/tv/1396/season/0": "testdata/tv_1396_season_0.json",
	"/tv/1396/season/1": "testdata/tv_1396_season_1.json",
	"/tv/1396/season/2": "testdata/tv_1396_season_2.json",
	// A series whose second season cannot be read.
	"/tv/77":          "testdata/tv_1396.json",
	"/tv/77/season/0": "testdata/tv_1396_season_0.json",
	"/tv/77/season/1": "testdata/tv_1396_season_1.json",

	"/search/movie?query=the+matrix": "testdata/search_movie_matrix.json",
	"/search/tv?query=breaking":      "testdata/search_tv_breaking.json",
	"/search/tv?query=the+matrix":    "testdata/search_empty.json",
}

// serve answers the recorded paths, 404 for any other title, and 401 to a
// request that does not carry the token.
func serve(t *testing.T) *httptest.Server {
	t.Helper()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		file, known := recorded[r.URL.RequestURI()]
		switch {
		case r.Header.Get("Authorization") != "Bearer "+token:
			w.WriteHeader(http.StatusUnauthorized)
		case strings.Contains(r.URL.RequestURI(), token):
			t.Errorf("request %q carries the token: it must stay out of the URL", r.URL.RequestURI())
		case known:
			body, err := os.ReadFile(file)
			if err != nil {
				t.Error(err)
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(body)
		case r.URL.Path == "/movie/500", r.URL.Path == "/tv/500", r.URL.Path == "/tv/77/season/2", r.URL.RawQuery == "query=broken":
			w.WriteHeader(http.StatusInternalServerError)
		case r.URL.Path == "/movie/7", r.URL.Path == "/tv/7":
			_, _ = w.Write([]byte("<html>not json</html>"))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)

	return srv
}

func date(year int, month time.Month, day int) time.Time {
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}

func TestTitle(t *testing.T) {
	t.Parallel()
	srv := serve(t)

	tests := []struct {
		name string
		kind core.MediaKind
		id   int64
		want core.TitleMetadata
	}{
		{
			name: "a film",
			kind: core.MediaKindMovie,
			id:   603,
			want: core.TitleMetadata{
				Kind:          core.MediaKindMovie,
				TMDBID:        603,
				Title:         "The Matrix",
				OriginalTitle: "The Matrix",
				Overview:      "A hacker learns that the world he lives in is a simulation and joins the people fighting it.",
				PosterPath:    "/poster603.jpg",
				ReleaseDate:   date(1999, 3, 31),
			},
		},
		{
			name: "a series comes with every season and episode, unknown dates left at zero",
			kind: core.MediaKindSeries,
			id:   1396,
			want: core.TitleMetadata{
				Kind:          core.MediaKindSeries,
				TMDBID:        1396,
				Title:         "Breaking Bad",
				OriginalTitle: "Breaking Bad",
				Overview:      "A chemistry teacher diagnosed with cancer starts making methamphetamine to provide for his family.",
				PosterPath:    "/poster1396.jpg",
				ReleaseDate:   date(2008, 1, 20),
				Seasons: []core.SeasonMetadata{
					{Number: 0, Title: "Specials", ReleaseDate: date(2009, 2, 17), Episodes: []core.EpisodeMetadata{
						{Number: 1, Title: "Good Cop / Bad Cop", ReleaseDate: date(2009, 2, 17)},
					}},
					{Number: 1, Title: "Season 1", ReleaseDate: date(2008, 1, 20), Episodes: []core.EpisodeMetadata{
						{Number: 1, Title: "Pilot", ReleaseDate: date(2008, 1, 20)},
						{Number: 2, Title: "Cat's in the Bag...", ReleaseDate: date(2008, 1, 27)},
					}},
					{Number: 2, Title: "Season 2", Episodes: []core.EpisodeMetadata{
						{Number: 1, Title: "Seven Thirty-Seven"},
					}},
				},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := tmdb.New(srv.URL, token, srv.Client()).Title(context.Background(), tt.kind, tt.id)
			if err != nil {
				t.Fatalf("Title() error = %v", err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Title() =\n%+v\nwant\n%+v", got, tt.want)
			}
		})
	}
}

func TestTitleErrors(t *testing.T) {
	t.Parallel()
	srv := serve(t)

	tests := []struct {
		name    string
		token   string
		kind    core.MediaKind
		id      int64
		wantErr error
	}{
		{name: "a film TMDb does not know is a title not found", token: token, kind: core.MediaKindMovie, id: 1, wantErr: core.ErrTitleNotFound},
		{name: "a series TMDb does not know is a title not found", token: token, kind: core.MediaKindSeries, id: 1, wantErr: core.ErrTitleNotFound},
		{name: "a film id is not a series id", token: token, kind: core.MediaKindSeries, id: 603, wantErr: core.ErrTitleNotFound},
		{name: "a rejected token makes the source unavailable", token: "wrong", kind: core.MediaKindMovie, id: 603, wantErr: core.ErrMetadataUnavailable},
		{name: "a missing token makes the source unavailable", token: "", kind: core.MediaKindMovie, id: 603, wantErr: core.ErrMetadataUnavailable},
		{name: "a server error makes the source unavailable", token: token, kind: core.MediaKindMovie, id: 500, wantErr: core.ErrMetadataUnavailable},
		{name: "a server error on a series makes the source unavailable", token: token, kind: core.MediaKindSeries, id: 500, wantErr: core.ErrMetadataUnavailable},
		{name: "an unreadable answer makes the source unavailable", token: token, kind: core.MediaKindMovie, id: 7, wantErr: core.ErrMetadataUnavailable},
		{name: "an unreadable series makes the source unavailable", token: token, kind: core.MediaKindSeries, id: 7, wantErr: core.ErrMetadataUnavailable},
		{name: "a series is not returned without one of its seasons", token: token, kind: core.MediaKindSeries, id: 77, wantErr: core.ErrMetadataUnavailable},
		{name: "an unknown kind is invalid", token: token, kind: "book", id: 603, wantErr: core.ErrInvalid},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, err := tmdb.New(srv.URL, tt.token, srv.Client()).Title(context.Background(), tt.kind, tt.id)
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("Title() error = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

func TestSearch(t *testing.T) {
	t.Parallel()
	srv := serve(t)

	tests := []struct {
		name  string
		kind  core.MediaKind
		query string
		want  []core.TitleMetadata
	}{
		{
			name:  "films, in the order of the source, without their dates when unknown",
			kind:  core.MediaKindMovie,
			query: "the matrix",
			want: []core.TitleMetadata{
				{
					Kind: core.MediaKindMovie, TMDBID: 603, Title: "The Matrix", OriginalTitle: "The Matrix",
					Overview:    "A hacker learns that the world he lives in is a simulation and joins the people fighting it.",
					PosterPath:  "/poster603.jpg",
					ReleaseDate: date(1999, 3, 31),
				},
				{Kind: core.MediaKindMovie, TMDBID: 624860, Title: "The Matrix Resurrections", OriginalTitle: "The Matrix Resurrections"},
			},
		},
		{
			name:  "series",
			kind:  core.MediaKindSeries,
			query: "breaking",
			want: []core.TitleMetadata{{
				Kind: core.MediaKindSeries, TMDBID: 1396, Title: "Breaking Bad", OriginalTitle: "Breaking Bad",
				Overview:    "A chemistry teacher diagnosed with cancer starts making methamphetamine to provide for his family.",
				PosterPath:  "/poster1396.jpg",
				ReleaseDate: date(2008, 1, 20),
			}},
		},
		{name: "a film title is not found among series", kind: core.MediaKindSeries, query: "the matrix", want: []core.TitleMetadata{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := tmdb.New(srv.URL, token, srv.Client()).Search(context.Background(), tt.kind, tt.query)
			if err != nil {
				t.Fatalf("Search() error = %v", err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Search() =\n%+v\nwant\n%+v", got, tt.want)
			}
		})
	}
}

func TestSearchErrors(t *testing.T) {
	t.Parallel()
	srv := serve(t)

	tests := []struct {
		name    string
		token   string
		kind    core.MediaKind
		query   string
		wantErr error
	}{
		{name: "a rejected token makes the source unavailable", token: "wrong", kind: core.MediaKindMovie, query: "the matrix", wantErr: core.ErrMetadataUnavailable},
		{name: "a server error makes the source unavailable", token: token, kind: core.MediaKindMovie, query: "broken", wantErr: core.ErrMetadataUnavailable},
		{name: "an unknown kind is invalid", token: token, kind: "book", query: "dune", wantErr: core.ErrInvalid},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, err := tmdb.New(srv.URL, tt.token, srv.Client()).Search(context.Background(), tt.kind, tt.query)
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("Search() error = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

func TestTitleUnreachableDoesNotLeakTheToken(t *testing.T) {
	t.Parallel()
	srv := serve(t)
	client := tmdb.New(srv.URL, token, srv.Client())
	srv.Close()

	_, err := client.Title(context.Background(), core.MediaKindMovie, 603)
	if !errors.Is(err, core.ErrMetadataUnavailable) {
		t.Fatalf("Title() error = %v, want %v", err, core.ErrMetadataUnavailable)
	}
	if message := err.Error(); strings.Contains(message, token) || strings.Contains(message, srv.URL) {
		t.Errorf("Title() error %q leaks the token or the request URL", message)
	}
}
