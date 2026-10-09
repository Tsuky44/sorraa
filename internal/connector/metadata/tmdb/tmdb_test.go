package tmdb_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/connector/metadata/tmdb"
	"github.com/Tsuky44/sorraa/internal/core"
)

const token = "test-token"

// serve answers GET /movie/603 with the recorded response, 404 for any other
// film, and 401 to a request that does not carry the token.
func serve(t *testing.T) *httptest.Server {
	t.Helper()

	recorded, err := os.ReadFile("testdata/movie_603.json")
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Header.Get("Authorization") != "Bearer "+token:
			w.WriteHeader(http.StatusUnauthorized)
		case r.URL.RawQuery != "":
			t.Errorf("request carries a query string %q: the token must stay out of the URL", r.URL.RawQuery)
		case r.URL.Path == "/movie/603":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(recorded)
		case r.URL.Path == "/movie/500":
			w.WriteHeader(http.StatusInternalServerError)
		case r.URL.Path == "/movie/7":
			_, _ = w.Write([]byte("<html>not json</html>"))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)

	return srv
}

func TestMovie(t *testing.T) {
	t.Parallel()
	srv := serve(t)

	got, err := tmdb.New(srv.URL, token, srv.Client()).Movie(context.Background(), 603)
	if err != nil {
		t.Fatalf("Movie() error = %v", err)
	}

	want := core.MovieMetadata{
		TMDBID:        603,
		Title:         "The Matrix",
		OriginalTitle: "The Matrix",
		Overview:      "A hacker learns that the world he lives in is a simulation and joins the people fighting it.",
		PosterPath:    "/poster603.jpg",
		ReleaseDate:   time.Date(1999, 3, 31, 0, 0, 0, 0, time.UTC),
	}
	if got != want {
		t.Errorf("Movie() =\n%+v\nwant\n%+v", got, want)
	}
}

func TestMovieErrors(t *testing.T) {
	t.Parallel()
	srv := serve(t)

	tests := []struct {
		name    string
		token   string
		id      int64
		wantErr error
	}{
		{name: "an id TMDb does not know is a title not found", token: token, id: 1, wantErr: core.ErrTitleNotFound},
		{name: "a rejected token makes the source unavailable", token: "wrong", id: 603, wantErr: core.ErrMetadataUnavailable},
		{name: "a missing token makes the source unavailable", token: "", id: 603, wantErr: core.ErrMetadataUnavailable},
		{name: "a server error makes the source unavailable", token: token, id: 500, wantErr: core.ErrMetadataUnavailable},
		{name: "an unreadable answer makes the source unavailable", token: token, id: 7, wantErr: core.ErrMetadataUnavailable},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, err := tmdb.New(srv.URL, tt.token, srv.Client()).Movie(context.Background(), tt.id)
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("Movie() error = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

func TestMovieUnreachableDoesNotLeakTheToken(t *testing.T) {
	t.Parallel()
	srv := serve(t)
	client := tmdb.New(srv.URL, token, srv.Client())
	srv.Close()

	_, err := client.Movie(context.Background(), 603)
	if !errors.Is(err, core.ErrMetadataUnavailable) {
		t.Fatalf("Movie() error = %v, want %v", err, core.ErrMetadataUnavailable)
	}
	if message := err.Error(); strings.Contains(message, token) || strings.Contains(message, srv.URL) {
		t.Errorf("Movie() error %q leaks the token or the request URL", message)
	}
}
