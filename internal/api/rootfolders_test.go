package api_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
)

// addRootFolder declares dir as a root folder and returns its identifier.
func addRootFolder(t *testing.T, srv *httptest.Server, dir string, defaultFor ...string) float64 {
	t.Helper()

	body, err := json.Marshal(map[string]any{"path": dir, "defaultFor": defaultFor})
	if err != nil {
		t.Fatal(err)
	}
	resp, folder := call(t, srv, http.MethodPost, "/api/v1/root-folders", string(body))
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /root-folders status = %d, body %v", resp.StatusCode, folder)
	}
	id, _ := folder["id"].(float64)
	if want := fmt.Sprintf("/api/v1/root-folders/%d", int(id)); resp.Header.Get("Location") != want {
		t.Errorf("Location = %q, want %q", resp.Header.Get("Location"), want)
	}

	return id
}

func TestRootFolders(t *testing.T) {
	t.Parallel()
	srv := newAPI(t)
	films, shows := t.TempDir(), t.TempDir()

	filmsID := addRootFolder(t, srv, films, "movie", "series")
	showsID := addRootFolder(t, srv, shows)

	// The second folder takes the series over.
	resp, changed := call(t, srv, http.MethodPatch, fmt.Sprintf("/api/v1/root-folders/%d", int(showsID)), `{"defaultFor":["series"]}`)
	if resp.StatusCode != http.StatusOK || !reflect.DeepEqual(changed["defaultFor"], []any{"series"}) {
		t.Fatalf("PATCH /root-folders = %d %v", resp.StatusCode, changed)
	}

	resp, list := call(t, srv, http.MethodGet, "/api/v1/root-folders", "")
	items, _ := list["items"].([]any)
	if resp.StatusCode != http.StatusOK || len(items) != 2 {
		t.Fatalf("GET /root-folders = %d %v", resp.StatusCode, list)
	}
	byID := map[float64]map[string]any{}
	for _, item := range items {
		folder, _ := item.(map[string]any)
		byID[folder["id"].(float64)] = folder
	}
	if got := byID[filmsID]; got["path"] != films || !reflect.DeepEqual(got["defaultFor"], []any{"movie"}) {
		t.Errorf("films folder = %v, want %s, default for films only", got, films)
	}
	if got := byID[showsID]; got["path"] != shows || !reflect.DeepEqual(got["defaultFor"], []any{"series"}) {
		t.Errorf("series folder = %v, want %s, default for series", got, shows)
	}
}

func TestATitleIsAddedToTheRootFolderOfItsKind(t *testing.T) {
	t.Parallel()
	srv := newAPI(t)
	filmsID := addRootFolder(t, srv, t.TempDir(), "movie")
	otherID := addRootFolder(t, srv, t.TempDir())

	version := func(media map[string]any) map[string]any {
		versions, _ := media["versions"].([]any)
		first, _ := versions[0].(map[string]any)

		return first
	}

	_, film := call(t, srv, http.MethodPost, "/api/v1/media", `{"kind":"movie","tmdbId":603}`)
	if got := version(film)["rootFolderId"]; got != filmsID {
		t.Errorf("a film without a folder asked went to %v, want the default %v", got, filmsID)
	}
	_, sequel := call(t, srv, http.MethodPost, "/api/v1/media", fmt.Sprintf(`{"kind":"movie","tmdbId":604,"rootFolderId":%d}`, int(otherID)))
	if got := version(sequel)["rootFolderId"]; got != otherID {
		t.Errorf("a film with a folder asked went to %v, want %v", got, otherID)
	}
	_, show := call(t, srv, http.MethodPost, "/api/v1/media", `{"kind":"series","tmdbId":1396}`)
	if got, has := version(show)["rootFolderId"]; has {
		t.Errorf("a series went to folder %v although series have no default", got)
	}

	// A folder that holds a title stays; an empty one goes.
	resp, problem := call(t, srv, http.MethodDelete, fmt.Sprintf("/api/v1/root-folders/%d", int(filmsID)), "")
	if resp.StatusCode != http.StatusConflict || problem["code"] != "root_folder_in_use" {
		t.Errorf("DELETE of a used folder = %d %v", resp.StatusCode, problem)
	}
}

func TestRootFolderProblems(t *testing.T) {
	t.Parallel()
	srv := newAPI(t)
	dir := t.TempDir()
	id := addRootFolder(t, srv, dir)
	quoted, _ := json.Marshal(dir)

	tests := []struct {
		name, method, path, body string
		status                   int
		code                     string
	}{
		{"a folder declared twice", http.MethodPost, "/api/v1/root-folders", `{"path":` + string(quoted) + `}`, 409, "root_folder_exists"},
		{"a folder that is not on disk", http.MethodPost, "/api/v1/root-folders", `{"path":` + string(quoted[:len(quoted)-1]) + `-absent"}`, 400, "folder_not_found"},
		{"a relative path", http.MethodPost, "/api/v1/root-folders", `{"path":"films"}`, 400, "invalid_request"},
		{"a default for an unknown kind", http.MethodPost, "/api/v1/root-folders", `{"path":` + string(quoted) + `,"defaultFor":["book"]}`, 400, "invalid_request"},
		{"an update of an unknown folder", http.MethodPatch, "/api/v1/root-folders/42", `{"defaultFor":[]}`, 404, "root_folder_not_found"},
		{"an update that changes nothing", http.MethodPatch, fmt.Sprintf("/api/v1/root-folders/%d", int(id)), `{}`, 400, "invalid_request"},
		{"a removal of an unknown folder", http.MethodDelete, "/api/v1/root-folders/42", "", 404, "root_folder_not_found"},
		{"a title sent to an unknown folder", http.MethodPost, "/api/v1/media", `{"kind":"movie","tmdbId":603,"rootFolderId":42}`, 404, "root_folder_not_found"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			resp, problem := call(t, srv, tt.method, tt.path, tt.body)
			if resp.StatusCode != tt.status || problem["code"] != tt.code {
				t.Errorf("status %d code %v, want status %d code %s (body %v)", resp.StatusCode, problem["code"], tt.status, tt.code, problem)
			}
		})
	}
}

func TestRemoveARootFolder(t *testing.T) {
	t.Parallel()
	srv := newAPI(t)
	id := addRootFolder(t, srv, t.TempDir())

	req, err := http.NewRequestWithContext(t.Context(), http.MethodDelete, fmt.Sprintf("%s/api/v1/root-folders/%d", srv.URL, int(id)), nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("DELETE /root-folders status = %d, want 204", resp.StatusCode)
	}

	_, list := call(t, srv, http.MethodGet, "/api/v1/root-folders", "")
	if items, _ := list["items"].([]any); len(items) != 0 {
		t.Errorf("the folder is still listed: %v", list)
	}
}
