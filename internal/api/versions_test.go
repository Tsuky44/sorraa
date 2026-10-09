package api_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// versionOf returns the only version of the media a response describes.
func versionOf(t *testing.T, media map[string]any) map[string]any {
	t.Helper()

	versions, _ := media["versions"].([]any)
	if len(versions) != 1 {
		t.Fatalf("media.versions = %v, want one version", media["versions"])
	}
	version, _ := versions[0].(map[string]any)

	return version
}

// status sends a request without a body worth reading and returns its status.
func status(t *testing.T, srv *httptest.Server, method, path string) int {
	t.Helper()

	req, err := http.NewRequestWithContext(t.Context(), method, srv.URL+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()

	return resp.StatusCode
}

func TestAVersionFollowsTheDefaultProfileOfItsKindUnlessGivenOne(t *testing.T) {
	t.Parallel()
	srv := newAPI(t)
	const profilePath = "/api/v1/media/1/versions/1/quality-profile"

	_, added := call(t, srv, http.MethodPost, "/api/v1/media", `{"kind":"movie","tmdbId":603}`)
	version := versionOf(t, added)
	if _, own := version["qualityProfileId"]; own || version["effectiveQualityProfileId"] != 1.0 {
		t.Fatalf("a new version = %v, want no profile of its own and the default of films, 1", version)
	}

	// The default of films changes: the version follows.
	if resp, body := call(t, srv, http.MethodPut, "/api/v1/quality-profiles/2",
		`{"name":"Ultra HD 2160p","qualities":["bluray-2160p"],"defaultFor":["movie"]}`); resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT profile: status %d, body %v", resp.StatusCode, body)
	}
	_, read := call(t, srv, http.MethodGet, "/api/v1/media/1", "")
	if version := versionOf(t, read); version["effectiveQualityProfileId"] != 2.0 {
		t.Errorf("after the default changed, the version = %v, want the new default, 2", version)
	}

	// The media gets a profile of its own: the default no longer matters.
	resp, overridden := call(t, srv, http.MethodPut, profilePath, `{"qualityProfileId":3}`)
	if version := versionOf(t, overridden); resp.StatusCode != http.StatusOK ||
		version["qualityProfileId"] != 3.0 || version["effectiveQualityProfileId"] != 3.0 {
		t.Errorf("PUT: status %d, version %v; want profile 3, its own", resp.StatusCode, version)
	}
	// A profile in use cannot be removed.
	resp, problem := call(t, srv, http.MethodDelete, "/api/v1/quality-profiles/3", "")
	if resp.StatusCode != http.StatusConflict || problem["code"] != "quality_profile_in_use" {
		t.Errorf("DELETE of a profile in use: status %d, body %v", resp.StatusCode, problem)
	}

	// Back to the default.
	resp, back := call(t, srv, http.MethodDelete, profilePath, "")
	version = versionOf(t, back)
	if _, own := version["qualityProfileId"]; resp.StatusCode != http.StatusOK || own || version["effectiveQualityProfileId"] != 2.0 {
		t.Errorf("DELETE: status %d, version %v; want the default again, 2", resp.StatusCode, version)
	}
	if code := status(t, srv, http.MethodDelete, "/api/v1/quality-profiles/3"); code != http.StatusNoContent {
		t.Errorf("DELETE of a profile no longer in use: status %d, want 204", code)
	}

	// No default left for films: the version has no profile at all.
	if code := status(t, srv, http.MethodDelete, "/api/v1/quality-profiles/2"); code != http.StatusNoContent {
		t.Fatalf("DELETE of the default profile: status %d, want 204", code)
	}
	_, read = call(t, srv, http.MethodGet, "/api/v1/media/1", "")
	if _, any := versionOf(t, read)["effectiveQualityProfileId"]; any {
		t.Errorf("without a default, the version = %v, want no effective profile", versionOf(t, read))
	}
}

func TestVersionQualityProfileProblems(t *testing.T) {
	t.Parallel()
	srv := newAPI(t)
	if resp, _ := call(t, srv, http.MethodPost, "/api/v1/media", `{"kind":"movie","tmdbId":603}`); resp.StatusCode != http.StatusCreated {
		t.Fatalf("add: status %d", resp.StatusCode)
	}
	if resp, _ := call(t, srv, http.MethodPost, "/api/v1/media", `{"kind":"movie","tmdbId":604}`); resp.StatusCode != http.StatusCreated {
		t.Fatalf("add: status %d", resp.StatusCode)
	}

	tests := []struct {
		name       string
		method     string
		path       string
		body       string
		wantStatus int
		wantCode   string
	}{
		{"an unknown profile", http.MethodPut, "/media/1/versions/1/quality-profile", `{"qualityProfileId":42}`, http.StatusNotFound, "quality_profile_not_found"},
		{"an unknown media", http.MethodPut, "/media/42/versions/1/quality-profile", `{"qualityProfileId":1}`, http.StatusNotFound, "media_not_found"},
		{"an unknown version", http.MethodPut, "/media/1/versions/42/quality-profile", `{"qualityProfileId":1}`, http.StatusNotFound, "version_not_found"},
		{"the version of another media", http.MethodPut, "/media/1/versions/2/quality-profile", `{"qualityProfileId":1}`, http.StatusNotFound, "version_not_found"},
		{"the version of another media to reset", http.MethodDelete, "/media/1/versions/2/quality-profile", "", http.StatusNotFound, "version_not_found"},
		{"no profile", http.MethodPut, "/media/1/versions/1/quality-profile", `{}`, http.StatusBadRequest, "invalid_request"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			resp, problem := call(t, srv, tt.method, "/api/v1"+tt.path, tt.body)
			if resp.StatusCode != tt.wantStatus || problem["code"] != tt.wantCode {
				t.Errorf("status %d, body %v; want %d %s", resp.StatusCode, problem, tt.wantStatus, tt.wantCode)
			}
		})
	}
}
