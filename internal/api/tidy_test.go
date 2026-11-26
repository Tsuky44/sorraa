package api_test

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"testing"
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

	resp, scan := call(t, srv, http.MethodPost, "/api/v1/library/tidy-scans", `{}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("POST /library/tidy-scans = %d %v", resp.StatusCode, scan)
	}
	items := scan["items"].([]any)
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
