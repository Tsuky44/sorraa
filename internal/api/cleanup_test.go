package api_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeSeedbox is a qBittorrent that holds two torrents on the same files, an
// old one and a cross-seed, 400 GiB free, and remembers what it was told to
// delete.
type fakeSeedbox struct {
	*httptest.Server

	mu      sync.Mutex
	deleted []string
	files   string
}

func newFakeSeedbox(t *testing.T) *fakeSeedbox {
	t.Helper()

	f := &fakeSeedbox{}
	// The API tests run at 2026-10-09 10:00 UTC.
	now := time.Date(2026, 10, 9, 10, 0, 0, 0, time.UTC)
	week := 7 * 24 * time.Hour
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v2/auth/login", func(w http.ResponseWriter, r *http.Request) {
		http.SetCookie(w, &http.Cookie{Name: "SID", Value: "s"})
		_, _ = w.Write([]byte("Ok."))
	})
	mux.HandleFunc("GET /api/v2/sync/maindata", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprintf(w, `{"full_update":true,"server_state":{"free_space_on_disk":%d},"torrents":{
			"aaaa":{"name":"Old film","tags":"","category":"films","size":%d,"progress":1,"content_path":"/dl/Old film","added_on":%d,"completion_on":%d,"last_activity":%d},
			"bbbb":{"name":"Old film","tags":"cross-seed","category":"films","size":%d,"progress":1,"content_path":"/dl/Old film","added_on":%d,"completion_on":%d,"last_activity":%d},
			"cccc":{"name":"Fresh film","tags":"","category":"films","size":%d,"progress":1,"content_path":"/dl/Fresh film","added_on":%d,"completion_on":%d,"last_activity":%d}
		}}`,
			int64(400)<<30,
			int64(300)<<30, now.Add(-8*week).Unix(), now.Add(-8*week).Unix(), now.Add(-6*week).Unix(),
			int64(300)<<30, now.Add(-7*week).Unix(), now.Add(-7*week).Unix(), now.Add(-time.Hour).Unix(),
			int64(300)<<30, now.Add(-time.Hour).Unix(), now.Add(-time.Hour).Unix(), now.Unix())
	})
	mux.HandleFunc("GET /api/v2/torrents/files", func(w http.ResponseWriter, r *http.Request) {
		// The old film and its cross-seed hold the same video; the fresh film
		// another one.
		size := int64(300) << 30
		if r.URL.Query().Get("hash") == "cccc" {
			size -= 12345
		}
		_, _ = fmt.Fprintf(w, `[{"name":"%s.mkv","size":%d}]`, r.URL.Query().Get("hash"), size)
	})
	mux.HandleFunc("POST /api/v2/torrents/delete", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.deleted = append(f.deleted, r.FormValue("hashes"))
		f.files = r.FormValue("deleteFiles")
	})
	f.Server = httptest.NewServer(mux)
	t.Cleanup(f.Close)

	return f
}

