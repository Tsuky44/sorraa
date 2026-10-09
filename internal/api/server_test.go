package api_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/api"
	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
	"github.com/Tsuky44/sorraa/internal/store"
)

type metadata map[int64]core.MovieMetadata

func (m metadata) Movie(_ context.Context, tmdbID int64) (core.MovieMetadata, error) {
	if tmdbID == 503 {
		return core.MovieMetadata{}, core.ErrMetadataUnavailable
	}
	meta, ok := m[tmdbID]
	if !ok {
		return core.MovieMetadata{}, core.ErrTitleNotFound
	}

	return meta, nil
}

// newAPI serves the real handler over the real store, with a fixed clock and
// an in-memory metadata source.
func newAPI(t *testing.T) *httptest.Server {
	t.Helper()

	db, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "sorraa.db"))
	if err != nil {
		t.Fatal(err)
	}
	source := metadata{
		603: {TMDBID: 603, Title: "The Matrix", ReleaseDate: time.Date(1999, 3, 31, 0, 0, 0, 0, time.UTC)},
		604: {TMDBID: 604, Title: "The Matrix Reloaded"},
	}
	clock := func() time.Time { return time.Date(2026, 10, 9, 10, 0, 0, 0, time.UTC) }
	library := app.NewLibrary(source, db, clock)

	srv := httptest.NewServer(api.NewHandler(library, "test", slog.New(slog.NewTextHandler(io.Discard, nil))))
	t.Cleanup(func() {
		srv.Close()
		if err := db.Close(); err != nil {
			t.Errorf("close store: %v", err)
		}
	})

	return srv
}

// answer is what a test looks at in a response.
type answer struct {
	StatusCode int
	Header     http.Header
}

// call sends a request and decodes the JSON answer into a generic document.
func call(t *testing.T, srv *httptest.Server, method, path, body string) (answer, map[string]any) {
	t.Helper()

	req, err := http.NewRequestWithContext(context.Background(), method, srv.URL+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()

	var doc map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&doc); err != nil {
		t.Fatalf("%s %s: answer is not JSON: %v", method, path, err)
	}

	return answer{StatusCode: resp.StatusCode, Header: resp.Header}, doc
}

func TestAddThenReadAMovie(t *testing.T) {
	t.Parallel()
	srv := newAPI(t)

	resp, created := call(t, srv, http.MethodPost, "/api/v1/media", `{"kind":"movie","tmdbId":603}`)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /media status = %d, body %v", resp.StatusCode, created)
	}
	if got := resp.Header.Get("Location"); got != "/api/v1/media/1" {
		t.Errorf("Location = %q, want /api/v1/media/1", got)
	}

	resp, got := call(t, srv, http.MethodGet, resp.Header.Get("Location"), "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /media/1 status = %d, body %v", resp.StatusCode, got)
	}

	want := map[string]any{
		"id": 1.0, "kind": "movie", "title": "The Matrix", "originalTitle": "", "year": 1999.0,
		"overview": "", "posterPath": "", "tmdbId": 603.0, "monitored": true, "addedAt": "2026-10-09T10:00:00Z",
	}
	for key, value := range want {
		if got[key] != value {
			t.Errorf("media.%s = %v, want %v", key, got[key], value)
		}
	}
	units, _ := got["units"].([]any)
	if len(units) != 1 {
		t.Fatalf("media.units = %v, want one unit", got["units"])
	}
	unit, _ := units[0].(map[string]any)
	if unit["kind"] != "movie" || unit["releaseDate"] != "1999-03-31" || unit["monitored"] != true {
		t.Errorf("media.units[0] = %v", unit)
	}
	if _, hasSeason := unit["seasonNumber"]; hasSeason {
		t.Errorf("a movie unit carries a season number: %v", unit)
	}
	versions, _ := got["versions"].([]any)
	if len(versions) != 1 {
		t.Errorf("media.versions = %v, want the default version", got["versions"])
	}
}

