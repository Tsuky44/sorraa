package api_test

import (
	"net/http"
	"os"
	"path/filepath"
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
