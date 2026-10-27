package api_test

import (
	"fmt"
	"net/http"
	"testing"
)

func TestARescanReportsThenRemovesTheMediaWithNoFolder(t *testing.T) {
	t.Parallel()
	srv := newAPI(t)
	films := t.TempDir()
	writeFile(t, films, "Something else/film.mkv")
	rootID := addRootFolder(t, srv, films, "movie")
	_, matrix := call(t, srv, http.MethodPost, "/api/v1/media", fmt.Sprintf(`{"kind":"movie","tmdbId":603,"rootFolderId":%d}`, int(rootID)))
	id := int(matrix["id"].(float64))

	// Followed, it waits for its download: it stays.
	if resp, report := call(t, srv, http.MethodPost, "/api/v1/library/rescans", `{"apply":true}`); resp.StatusCode != http.StatusOK ||
		len(report["mediaRemoved"].([]any)) != 0 {
		t.Fatalf("rescan of a followed media = %d %v, want it kept", resp.StatusCode, report)
	}

	if resp, _ := call(t, srv, http.MethodPatch, fmt.Sprintf("/api/v1/media/%d", id), `{"monitored":false}`); resp.StatusCode != http.StatusOK {
		t.Fatalf("PATCH media = %d", resp.StatusCode)
	}
	resp, preview := call(t, srv, http.MethodPost, "/api/v1/library/rescans", `{}`)
	removed, _ := preview["mediaRemoved"].([]any)
	if resp.StatusCode != http.StatusOK || preview["applied"] != false || len(removed) != 1 {
		t.Fatalf("preview = %d %v, want the media listed and nothing applied", resp.StatusCode, preview)
	}
	if got, _ := call(t, srv, http.MethodGet, fmt.Sprintf("/api/v1/media/%d", id), ""); got.StatusCode != http.StatusOK {
		t.Fatalf("GET media after the preview = %d, want it still there", got.StatusCode)
	}

	if resp, report := call(t, srv, http.MethodPost, "/api/v1/library/rescans", `{"apply":true}`); resp.StatusCode != http.StatusOK || report["applied"] != true {
		t.Fatalf("apply = %d %v", resp.StatusCode, report)
	}
	if got, _ := call(t, srv, http.MethodGet, fmt.Sprintf("/api/v1/media/%d", id), ""); got.StatusCode != http.StatusNotFound {
		t.Errorf("GET media after the rescan = %d, want 404", got.StatusCode)
	}
}