func TestListFollowsTheCursor(t *testing.T) {
	t.Parallel()
	srv := newAPI(t)
	for _, body := range []string{`{"kind":"movie","tmdbId":603}`, `{"kind":"movie","tmdbId":604}`} {
		if resp, doc := call(t, srv, http.MethodPost, "/api/v1/media", body); resp.StatusCode != http.StatusCreated {
			t.Fatalf("POST /media status = %d, body %v", resp.StatusCode, doc)
		}
	}

	_, first := call(t, srv, http.MethodGet, "/api/v1/media?limit=1", "")
	items, _ := first["items"].([]any)
	cursor, _ := first["nextCursor"].(string)
	if len(items) != 1 || cursor == "" {
		t.Fatalf("first page = %v, want one item and a cursor", first)
	}

	_, last := call(t, srv, http.MethodGet, "/api/v1/media?limit=1&cursor="+cursor, "")
	items, _ = last["items"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["title"] != "The Matrix Reloaded" {
		t.Errorf("second page = %v, want the second film", last)
	}
	if _, more := last["nextCursor"]; more {
		t.Errorf("last page carries a cursor: %v", last)
	}
}

func TestProblems(t *testing.T) {
	t.Parallel()
	srv := newAPI(t)
	if resp, doc := call(t, srv, http.MethodPost, "/api/v1/media", `{"kind":"movie","tmdbId":603}`); resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /media status = %d, body %v", resp.StatusCode, doc)
	}

	tests := []struct {
		name, method, path, body string
		status                   int
		code                     string
	}{
		{"a film already in the library", http.MethodPost, "/api/v1/media", `{"kind":"movie","tmdbId":603}`, 409, "media_exists"},
		{"a film TMDb does not know", http.MethodPost, "/api/v1/media", `{"kind":"movie","tmdbId":999}`, 404, "title_not_found"},
		{"an unavailable metadata source", http.MethodPost, "/api/v1/media", `{"kind":"movie","tmdbId":503}`, 503, "metadata_unavailable"},
		{"a kind that cannot be added yet", http.MethodPost, "/api/v1/media", `{"kind":"series","tmdbId":1}`, 400, "invalid_request"},
		{"a non-positive TMDb id", http.MethodPost, "/api/v1/media", `{"kind":"movie","tmdbId":0}`, 400, "invalid_request"},
		{"a body that is not JSON", http.MethodPost, "/api/v1/media", `{`, 400, "invalid_request"},
		{"a media that does not exist", http.MethodGet, "/api/v1/media/42", "", 404, "media_not_found"},
		{"a media id that is not a number", http.MethodGet, "/api/v1/media/abc", "", 400, "invalid_request"},
		{"a page larger than allowed", http.MethodGet, "/api/v1/media?limit=201", "", 400, "invalid_request"},
		{"an empty page", http.MethodGet, "/api/v1/media?limit=0", "", 400, "invalid_request"},
		{"a cursor that was not issued", http.MethodGet, "/api/v1/media?cursor=%21%21", "", 400, "invalid_request"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			resp, problem := call(t, srv, tt.method, tt.path, tt.body)

			if resp.StatusCode != tt.status || problem["code"] != tt.code {
				t.Errorf("status %d code %v, want status %d code %s (body %v)", resp.StatusCode, problem["code"], tt.status, tt.code, problem)
			}
			if got := resp.Header.Get("Content-Type"); got != "application/problem+json" {
				t.Errorf("Content-Type = %q, want application/problem+json", got)
			}
			if problem["status"] != float64(tt.status) {
				t.Errorf("problem.status = %v, want %d", problem["status"], tt.status)
			}
		})
	}
}

func TestHealth(t *testing.T) {
	t.Parallel()
	srv := newAPI(t)

	resp, health := call(t, srv, http.MethodGet, "/api/v1/health", "")
	if resp.StatusCode != http.StatusOK || health["status"] != "ok" || health["version"] != "test" {
		t.Errorf("GET /health = %d %v", resp.StatusCode, health)
	}
}
