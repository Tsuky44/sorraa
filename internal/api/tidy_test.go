package api_test

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestTidyScanAndDeleteEndpoints(t *testing.T) {
	t.Parallel()
	srv := newAPI(t)
	films := t.TempDir()
	rootID := addRootFolder(t, srv, films, "movie")

	writeFile(t, films, "The Matrix (1999)/The Matrix (1999) Bluray-1080p.mkv")
	if resp, _ := call(t, srv, http.MethodPost, fmt.Sprintf("/api/v1/root-folders/%d/folder-imports", int(rootID)),
		`{"folder":"The Matrix (1999)/The Matrix (1999) Bluray-1080p.mkv","kind":"movie","tmdbId":603}`); resp.StatusCode != http.StatusOK {
		t.Fatalf("import movie = %d", resp.StatusCode)
	}

	// Add a duplicate and a sample on disk.
	writeFile(t, films, "The Matrix (1999)/The.Matrix.1999.720p.avi")
	writeFile(t, films, "The Matrix (1999)/sample.mkv")

	if resp, latest := call(t, srv, http.MethodGet, "/api/v1/library/tidy-scans/latest", ""); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("GET /library/tidy-scans/latest before a scan = %d %v, want 404", resp.StatusCode, latest)
	}
	resp, started := call(t, srv, http.MethodPost, "/api/v1/library/tidy-scans", `{}`)
	if resp.StatusCode != http.StatusAccepted || started["status"] != "running" {
		t.Fatalf("POST /library/tidy-scans = %d %v", resp.StatusCode, started)
	}
	var scan map[string]any
	for deadline := time.Now().Add(10 * time.Second); ; {
		resp, scan = call(t, srv, http.MethodGet, "/api/v1/library/tidy-scans/latest", "")
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("GET /library/tidy-scans/latest = %d %v", resp.StatusCode, scan)
		}
		if scan["status"] != "running" || time.Now().After(deadline) {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if scan["status"] != "done" || scan["id"] != started["id"] {
		t.Fatalf("latest scan = %v, want the one started, done", scan)
	}
	roots := scan["roots"].([]any)
	if len(roots) != 1 || roots[0].(map[string]any)["foldersDone"] != float64(1) || roots[0].(map[string]any)["folders"] != float64(1) {
		t.Errorf("roots = %v, want 1 of 1 folder read", roots)
	}
	report := scan["report"].(map[string]any)
	items := report["items"].([]any)
	if len(items) != 2 {
		t.Fatalf("tidy items = %d (%v), want 2", len(items), items)
	}

	delBody := fmt.Sprintf(`{"permanent":true,"items":[{"rootFolderId":%d,"path":"The Matrix (1999)/The.Matrix.1999.720p.avi"}]}`, int(rootID))
	resp, deleted := call(t, srv, http.MethodPost, "/api/v1/library/tidy-deletions", delBody)
	if resp.StatusCode != http.StatusOK || deleted["deleted"] != float64(1) {
		t.Fatalf("POST /library/tidy-deletions = %d %v", resp.StatusCode, deleted)
	}
	if _, err := os.Stat(filepath.Join(films, "The Matrix (1999)", "The.Matrix.1999.720p.avi")); !os.IsNotExist(err) {
		t.Errorf("deleted duplicate still exists: %v", err)
	}
}

func TestTidyScheduleEndpoints(t *testing.T) {
	t.Parallel()
	srv := newAPI(t)

	resp, schedule := call(t, srv, http.MethodGet, "/api/v1/library/tidy-schedule", "")
	if resp.StatusCode != http.StatusOK || schedule["every"] != "never" || schedule["nextScanAt"] != nil {
		t.Fatalf("GET /library/tidy-schedule = %d %v", resp.StatusCode, schedule)
	}
	resp, schedule = call(t, srv, http.MethodPut, "/api/v1/library/tidy-schedule", `{"every":"week"}`)
	if resp.StatusCode != http.StatusOK || schedule["every"] != "week" || schedule["nextScanAt"] == nil {
		t.Fatalf("PUT /library/tidy-schedule = %d %v", resp.StatusCode, schedule)
	}
	if resp, refused := call(t, srv, http.MethodPut, "/api/v1/library/tidy-schedule", `{"every":"hour"}`); resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("PUT /library/tidy-schedule hour = %d %v, want 400", resp.StatusCode, refused)
	}
}

func TestRenameLibraryEndpoints(t *testing.T) {
	t.Parallel()
	srv := newAPI(t)
	films := t.TempDir()
	rootID := addRootFolder(t, srv, films, "movie")

	// Set a folder template so Radarr's old name needs renaming.
	if resp, _ := call(t, srv, http.MethodPut, "/api/v1/settings/import",
		`{"mode":"copy","naming":{"movieFolder":"{title} ({year})","movieFile":"{title} ({year}) {quality}","seriesFolder":"{title}","seasonFolder":"Season {season:00}","episodeFile":"{title} - S{season:00}E{episode:00}"}}`); resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT /settings/import = %d", resp.StatusCode)
	}

	writeFile(t, films, "Matrix_legacy/matrix.1999.1080p.bluray.mkv")
	if resp, _ := call(t, srv, http.MethodPost, fmt.Sprintf("/api/v1/root-folders/%d/folder-imports", int(rootID)),
		`{"folder":"Matrix_legacy/matrix.1999.1080p.bluray.mkv","kind":"movie","tmdbId":603}`); resp.StatusCode != http.StatusOK {
		t.Fatalf("import movie = %d", resp.StatusCode)
	}

	resp, preview := call(t, srv, http.MethodPost, "/api/v1/library/renames", `{"apply":false}`)
	if resp.StatusCode != http.StatusOK || preview["applied"] != false || preview["ready"] != float64(1) {
		t.Fatalf("preview = %d %v", resp.StatusCode, preview)
	}

	resp, applied := call(t, srv, http.MethodPost, "/api/v1/library/renames", `{"apply":true}`)
	if resp.StatusCode != http.StatusOK || applied["applied"] != true || applied["renamed"] != float64(1) {
		t.Fatalf("apply = %d %v", resp.StatusCode, applied)
	}
	if _, err := os.Stat(filepath.Join(films, "The Matrix (1999)", "The Matrix (1999) Bluray-1080p.mkv")); err != nil {
		t.Errorf("renamed file missing: %v", err)
	}
}