func TestCleanupRuleLifecycle(t *testing.T) {
	t.Parallel()
	srv := newAPI(t)
	seedbox := newFakeSeedbox(t)

	if resp, created := call(t, srv, http.MethodPost, "/api/v1/download-clients", `{"name":"Seedbox","kind":"qbittorrent","url":"`+seedbox.URL+`"}`); resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /download-clients: status %d, body %v", resp.StatusCode, created)
	}

	body := `{"name":"Seedbox","downloadClientId":1,"intervalMinutes":60,"freeBelowGB":500,"freeTargetGB":600,"minAgeHours":168,"minInactiveHours":72,"crossSeedTag":"cross-seed","keepTags":["keep"]}`
	resp, created := call(t, srv, http.MethodPost, "/api/v1/cleanup-rules", body)
	if resp.StatusCode != http.StatusCreated || resp.Header.Get("Location") != "/api/v1/cleanup-rules/1" {
		t.Fatalf("POST /cleanup-rules: status %d, location %q, body %v; want 201 at /api/v1/cleanup-rules/1", resp.StatusCode, resp.Header.Get("Location"), created)
	}
	// A rule starts as a rehearsal, enabled, and has not run.
	if created["dryRun"] != true || created["enabled"] != true || created["lastRunAt"] != nil || created["freeTargetGB"] != 600.0 {
		t.Errorf("POST /cleanup-rules body = %v, want an enabled dry run that never ran", created)
	}

	resp, plan := call(t, srv, http.MethodPost, "/api/v1/cleanup-rules/1/preview", "")
	if resp.StatusCode != http.StatusOK || plan["triggered"] != true || plan["reached"] != true || plan["freedBytes"] != float64(int64(300)<<30) {
		t.Fatalf("POST /cleanup-rules/1/preview: status %d, body %v; want a triggered plan that frees 300 GiB", resp.StatusCode, plan)
	}
	items := plan["items"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["crossSeeds"] != 1.0 || strings.Join(toStrings(items[0].(map[string]any)["hashes"]), ",") != "aaaa,bbbb" {
		t.Errorf("preview items = %v, want the old film with its cross-seed", items)
	}
	if skipped := plan["skipped"].([]any); len(skipped) != 1 || skipped[0].(map[string]any)["reason"] != "recent" {
		t.Errorf("preview skipped = %v, want the fresh film, too recent", skipped)
	}

	// A dry run removes nothing, and says what it would.
	resp, run := call(t, srv, http.MethodPost, "/api/v1/cleanup-rules/1/run", "")
	if resp.StatusCode != http.StatusOK || run["dryRun"] != true || len(run["items"].([]any)) != 1 {
		t.Fatalf("POST /cleanup-rules/1/run: status %d, body %v; want a dry run with one group", resp.StatusCode, run)
	}
	if len(seedbox.deleted) != 0 {
		t.Fatalf("a dry run deleted %v", seedbox.deleted)
	}

	if resp, replaced := call(t, srv, http.MethodPut, "/api/v1/cleanup-rules/1", strings.Replace(body, `"intervalMinutes"`, `"dryRun":false,"intervalMinutes"`, 1)); resp.StatusCode != http.StatusOK || replaced["dryRun"] != false || replaced["lastRunAt"] == nil {
		t.Fatalf("PUT /cleanup-rules/1: status %d, body %v; want a real rule that kept its last run", resp.StatusCode, replaced)
	}
	resp, run = call(t, srv, http.MethodPost, "/api/v1/cleanup-rules/1/run", "")
	if resp.StatusCode != http.StatusOK || run["dryRun"] != false || run["freedBytes"] != float64(int64(300)<<30) || run["error"] != nil {
		t.Fatalf("POST /cleanup-rules/1/run: status %d, body %v; want a real run that freed 300 GiB", resp.StatusCode, run)
	}
	seedbox.mu.Lock()
	if strings.Join(seedbox.deleted, ";") != "aaaa|bbbb" || seedbox.files != "true" {
		t.Errorf("deleted %v with files %q, want the base and its cross-seed with their files, in one call", seedbox.deleted, seedbox.files)
	}
	seedbox.mu.Unlock()

	resp, page := call(t, srv, http.MethodGet, "/api/v1/cleanup-rules/1/runs", "")
	if runs := page["items"].([]any); resp.StatusCode != http.StatusOK || len(runs) != 2 || runs[0].(map[string]any)["dryRun"] != false {
		t.Errorf("GET /cleanup-rules/1/runs: status %d, body %v; want the two runs, the latest first", resp.StatusCode, page)
	}

	for name, tt := range map[string]struct {
		method, path, body, code string
		status                   int
	}{
		"a target below the threshold": {http.MethodPost, "/cleanup-rules", strings.Replace(strings.Replace(body, `"Seedbox"`, `"B"`, 1), `"freeTargetGB":600`, `"freeTargetGB":100`, 1), "invalid_request", 400},
		"a name taken":                 {http.MethodPost, "/cleanup-rules", strings.Replace(body, `"Seedbox"`, `"SEEDBOX"`, 1), "cleanup_rule_exists", 409},
		"a client that is not there":   {http.MethodPost, "/cleanup-rules", strings.Replace(strings.Replace(body, `"Seedbox"`, `"C"`, 1), `"downloadClientId":1`, `"downloadClientId":9`, 1), "download_client_not_found", 404},
		"an unknown rule to preview":   {http.MethodPost, "/cleanup-rules/9/preview", "", "cleanup_rule_not_found", 404},
		"an unknown rule to run":       {http.MethodPost, "/cleanup-rules/9/run", "", "cleanup_rule_not_found", 404},
		"the runs of an unknown rule":  {http.MethodGet, "/cleanup-rules/9/runs", "", "cleanup_rule_not_found", 404},
	} {
		if resp, problem := call(t, srv, tt.method, "/api/v1"+tt.path, tt.body); resp.StatusCode != tt.status || problem["code"] != tt.code {
			t.Errorf("%s: status %d, body %v; want %d %s", name, resp.StatusCode, problem, tt.status, tt.code)
		}
	}

	if code := status(t, srv, http.MethodDelete, "/api/v1/cleanup-rules/1"); code != http.StatusNoContent {
		t.Errorf("DELETE /cleanup-rules/1 status = %d, want 204", code)
	}
	if code := status(t, srv, http.MethodDelete, "/api/v1/cleanup-rules/1"); code != http.StatusNotFound {
		t.Errorf("DELETE /cleanup-rules/1 twice status = %d, want 404", code)
	}
}

func toStrings(values any) []string {
	var out []string
	for _, value := range values.([]any) {
		out = append(out, value.(string))
	}

	return out
}
