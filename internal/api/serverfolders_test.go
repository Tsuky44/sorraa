package api_test

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/Tsuky44/sorraa/internal/core"
)

// folderTree makes a server with one place, a mount holding Films (one
// film) and Series (empty), and returns the place and the server.
func folderTree(t *testing.T) (string, *httptest.Server) {
	t.Helper()
	dir := t.TempDir()
	for _, folder := range []string{"Films/The Matrix (1999)", "Series", ".hidden"} {
		if err := os.MkdirAll(filepath.Join(dir, folder), 0o750); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "Films", "The Matrix (1999)", "The.Matrix.1999.1080p.mkv"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	srv, _, _ := newAPIOn(t, core.ServerPlace{Path: dir, Kind: core.PlaceMount})

	return dir, srv
}

func TestBrowseTheFoldersOfTheServer(t *testing.T) {
	t.Parallel()
	dir, srv := folderTree(t)
	ask := func(method, path, body string) (answer, map[string]any) {
		t.Helper()

		return call(t, srv, method, path, body)
	}

	resp, places := ask(http.MethodGet, "/api/v1/server-folders", "")
	want := []any{map[string]any{"name": dir, "path": dir, "place": "mount"}}
	if resp.StatusCode != http.StatusOK || !reflect.DeepEqual(places["items"], want) || places["path"] != nil {
		t.Errorf("places = %d %v, want %v", resp.StatusCode, places, want)
	}

	resp, first := ask(http.MethodGet, "/api/v1/server-folders?limit=1&path="+url.QueryEscape(dir), "")
	if resp.StatusCode != http.StatusOK || first["path"] != dir || first["parent"] != filepath.Dir(dir) || first["total"] != float64(2) {
		t.Fatalf("first page = %d %v", resp.StatusCode, first)
	}
	if free, _ := first["freeBytes"].(float64); free <= 0 {
		t.Errorf("freeBytes = %v, want the room of the volume", first["freeBytes"])
	}
	films := map[string]any{"name": "Films", "path": filepath.Join(dir, "Films")}
	if !reflect.DeepEqual(first["items"], []any{films}) {
		t.Errorf("first page items = %v, want Films", first["items"])
	}
	cursor, _ := first["nextCursor"].(string)
	resp, second := ask(http.MethodGet, "/api/v1/server-folders?limit=1&path="+url.QueryEscape(dir)+"&cursor="+cursor, "")
	series := map[string]any{"name": "Series", "path": filepath.Join(dir, "Series")}
	if resp.StatusCode != http.StatusOK || !reflect.DeepEqual(second["items"], []any{series}) || second["nextCursor"] != nil {
		t.Errorf("second page = %d %v, want Series alone", resp.StatusCode, second)
	}

	for _, refused := range []struct {
		query string
		code  string
	}{
		{query: "path=" + url.QueryEscape(filepath.Join("media", "films")), code: "invalid_request"},
		{query: "path=" + url.QueryEscape(filepath.Join(dir, ".hidden")), code: "folder_not_browsable"},
		{query: "path=" + url.QueryEscape(filepath.Join(dir, "gone")), code: "folder_not_found"},
		{query: "cursor=%25%25", code: "invalid_request"},
	} {
		resp, problem := ask(http.MethodGet, "/api/v1/server-folders?"+refused.query, "")
		if resp.StatusCode != http.StatusBadRequest || problem["code"] != refused.code {
			t.Errorf("GET /server-folders?%s = %d %v, want 400 %s", refused.query, resp.StatusCode, problem, refused.code)
		}
	}
}

func TestAddAProposedRootFolder(t *testing.T) {
	t.Parallel()
	dir, srv := folderTree(t)
	ask := func(method, path, body string) (answer, map[string]any) {
		t.Helper()

		return call(t, srv, method, path, body)
	}
	filmsPath := filepath.Join(dir, "Films")

	resp, suggestions := ask(http.MethodGet, "/api/v1/root-folder-suggestions", "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /root-folder-suggestions = %d %v", resp.StatusCode, suggestions)
	}
	items, _ := suggestions["items"].([]any)
	if len(items) != 2 {
		t.Fatalf("suggestions = %v, want Films and Series", suggestions)
	}
	films, _ := items[0].(map[string]any)
	if free, _ := films["freeBytes"].(float64); free <= 0 {
		t.Errorf("freeBytes = %v, want the room of the volume", films["freeBytes"])
	}
	delete(films, "freeBytes")
	want := map[string]any{
		"path": filmsPath, "name": "Films", "kind": "movie", "place": dir, "placeKind": "mount",
		"videos": float64(1), "episodes": float64(0), "titles": float64(1), "atLeast": false,
		"reasons": []any{"library_name"},
	}
	if !reflect.DeepEqual(films, want) {
		t.Errorf("first suggestion = %v, want %v", films, want)
	}
	if series, _ := items[1].(map[string]any); series["path"] != filepath.Join(dir, "Series") || series["kind"] != "series" {
		t.Errorf("second suggestion = %v, want Series for series", series)
	}

	// One click: the suggestion is posted as it came.
	id := addRootFolder(t, srv, filmsPath, "movie")

	_, suggestions = ask(http.MethodGet, "/api/v1/root-folder-suggestions", "")
	items, _ = suggestions["items"].([]any)
	skipped := []any{map[string]any{"path": filmsPath, "reason": "root_folder"}}
	if len(items) != 1 || !reflect.DeepEqual(suggestions["skipped"], skipped) {
		t.Errorf("after adding Films: %v, want Series alone and Films skipped", suggestions)
	}
	_, page := ask(http.MethodGet, "/api/v1/server-folders?path="+url.QueryEscape(dir), "")
	listed, _ := page["items"].([]any)
	if first, _ := listed[0].(map[string]any); first["rootFolderId"] != id {
		t.Errorf("Films in the browser = %v, want root folder %v", first, id)
	}
}
