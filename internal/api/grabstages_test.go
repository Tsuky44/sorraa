package api_test

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/Tsuky44/sorraa/internal/app"
)

// The queue of the activity holds a grab from the moment it is sent until it
// is in the library, and says at each step where it stands (ADR 0054).
func TestTheQueueSaysWhereEachGrabStands(t *testing.T) {
	t.Parallel()
	srv, _, services := newAPIWithServices(t)
	indexer := grabIndexer(t)
	client := newFakeClient(t)
	ctx := context.Background()

	library, downloads := filepath.Join(t.TempDir(), "library"), filepath.Join(t.TempDir(), "downloads")
	for _, dir := range []string{library, downloads} {
		if err := os.MkdirAll(dir, 0o750); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(downloads, "the.matrix.1999.1080p.bluray.x264-file.mkv"), []byte("the film"), 0o600); err != nil {
		t.Fatal(err)
	}
	client.contentPath = "/remote/the.matrix.1999.1080p.bluray.x264-file.mkv"
	client.swarm = `"num_seeds":0,"num_complete":2,"num_leechs":3,"availability":0.83,"last_activity":1760000000`
	for _, request := range [][2]string{
		{"/root-folders", `{"path":` + quote(t, library) + `}`},
		{"/media", `{"kind":"movie","tmdbId":603,"rootFolderId":1}`},
		{"/indexers", `{"name":"Tracker","protocol":"torznab","url":"` + indexer.URL + `"}`},
		{"/download-clients", `{"name":"qBit","kind":"qbittorrent","url":"` + client.URL + `","username":"admin","password":"` + clientPassword + `"}`},
	} {
		if resp, body := call(t, srv, http.MethodPost, "/api/v1"+request[0], request[1]); resp.StatusCode != http.StatusCreated {
			t.Fatalf("POST %s: status %d, body %v", request[0], resp.StatusCode, body)
		}
	}
	ids := searchIDs(t, srv)
	if resp, grab := call(t, srv, http.MethodPost, "/api/v1/grabs", `{"releaseId":"`+ids["FILE"]+`"}`); resp.StatusCode != http.StatusCreated {
		t.Fatalf("grab: status %d, body %v", resp.StatusCode, grab)
	}
	tab := func(name string) (map[string]any, []any) {
		t.Helper()

		resp, page := call(t, srv, http.MethodGet, "/api/v1/grabs?tab="+name, "")
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("GET grabs of tab %s: status %d, body %v", name, resp.StatusCode, page)
		}
		items, _ := page["items"].([]any)

		return page, items
	}
	first := func(items []any) map[string]any {
		t.Helper()

		if len(items) != 1 {
			t.Fatalf("items = %v, want the grab alone", items)
		}
		grab, _ := items[0].(map[string]any)

		return grab
	}

	// Just sent, it is in the queue, and its client is asked about it at once.
	_, queue := tab("queue")
	if sent := first(queue); sent["status"] != "sent" || sent["statusSince"] != "2026-10-09T10:00:00Z" || sent["nextCheckAt"] != "2026-10-09T10:00:00Z" {
		t.Errorf("sent grab = %v, want sent since it was taken, asked about at once", sent)
	}
	if _, ended := tab("ended"); len(ended) != 0 {
		t.Errorf("ended grabs = %v, want none", ended)
	}
	if resp, problem := call(t, srv, http.MethodGet, "/api/v1/grabs?tab=queue&active=true", ""); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("GET grabs of a tab, active: status %d, body %v; want 400", resp.StatusCode, problem)
	}

	// One grab is read alone, the way a page that shows it does.
	resp, alone := call(t, srv, http.MethodGet, "/api/v1/grabs/1?watch=true", "")
	if resp.StatusCode != http.StatusOK || alone["id"] != 1.0 || alone["mediaTitle"] != "The Matrix" || alone["nextCheckAt"] == nil {
		t.Errorf("GET grab: status %d, body %v; want the grab, with when it is next asked about", resp.StatusCode, alone)
	}
	if resp, problem := call(t, srv, http.MethodGet, "/api/v1/grabs/42", ""); resp.StatusCode != http.StatusNotFound || problem["code"] != "grab_not_found" {
		t.Errorf("GET unknown grab: status %d, body %v; want 404 grab_not_found", resp.StatusCode, problem)
	}

	// Downloaded: still in the queue, its import waiting for a place, and
	// what the client said of the swarm kept.
	grabs, isGrabs := services.Grabs.(*app.Grabs)
	if !isGrabs {
		t.Fatal("the grab use cases are not *app.Grabs")
	}
	if err := grabs.Track(ctx); err != nil {
		t.Fatalf("Track() error = %v", err)
	}
	page, queue := tab("queue")
	downloaded := first(queue)
	wantJob := map[string]any{"state": "waiting", "attempts": 0.0}
	if downloaded["status"] != "completed" || !reflect.DeepEqual(downloaded["importJob"], wantJob) || downloaded["nextCheckAt"] != nil {
		t.Errorf("downloaded grab = %v, want completed, its import %v, no more asking its client", downloaded, wantJob)
	}
	if downloaded["seeds"] != 0.0 || downloaded["swarmSeeds"] != 2.0 || downloaded["peers"] != 3.0 || downloaded["availability"] != 0.83 ||
		downloaded["lastActivityAt"] != "2025-10-09T08:53:20Z" {
		t.Errorf("downloaded grab = %v, want what the client said of the swarm", downloaded)
	}
	if want := map[string]any{"running": 0.0, "waiting": 1.0, "atOnce": 2.0}; !reflect.DeepEqual(page["imports"], want) {
		t.Errorf("imports = %v, want %v", page["imports"], want)
	}

	// Its import fails for want of a path mapping: it stays in the queue,
	// with why as a code.
	if resp, failed := call(t, srv, http.MethodPost, "/api/v1/grabs/1/import", ""); resp.StatusCode != http.StatusOK {
		t.Fatalf("import: status %d, body %v", resp.StatusCode, failed)
	}
	_, queue = tab("queue")
	if failed := first(queue); failed["status"] != "import_failed" || failed["importFailure"] != "path_not_found" {
		t.Errorf("grab whose import failed = %v, want import_failed for path_not_found", failed)
	}

	// Imported, it leaves the queue for the ended grabs, with no failure.
	if resp, mapping := call(t, srv, http.MethodPost, "/api/v1/path-mappings", `{"downloadClientId":1,"remotePath":"/remote/","localPath":`+quote(t, downloads)+`}`); resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST path mapping: status %d, body %v", resp.StatusCode, mapping)
	}
	if resp, imported := call(t, srv, http.MethodPost, "/api/v1/grabs/1/import", ""); resp.StatusCode != http.StatusOK {
		t.Fatalf("import: status %d, body %v", resp.StatusCode, imported)
	}
	if _, queue := tab("queue"); len(queue) != 0 {
		t.Errorf("queue = %v, want it empty once the grab is imported", queue)
	}
	_, ended := tab("ended")
	if imported := first(ended); imported["status"] != "imported" || imported["importFailure"] != nil || imported["importJob"] != nil {
		t.Errorf("imported grab = %v, want imported, with no failure and no import to come", imported)
	}
}
