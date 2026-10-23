package api_test

import (
	"net/http"
	"testing"
)

func TestAVersionIsGivenARootFolder(t *testing.T) {
	t.Parallel()
	srv := newAPI(t)

	first, second := t.TempDir(), t.TempDir()
	for _, request := range [][2]string{
		{"/media", `{"kind":"movie","tmdbId":603}`},
		{"/root-folders", `{"path":` + quote(t, first) + `}`},
		{"/root-folders", `{"path":` + quote(t, second) + `}`},
	} {
		if resp, body := call(t, srv, http.MethodPost, "/api/v1"+request[0], request[1]); resp.StatusCode != http.StatusCreated {
			t.Fatalf("POST %s: status %d, body %v", request[0], resp.StatusCode, body)
		}
	}
	rootOf := func(media map[string]any) any {
		version, _ := media["versions"].([]any)[0].(map[string]any)

		return version["rootFolderId"]
	}

	// Added without a root folder: the version has none until it is given one.
	_, media := call(t, srv, http.MethodGet, "/api/v1/media/1", "")
	if rootOf(media) != nil {
		t.Fatalf("a media added without root folder has %v, want none", rootOf(media))
	}
	resp, changed := call(t, srv, http.MethodPut, "/api/v1/media/1/versions/1/root-folder", `{"rootFolderId":2}`)
	if resp.StatusCode != http.StatusOK || rootOf(changed) != 2.0 {
		t.Fatalf("PUT: status %d, body %v; want the version in root folder 2", resp.StatusCode, changed)
	}
	if _, read := call(t, srv, http.MethodGet, "/api/v1/media/1", ""); rootOf(read) != 2.0 {
		t.Errorf("GET after the change: root folder %v, want 2", rootOf(read))
	}
	// A root folder a version is kept in can be removed: the version is left without one.
	if code := status(t, srv, http.MethodDelete, "/api/v1/root-folders/2"); code != http.StatusNoContent {
		t.Errorf("DELETE the root folder in use: status %d, want 204", code)
	}
	if _, read := call(t, srv, http.MethodGet, "/api/v1/media/1", ""); rootOf(read) != nil {
		t.Errorf("GET after the removal: root folder %v, want none", rootOf(read))
	}

	tests := []struct {
		name       string
		path       string
		body       string
		wantStatus int
		wantCode   string
	}{
		{"an unknown root folder", "/media/1/versions/1/root-folder", `{"rootFolderId":42}`, http.StatusNotFound, "root_folder_not_found"},
		{"an unknown version", "/media/1/versions/42/root-folder", `{"rootFolderId":1}`, http.StatusNotFound, "version_not_found"},
		{"an unknown media", "/media/42/versions/1/root-folder", `{"rootFolderId":1}`, http.StatusNotFound, "media_not_found"},
		{"no root folder", "/media/1/versions/1/root-folder", `{}`, http.StatusBadRequest, "invalid_request"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			resp, problem := call(t, srv, http.MethodPut, "/api/v1"+tt.path, tt.body)
			if resp.StatusCode != tt.wantStatus || problem["code"] != tt.wantCode {
				t.Errorf("status %d, body %v; want %d %s", resp.StatusCode, problem, tt.wantStatus, tt.wantCode)
			}
		})
	}
}
