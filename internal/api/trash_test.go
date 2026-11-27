package api_test

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/Tsuky44/sorraa/internal/fileops"
)

func TestTheTrashIsMeasuredThenEmptiedOnDemand(t *testing.T) {
	t.Parallel()
	srv := newAPI(t)
	root := t.TempDir()
	addRootFolder(t, srv, root)
	// The test clock is 2026-10-09: the day under way goes too when asked.
	for _, file := range []string{"2026-10-08/Old.mkv", "2026-10-09/Today.mkv"} {
		path := filepath.Join(root, fileops.TrashFolder, filepath.FromSlash(file))
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("12345"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	if resp, held := call(t, srv, http.MethodGet, "/api/v1/trash", ""); resp.StatusCode != http.StatusOK || held["files"] != 2.0 || held["bytes"] != 10.0 {
		t.Fatalf("GET /trash: status %d, body %v; want 2 files, 10 bytes", resp.StatusCode, held)
	}
	if resp, freed := call(t, srv, http.MethodDelete, "/api/v1/trash", ""); resp.StatusCode != http.StatusOK || freed["files"] != 2.0 || freed["bytes"] != 10.0 {
		t.Fatalf("DELETE /trash: status %d, body %v; want both files freed", resp.StatusCode, freed)
	}
	if _, err := os.Stat(filepath.Join(root, fileops.TrashFolder)); !os.IsNotExist(err) {
		t.Errorf("the trash folder stays: %v", err)
	}
	if _, held := call(t, srv, http.MethodGet, "/api/v1/trash", ""); held["files"] != 0.0 {
		t.Errorf("GET /trash after emptying = %v, want nothing", held)
	}
}

// A file an import replaced is listed in the trash and put back in the
// place of the one that replaced it, which goes to the trash in its turn
// (ADR 0056).
func TestAFileOfTheTrashIsListedAndPutBack(t *testing.T) {
	t.Parallel()
	srv := newAPI(t)
	root := t.TempDir()
	rootID := addRootFolder(t, srv, root)
	write := func(relative, content string) {
		t.Helper()
		path := filepath.Join(root, filepath.FromSlash(relative))
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	const (
		lesser  = "The Matrix (1999) [FR] - Bluray-1080p.mkv"
		better  = "The Matrix (1999) [FR+EN] - Bluray-2160p.mkv"
		trashed = fileops.TrashFolder + "/2026-10-09/" + better
	)
	// The library holds the 1080p that replaced the 2160p now in the trash.
	write(lesser, "1080")
	write(trashed, "2160p")
	resp, imported := call(t, srv, http.MethodPost, fmt.Sprintf("/api/v1/root-folders/%d/folder-imports", int(rootID)),
		fmt.Sprintf(`{"folder":%q,"kind":"movie","tmdbId":603}`, lesser))
	media, _ := imported["media"].(map[string]any)
	if resp.StatusCode != http.StatusOK || media["id"] == nil {
		t.Fatalf("POST folder-imports = %d %v", resp.StatusCode, imported)
	}
	mediaID := int(media["id"].(float64))

	resp, listed := call(t, srv, http.MethodGet, "/api/v1/trash/files", "")
	items, _ := listed["items"].([]any)
	if resp.StatusCode != http.StatusOK || len(items) != 1 {
		t.Fatalf("GET /trash/files = %d %v; want the one file", resp.StatusCode, listed)
	}
	want := map[string]any{"rootFolderId": rootID, "rootFolder": root, "path": trashed, "day": "2026-10-09", "size": 5.0}
	if !reflect.DeepEqual(items[0], want) {
		t.Errorf("trashed file = %v\nwant %v", items[0], want)
	}

	restore := func(path string, media int) (answer, map[string]any) {
		t.Helper()

		return call(t, srv, http.MethodPost, "/api/v1/trash/restore", fmt.Sprintf(`{"rootFolderId":%d,"path":%q,"mediaId":%d}`, int(rootID), path, media))
	}
	if resp, problem := restore(fileops.TrashFolder+"/2026-10-09/Nothing.mkv", mediaID); resp.StatusCode != http.StatusNotFound || problem["code"] != "trashed_file_not_found" {
		t.Errorf("restore of a file the trash does not hold = %d %v; want 404 trashed_file_not_found", resp.StatusCode, problem)
	}
	if resp, problem := restore(lesser, mediaID); resp.StatusCode != http.StatusNotFound || problem["code"] != "trashed_file_not_found" {
		t.Errorf("restore of a file of the library = %d %v; want 404: only the trash is restored from", resp.StatusCode, problem)
	}
	if resp, problem := restore(trashed, 99); resp.StatusCode != http.StatusNotFound || problem["code"] != "media_not_found" {
		t.Errorf("restore for an unknown media = %d %v; want 404 media_not_found", resp.StatusCode, problem)
	}

	resp, restored := restore(trashed, mediaID)
	displaced := fileops.TrashFolder + "/2026-10-09/" + lesser
	if resp.StatusCode != http.StatusOK || restored["path"] != better || restored["quality"] != "bluray-2160p" ||
		!reflect.DeepEqual(restored["displaced"], []any{displaced}) || len(restored["unitIds"].([]any)) != 1 {
		t.Fatalf("POST /trash/restore = %d %v; want the 2160p back and the 1080p in the trash", resp.StatusCode, restored)
	}
	if content, err := os.ReadFile(filepath.Join(root, better)); err != nil || string(content) != "2160p" {
		t.Errorf("the file put back = %q, %v", content, err)
	}
	if _, err := os.Stat(filepath.Join(root, lesser)); !os.IsNotExist(err) {
		t.Errorf("the file it replaced is still in the library: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(displaced))); err != nil {
		t.Errorf("the file it replaced is not in the trash: %v", err)
	}
	_, after := call(t, srv, http.MethodGet, fmt.Sprintf("/api/v1/media/%d", mediaID), "")
	files, _ := after["files"].([]any)
	if len(files) != 1 {
		t.Fatalf("files of the media = %v, want the one put back", after["files"])
	}
	if file, _ := files[0].(map[string]any); file["path"] != better || file["quality"] != "bluray-2160p" || file["size"] != 5.0 {
		t.Errorf("held file = %v, want the 2160p", file)
	}

	// Putting back is undone the same way.
	if resp, undone := restore(displaced, mediaID); resp.StatusCode != http.StatusOK || undone["path"] != lesser ||
		!reflect.DeepEqual(undone["displaced"], []any{trashed}) {
		t.Errorf("restore of the displaced file = %d %v; want the 1080p back and the 2160p in the trash again", resp.StatusCode, undone)
	}
}
