package tmdb_test

import (
	"bytes"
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

// The two credentials TMDb issues: a read access token, sent in a header,
// and an API key of 32 hexadecimal digits, sent in the query string.
const (
	token  = "test-token"
	apiKey = "0123456789abcdef0123456789abcdef"
)

// recorded maps the paths TMDb answers to the file holding the answer.
var recorded = map[string]string{
	"/movie/603?append_to_response=alternative_titles%2Ctranslations%2Cexternal_ids": "testdata/movie_603.json",
	"/tv/1396?append_to_response=alternative_titles%2Ctranslations%2Cexternal_ids":   "testdata/tv_1396.json",
	"/tv/1396/season/0": "testdata/tv_1396_season_0.json",
	"/tv/1396/season/1": "testdata/tv_1396_season_1.json",
	"/tv/1396/season/2": "testdata/tv_1396_season_2.json",
	// A series whose second season cannot be read.
	"/tv/77?append_to_response=alternative_titles%2Ctranslations%2Cexternal_ids": "testdata/tv_1396.json",
	"/tv/77/season/0": "testdata/tv_1396_season_0.json",
	"/tv/77/season/1": "testdata/tv_1396_season_1.json",

	// A series with other titles and another episode order.
	"/tv/2000?append_to_response=alternative_titles%2Ctranslations%2Cexternal_ids": "testdata/tv_1396.json",
	"/tv/2000/season/0":       "testdata/tv_1396_season_0.json",
	"/tv/2000/season/1":       "testdata/tv_1396_season_1.json",
	"/tv/2000/season/2":       "testdata/tv_1396_season_2.json",
	"/tv/2000/episode_groups": "testdata/tv_2000_episode_groups.json",
	"/tv/episode_group/grp1":  "testdata/episode_group_grp1.json",

	"/find/tt0133093?external_source=imdb_id": "testdata/find_imdb_movie.json",
	"/find/81189?external_source=tvdb_id":     "testdata/find_tvdb_series.json",
	"/find/tt0000001?external_source=imdb_id": "testdata/find_empty.json",

	"/search/movie?query=the+matrix": "testdata/search_movie_matrix.json",
	"/search/tv?query=breaking":      "testdata/search_tv_breaking.json",
	"/search/tv?query=the+matrix":    "testdata/search_empty.json",
}

// authorized tells whether a request carries one of the two credentials the
// way TMDb expects it, and nowhere else.
func authorized(t *testing.T, r *http.Request) bool {
	t.Helper()

	if strings.Contains(r.URL.RequestURI(), token) {
		t.Errorf("request %q carries the token: it must stay out of the URL", r.URL.Path)
	}
	query := r.URL.Query()
	switch {
	case r.Header.Get("Authorization") == "Bearer "+token:
		return !query.Has("api_key")
	case query.Get("api_key") == apiKey:
		return r.Header.Get("Authorization") == ""
	default:
		return false
	}
}

// serve answers the recorded paths, 404 for any other title, and 401 to a
// request that does not carry a credential.
func serve(t *testing.T) *httptest.Server {
	t.Helper()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// What is recorded is the request without its credential.
		query := r.URL.Query()
		query.Del("api_key")
		asked := r.URL.Path
		if len(query) > 0 {
			asked += "?" + query.Encode()
		}
		file, known := recorded[asked]
		switch {
		case strings.HasPrefix(r.URL.Path, "/img/"):
			serveImage(t, w, r)
		case !authorized(t, r):
			w.WriteHeader(http.StatusUnauthorized)
		case known:
			body, err := os.ReadFile(file)
			if err != nil {
				t.Error(err)
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(body)
		case r.URL.Path == "/movie/500", r.URL.Path == "/tv/500", r.URL.Path == "/tv/77/season/2", query.Get("query") == "broken":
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

// newClient returns a client of the recorded API and of its image host,
// both played by srv.
func newClient(srv *httptest.Server, token string) *tmdb.Client {
	return tmdb.New(tmdb.Config{BaseURL: srv.URL, ImageBaseURL: srv.URL + "/img", Token: token}, srv.Client())
}

// jpeg is the start of a JPEG file, enough to be recognised as one.
var jpeg = []byte{0xFF, 0xD8, 0xFF, 0xE0, 0x00, 0x10, 'J', 'F', 'I', 'F', 0x00}

// serveImage plays the image host, which takes no token.
func serveImage(t *testing.T, w http.ResponseWriter, r *http.Request) {
	t.Helper()

	if r.Header.Get("Authorization") != "" {
		t.Errorf("the image request %s carries the token", r.URL.Path)
	}
	switch r.URL.Path {
	case "/img/w342/poster603.jpg":
		w.Header().Set("Content-Type", "image/jpeg")
		_, _ = w.Write(jpeg)
	case "/img/w342/broken.jpg":
		w.WriteHeader(http.StatusInternalServerError)
	case "/img/w342/page.jpg":
		_, _ = w.Write([]byte("<html>not an image</html>"))
	case "/img/w342/huge.jpg":
		_, _ = w.Write(append(jpeg, make([]byte, 9<<20)...))
	default:
		w.WriteHeader(http.StatusNotFound)
	}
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
				OriginalTitle: "The Matrix", OriginalLanguage: "en", RuntimeMinutes: 136,
				AlternativeTitles: []string{"Matrix", "The Matrix (Remastered)", "Matrix"},
				Overview:          "A hacker learns that the world he lives in is a simulation and joins the people fighting it.",
				PosterPath:        "/poster603.jpg",
				IMDBID:            "tt0133093",
				ReleaseDate:       date(1999, 3, 31),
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
				OriginalTitle: "Breaking Bad", OriginalLanguage: "en",
				AlternativeTitles: []string{"Braking Good", "Breaking Bad : Le Chimiste"},
				Overview:          "A chemistry teacher diagnosed with cancer starts making methamphetamine to provide for his family.",
				PosterPath:        "/poster1396.jpg",
				TVDBID:            81189,
				IMDBID:            "tt0903747",
				SeriesStatus:      core.SeriesStatusEnded,
				ReleaseDate:       date(2008, 1, 20),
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

			got, err := newClient(srv, token).Title(context.Background(), tt.kind, tt.id)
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

			_, err := newClient(srv, tt.token).Title(context.Background(), tt.kind, tt.id)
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
					Kind: core.MediaKindMovie, TMDBID: 603, Title: "The Matrix", OriginalTitle: "The Matrix", OriginalLanguage: "en",
					Overview:    "A hacker learns that the world he lives in is a simulation and joins the people fighting it.",
					PosterPath:  "/poster603.jpg",
					ReleaseDate: date(1999, 3, 31),
				},
				{Kind: core.MediaKindMovie, TMDBID: 624860, Title: "The Matrix Resurrections", OriginalTitle: "The Matrix Resurrections", OriginalLanguage: "en"},
			},
		},
		{
			name:  "series",
			kind:  core.MediaKindSeries,
			query: "breaking",
			want: []core.TitleMetadata{{
				Kind: core.MediaKindSeries, TMDBID: 1396, Title: "Breaking Bad", OriginalTitle: "Breaking Bad", OriginalLanguage: "en",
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

			got, err := newClient(srv, token).Search(context.Background(), tt.kind, tt.query)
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

			_, err := newClient(srv, tt.token).Search(context.Background(), tt.kind, tt.query)
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("Search() error = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

func TestPoster(t *testing.T) {
	t.Parallel()
	srv := serve(t)

	got, err := newClient(srv, token).Poster(context.Background(), "poster603.jpg")
	if err != nil {
		t.Fatalf("Poster() error = %v", err)
	}
	if !bytes.Equal(got, jpeg) {
		t.Errorf("Poster() = %d bytes, want the %d of the image", len(got), len(jpeg))
	}
}

func TestPosterErrors(t *testing.T) {
	t.Parallel()
	srv := serve(t)

	tests := []struct {
		name    string
		file    string
		wantErr error
	}{
		{name: "a poster the host does not have", file: "absent.jpg", wantErr: core.ErrPosterNotFound},
		{name: "a host error makes the source unavailable", file: "broken.jpg", wantErr: core.ErrMetadataUnavailable},
		{name: "an answer that is not an image is refused", file: "page.jpg", wantErr: core.ErrMetadataUnavailable},
		{name: "an oversized image is refused", file: "huge.jpg", wantErr: core.ErrMetadataUnavailable},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// Posters need no token: the image host is public.
			_, err := newClient(srv, "").Poster(context.Background(), tt.file)
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("Poster() error = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

func TestAnAPIKeyWorksLikeAToken(t *testing.T) {
	t.Parallel()
	srv := serve(t)
	client := newClient(srv, apiKey)
	ctx := context.Background()

	if got, err := client.Title(ctx, core.MediaKindSeries, 1396); err != nil || len(got.Seasons) != 3 {
		t.Errorf("Title() with an API key = %d seasons, %v; want the series", len(got.Seasons), err)
	}
	if got, err := client.Search(ctx, core.MediaKindMovie, "the matrix"); err != nil || len(got) != 2 {
		t.Errorf("Search() with an API key = %d titles, %v; want both films", len(got), err)
	}
	if _, err := newClient(srv, "ffffffffffffffffffffffffffffffff").Title(ctx, core.MediaKindMovie, 603); !errors.Is(err, core.ErrMetadataUnavailable) {
		t.Errorf("Title() with a rejected API key: error = %v, want %v", err, core.ErrMetadataUnavailable)
	}
}

func TestErrorsDoNotLeakAnAPIKey(t *testing.T) {
	t.Parallel()
	srv := serve(t)
	client := newClient(srv, apiKey)
	ctx := context.Background()

	_, notFound := client.Title(ctx, core.MediaKindMovie, 1)
	_, failing := client.Title(ctx, core.MediaKindMovie, 500)
	_, unreadable := client.Title(ctx, core.MediaKindMovie, 7)
	srv.Close()
	_, unreachable := client.Search(ctx, core.MediaKindMovie, "the matrix")

	for name, err := range map[string]error{"not found": notFound, "failing": failing, "unreadable": unreadable, "unreachable": unreachable} {
		if err == nil {
			t.Errorf("%s: no error", name)
		} else if strings.Contains(err.Error(), apiKey) {
			t.Errorf("%s: error %q leaks the API key", name, err)
		}
	}
}

func TestTitleUnreachableDoesNotLeakTheToken(t *testing.T) {
	t.Parallel()
	srv := serve(t)
	client := newClient(srv, token)
	srv.Close()

	_, err := client.Title(context.Background(), core.MediaKindMovie, 603)
	if !errors.Is(err, core.ErrMetadataUnavailable) {
		t.Fatalf("Title() error = %v, want %v", err, core.ErrMetadataUnavailable)
	}
	if message := err.Error(); strings.Contains(message, token) || strings.Contains(message, srv.URL) {
		t.Errorf("Title() error %q leaks the token or the request URL", message)
	}
}

func TestTitleReadsTheEpisodeGroups(t *testing.T) {
	t.Parallel()
	srv := serve(t)

	series, err := newClient(srv, token).Title(context.Background(), core.MediaKindSeries, 2000)
	if err != nil {
		t.Fatal(err)
	}
	wantGroups := []core.EpisodeGroup{{ID: "grp1", Name: "Production order", Entries: []core.EpisodeMapping{
		{GroupSeason: 1, GroupEpisode: 1, Season: 1, Episode: 1},
		{GroupSeason: 1, GroupEpisode: 2, Season: 1, Episode: 2},
		{GroupSeason: 2, GroupEpisode: 1, Season: 2, Episode: 1},
	}}}
	if !series.EpisodeGroupsRead || !reflect.DeepEqual(series.EpisodeGroups, wantGroups) {
		t.Errorf("EpisodeGroups = %+v (read %v), want %+v", series.EpisodeGroups, series.EpisodeGroupsRead, wantGroups)
	}
}

func TestTitleWithoutEpisodeGroupsIsNotWithoutAnyOrder(t *testing.T) {
	t.Parallel()
	srv := serve(t)

	// TMDb cannot say now: the library must not take it for "none".
	series, err := newClient(srv, token).Title(context.Background(), core.MediaKindSeries, 1396)
	if err != nil {
		t.Fatal(err)
	}
	if series.EpisodeGroupsRead || series.EpisodeGroups != nil {
		t.Errorf("EpisodeGroupsRead = %v, EpisodeGroups = %v; want unread", series.EpisodeGroupsRead, series.EpisodeGroups)
	}
}

func TestTheLanguageAskedForTravelsWithEveryRequest(t *testing.T) {
	t.Parallel()

	asked := map[string]string{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked[r.URL.Path] = r.URL.Query().Get("language")
		switch r.URL.Path {
		case "/tv/1396":
			_, _ = w.Write([]byte(`{"id":1396,"name":"Breaking Bad","seasons":[{"season_number":1}]}`))
		default:
			_, _ = w.Write([]byte(`{"season_number":1,"episodes":[{"episode_number":1,"name":"Pilote"}],"results":[]}`))
		}
	}))
	t.Cleanup(srv.Close)

	language := "fr-FR"
	client := tmdb.New(tmdb.Config{
		BaseURL:  srv.URL,
		Token:    token,
		Language: func(context.Context) string { return language },
	}, srv.Client())

	if _, err := client.Title(context.Background(), core.MediaKindSeries, 1396); err != nil {
		t.Fatalf("Title() error = %v", err)
	}
	if _, err := client.Search(context.Background(), core.MediaKindSeries, "breaking"); err != nil {
		t.Fatalf("Search() error = %v", err)
	}
	for _, path := range []string{"/tv/1396", "/tv/1396/season/1", "/search/tv"} {
		if asked[path] != "fr-FR" {
			t.Errorf("%s asked for language %q, want fr-FR", path, asked[path])
		}
	}

	// The choice is read again at each request: no restart is needed.
	language = ""
	if _, err := client.Search(context.Background(), core.MediaKindSeries, "breaking"); err != nil {
		t.Fatalf("Search() error = %v", err)
	}
	if asked["/search/tv"] != "" {
		t.Errorf("without a language, the request asked for %q, want none", asked["/search/tv"])
	}
}

func TestTitleCarriesTheOtherNumbersOfTheTitle(t *testing.T) {
	client := newClient(serve(t), token)

	film, err := client.Title(context.Background(), core.MediaKindMovie, 603)
	if err != nil {
		t.Fatalf("Title(film) error = %v", err)
	}
	if film.IMDBID != "tt0133093" || film.TVDBID != 0 {
		t.Errorf("film numbers = %q, %d, want tt0133093 and none", film.IMDBID, film.TVDBID)
	}

	series, err := client.Title(context.Background(), core.MediaKindSeries, 1396)
	if err != nil {
		t.Fatalf("Title(series) error = %v", err)
	}
	if series.TVDBID != 81189 || series.IMDBID != "tt0903747" {
		t.Errorf("series numbers = %d, %q, want 81189 and tt0903747", series.TVDBID, series.IMDBID)
	}
}

func TestResolveFindsTheTitleANumberNames(t *testing.T) {
	client := newClient(serve(t), token)
	tests := []struct {
		name    string
		kind    core.MediaKind
		ref     core.TitleRef
		want    int64
		wantErr error
	}{
		{name: "an IMDb number names a film", kind: core.MediaKindMovie, ref: core.TitleRef{IMDBID: "tt0133093"}, want: 603},
		{name: "a TVDB number names a series", kind: core.MediaKindSeries, ref: core.TitleRef{TVDBID: 81189}, want: 1396},
		{name: "a TMDb number is already the answer", kind: core.MediaKindMovie, ref: core.TitleRef{TMDBID: 42}, want: 42},
		{name: "an IMDb number of a series is not a film", kind: core.MediaKindMovie, ref: core.TitleRef{IMDBID: "tt0000001"}, wantErr: core.ErrTitleNotFound},
		{name: "a TVDB number does not name a film", kind: core.MediaKindMovie, ref: core.TitleRef{TVDBID: 81189}, wantErr: core.ErrInvalid},
		{name: "two numbers name nothing", kind: core.MediaKindSeries, ref: core.TitleRef{TMDBID: 1, TVDBID: 2}, wantErr: core.ErrInvalid},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := client.Resolve(context.Background(), tt.kind, tt.ref)
			if !errors.Is(err, tt.wantErr) || got != tt.want {
				t.Errorf("Resolve() = %d, %v; want %d, %v", got, err, tt.want, tt.wantErr)
			}
		})
	}
}

func TestLookupReadsTheTitleWithoutItsSeasons(t *testing.T) {
	client := newClient(serve(t), token)

	series, err := client.Lookup(context.Background(), core.MediaKindSeries, core.TitleRef{TVDBID: 81189})
	if err != nil {
		t.Fatalf("Lookup() error = %v", err)
	}
	if series.TMDBID != 1396 || series.TVDBID != 81189 || len(series.Seasons) != 0 {
		t.Errorf("Lookup() = tmdb %d, tvdb %d, %d seasons; want 1396, 81189 and no season", series.TMDBID, series.TVDBID, len(series.Seasons))
	}
}
