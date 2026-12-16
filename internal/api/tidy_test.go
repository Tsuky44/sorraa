package api_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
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

// finishedTidyScan starts a tidy scan and returns it once done.
func finishedTidyScan(t *testing.T, srv *httptest.Server) map[string]any {
	t.Helper()
	if resp, started := call(t, srv, http.MethodPost, "/api/v1/library/tidy-scans", `{}`); resp.StatusCode != http.StatusAccepted {
		t.Fatalf("POST /library/tidy-scans = %d %v", resp.StatusCode, started)
	}
	for deadline := time.Now().Add(10 * time.Second); ; {
		resp, scan := call(t, srv, http.MethodGet, "/api/v1/library/tidy-scans/latest", "")
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("GET /library/tidy-scans/latest = %d %v", resp.StatusCode, scan)
		}
		if scan["status"] != "running" {
			return scan
		}
		if time.Now().After(deadline) {
			t.Fatal("the tidy scan did not end")
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestTidyFindingsExplainThemselvesAndCanBeIgnored(t *testing.T) {
	t.Parallel()
	srv := newAPI(t)
	films := t.TempDir()
	rootID := int(addRootFolder(t, srv, films, "movie"))
	writeFile(t, films, "The Matrix (1999)/The Matrix (1999) Bluray-1080p.mkv")
	if resp, _ := call(t, srv, http.MethodPost, fmt.Sprintf("/api/v1/root-folders/%d/folder-imports", rootID),
		`{"folder":"The Matrix (1999)/The Matrix (1999) Bluray-1080p.mkv","kind":"movie","tmdbId":603}`); resp.StatusCode != http.StatusOK {
		t.Fatalf("import movie = %d", resp.StatusCode)
	}
	writeFile(t, films, "The Matrix (1999)/The.Matrix.1999.720p.avi")

	report := finishedTidyScan(t, srv)["report"].(map[string]any)
	items := report["items"].([]any)
	if len(items) != 1 || report["ignored"] != float64(0) {
		t.Fatalf("report = %v, want the duplicate alone", report)
	}
	duplicate := items[0].(map[string]any)
	if duplicate["keptBecause"] != "library_file" || duplicate["keptMediaFileId"] == nil || duplicate["keptRootFolderId"] != float64(rootID) ||
		duplicate["keptRootPath"] != films || duplicate["unitTitle"] == nil {
		t.Errorf("duplicate = %v, want the library file it is kept against, and why", duplicate)
	}

	if resp, problem := call(t, srv, http.MethodPost, "/api/v1/library/tidy-ignores",
		fmt.Sprintf(`{"items":[{"rootFolderId":%d,"path":"x.mkv","category":"nonsense"}]}`, rootID)); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("POST /library/tidy-ignores with an unknown category = %d %v, want 400", resp.StatusCode, problem)
	}
	ignore := fmt.Sprintf(`{"items":[{"rootFolderId":%d,"path":"The Matrix (1999)/The.Matrix.1999.720p.avi","category":"duplicate","mediaTitle":"The Matrix"}]}`, rootID)
	if resp, ignored := call(t, srv, http.MethodPost, "/api/v1/library/tidy-ignores", ignore); resp.StatusCode != http.StatusOK || ignored["ignored"] != float64(1) {
		t.Fatalf("POST /library/tidy-ignores = %d %v", resp.StatusCode, ignored)
	}
	if _, latest := call(t, srv, http.MethodGet, "/api/v1/library/tidy-scans/latest", ""); latest["report"].(map[string]any)["ignored"] != float64(1) {
		t.Errorf("latest report after ignoring = %v", latest["report"])
	}

	resp, page := call(t, srv, http.MethodGet, "/api/v1/library/tidy-ignores?limit=10", "")
	if resp.StatusCode != http.StatusOK || page["total"] != float64(1) || page["nextCursor"] != nil {
		t.Fatalf("GET /library/tidy-ignores = %d %v", resp.StatusCode, page)
	}
	listed := page["items"].([]any)[0].(map[string]any)
	if listed["path"] != "The Matrix (1999)/The.Matrix.1999.720p.avi" || listed["category"] != "duplicate" || listed["mediaTitle"] != "The Matrix" ||
		listed["rootPath"] != films || listed["ignoredAt"] == nil {
		t.Errorf("ignored finding = %v", listed)
	}
	id := int(listed["id"].(float64))
	if code := status(t, srv, http.MethodDelete, fmt.Sprintf("/api/v1/library/tidy-ignores/%d", id)); code != http.StatusNoContent {
		t.Errorf("DELETE /library/tidy-ignores/%d = %d, want 204", id, code)
	}
	if resp, problem := call(t, srv, http.MethodDelete, fmt.Sprintf("/api/v1/library/tidy-ignores/%d", id), ""); resp.StatusCode != http.StatusNotFound ||
		problem["code"] != "tidy_ignore_not_found" {
		t.Errorf("DELETE of a finding no longer ignored = %d %v, want 404 tidy_ignore_not_found", resp.StatusCode, problem)
	}

	call(t, srv, http.MethodPost, "/api/v1/library/tidy-ignores", ignore)
	if code := status(t, srv, http.MethodDelete, "/api/v1/library/tidy-ignores"); code != http.StatusNoContent {
		t.Errorf("DELETE /library/tidy-ignores = %d, want 204", code)
	}
	if _, page := call(t, srv, http.MethodGet, "/api/v1/library/tidy-ignores", ""); page["total"] != float64(0) {
		t.Errorf("ignored findings after emptying the list = %v", page)
	}
	if report := finishedTidyScan(t, srv)["report"].(map[string]any); len(report["items"].([]any)) != 1 {
		t.Errorf("a scan after emptying the list = %v, want the duplicate back", report)
	}

	resp, deleted := call(t, srv, http.MethodPost, "/api/v1/library/tidy-deletions",
		fmt.Sprintf(`{"items":[{"rootFolderId":%d,"path":"The Matrix (1999)/The Matrix (1999) Bluray-1080p.mkv","mediaFileId":%d,"replacement":{"rootFolderId":%d,"path":"The Matrix (1999)/The.Matrix.1999.720p.avi"}}]}`,
			rootID, int(duplicate["keptMediaFileId"].(float64)), rootID))
	if resp.StatusCode != http.StatusOK || deleted["replaced"] != float64(0) || len(deleted["failed"].([]any)) != 1 {
		t.Errorf("a replacement with no replacing wired = %d %v, want one failure", resp.StatusCode, deleted)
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

func TestRenameRunEndpoints(t *testing.T) {
	t.Parallel()
	srv := newAPI(t)
	films := t.TempDir()
	rootID := addRootFolder(t, srv, films, "movie")
	if resp, _ := call(t, srv, http.MethodPut, "/api/v1/settings/import",
		`{"mode":"copy","naming":{"movieFolder":"{title} ({year})","movieFile":"{title} ({year}) {quality}","seriesFolder":"{title}","seasonFolder":"Season {season:00}","episodeFile":"{title} - S{season:00}E{episode:00}"}}`); resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT /settings/import = %d", resp.StatusCode)
	}
	writeFile(t, films, "Matrix_legacy/matrix.1999.1080p.bluray.mkv")
	if resp, _ := call(t, srv, http.MethodPost, fmt.Sprintf("/api/v1/root-folders/%d/folder-imports", int(rootID)),
		`{"folder":"Matrix_legacy/matrix.1999.1080p.bluray.mkv","kind":"movie","tmdbId":603}`); resp.StatusCode != http.StatusOK {
		t.Fatalf("import movie = %d", resp.StatusCode)
	}

	if resp, latest := call(t, srv, http.MethodGet, "/api/v1/library/rename-runs/latest", ""); resp.StatusCode != http.StatusNotFound || latest["code"] != "rename_run_not_found" {
		t.Fatalf("GET /library/rename-runs/latest before a run = %d %v, want 404", resp.StatusCode, latest)
	}
	if resp, refused := call(t, srv, http.MethodPost, "/api/v1/library/rename-runs", `{"mediaId":999}`); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("POST /library/rename-runs for an unknown media = %d %v, want 404", resp.StatusCode, refused)
	}

	preview := runRename(t, srv, `{"apply":false}`)
	report := preview["report"].(map[string]any)
	if preview["apply"] != false || preview["step"] != "check" || report["ready"] != float64(1) || report["applied"] != false {
		t.Fatalf("preview run = %v, want one file ready, nothing applied", preview)
	}

	applied := runRename(t, srv, `{"apply":true}`)
	if applied["step"] != "rename" || applied["done"] != float64(1) || applied["total"] != float64(1) || applied["renamed"] != float64(1) {
		t.Fatalf("applied run = %v, want 1 of 1 file renamed", applied)
	}
	recent := applied["recent"].([]any)
	if len(recent) != 1 || recent[0].(map[string]any)["status"] != "renamed" || applied["current"] != nil || applied["endedAt"] == nil {
		t.Errorf("applied run = %v, want the file renamed in the recent ones and none current", applied)
	}
	if _, err := os.Stat(filepath.Join(films, "The Matrix (1999)", "The Matrix (1999) Bluray-1080p.mkv")); err != nil {
		t.Errorf("renamed file missing: %v", err)
	}

	stop := fmt.Sprintf("/api/v1/library/rename-runs/%d/stop", int(applied["id"].(float64)))
	if resp, ended := call(t, srv, http.MethodPost, stop, ""); resp.StatusCode != http.StatusAccepted || ended["status"] != "done" || ended["stopping"] != false {
		t.Errorf("POST %s on an ended run = %d %v, want it as it is", stop, resp.StatusCode, ended)
	}
	if resp, refused := call(t, srv, http.MethodPost, "/api/v1/library/rename-runs/999/stop", ""); resp.StatusCode != http.StatusNotFound || refused["code"] != "rename_run_not_found" {
		t.Errorf("POST /library/rename-runs/999/stop = %d %v, want 404", resp.StatusCode, refused)
	}
}

// runRename starts a rename run and reads it until it ends.
func runRename(t *testing.T, srv *httptest.Server, body string) map[string]any {
	t.Helper()
	resp, started := call(t, srv, http.MethodPost, "/api/v1/library/rename-runs", body)
	if resp.StatusCode != http.StatusAccepted || started["status"] != "running" {
		t.Fatalf("POST /library/rename-runs = %d %v", resp.StatusCode, started)
	}
	for deadline := time.Now().Add(10 * time.Second); ; {
		resp, run := call(t, srv, http.MethodGet, "/api/v1/library/rename-runs/latest", "")
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("GET /library/rename-runs/latest = %d %v", resp.StatusCode, run)
		}
		if run["status"] != "running" {
			if run["status"] != "done" || run["id"] != started["id"] {
				t.Fatalf("latest run = %v, want the one started, done", run)
			}

			return run
		}
		if time.Now().After(deadline) {
			t.Fatal("the rename run did not end")
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestTidyDeletionRunEndpoints(t *testing.T) {
	t.Parallel()
	srv := newAPI(t)
	films := t.TempDir()
	rootID := addRootFolder(t, srv, films, "movie")
	writeFile(t, films, "Leftover/leftover.sample.mkv")

	if resp, latest := call(t, srv, http.MethodGet, "/api/v1/library/tidy-deletion-runs/latest", ""); resp.StatusCode != http.StatusNotFound ||
		latest["code"] != "tidy_deletion_not_found" {
		t.Fatalf("GET /library/tidy-deletion-runs/latest before a run = %d %v, want 404", resp.StatusCode, latest)
	}
	body := fmt.Sprintf(`{"items":[{"rootFolderId":%d,"path":"Leftover/leftover.sample.mkv"},{"rootFolderId":999,"path":"Nowhere/gone.mkv"}]}`, int(rootID))
	resp, started := call(t, srv, http.MethodPost, "/api/v1/library/tidy-deletion-runs", body)
	if resp.StatusCode != http.StatusAccepted || started["total"] != float64(2) {
		t.Fatalf("POST /library/tidy-deletion-runs = %d %v", resp.StatusCode, started)
	}
	var run map[string]any
	for deadline := time.Now().Add(10 * time.Second); ; {
		resp, run = call(t, srv, http.MethodGet, "/api/v1/library/tidy-deletion-runs/latest", "")
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("GET /library/tidy-deletion-runs/latest = %d %v", resp.StatusCode, run)
		}
		if run["status"] != "running" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the removal run did not end")
		}
		time.Sleep(20 * time.Millisecond)
	}
	report, _ := run["report"].(map[string]any)
	if run["status"] != "done" || run["done"] != float64(2) || run["deleted"] != float64(1) || run["failed"] != float64(1) || report == nil {
		t.Fatalf("ended run = %v, want one item removed, one failed, and a report", run)
	}
	recent := run["recent"].([]any)
	if len(recent) != 2 || recent[0].(map[string]any)["error"] == nil || recent[1].(map[string]any)["path"] != "Leftover/leftover.sample.mkv" {
		t.Errorf("recent = %v, want the failure first, then the item removed", recent)
	}
	if _, err := os.Stat(filepath.Join(films, "Leftover", "leftover.sample.mkv")); !os.IsNotExist(err) {
		t.Errorf("removed file still there: %v", err)
	}
	stop := fmt.Sprintf("/api/v1/library/tidy-deletion-runs/%d/stop", int(run["id"].(float64)))
	if resp, ended := call(t, srv, http.MethodPost, stop, ""); resp.StatusCode != http.StatusAccepted || ended["status"] != "done" {
		t.Errorf("POST %s on an ended run = %d %v, want it as it is", stop, resp.StatusCode, ended)
	}
	if resp, refused := call(t, srv, http.MethodPost, "/api/v1/library/tidy-deletion-runs/99/stop", ""); resp.StatusCode != http.StatusNotFound {
		t.Errorf("POST /library/tidy-deletion-runs/99/stop = %d %v, want 404", resp.StatusCode, refused)
	}
}
