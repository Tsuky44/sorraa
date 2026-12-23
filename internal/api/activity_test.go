package api_test

import (
	"net/http"
	"reflect"
	"testing"
)

// releaseNames lists the releases of a page of the activity.
func releaseNames(page map[string]any) []string {
	items, _ := page["items"].([]any)
	out := make([]string, 0, len(items))
	for _, item := range items {
		row, _ := item.(map[string]any)
		name, _ := row["releaseName"].(string)
		out = append(out, name)
	}

	return out
}

func TestTheActivityIsFilteredOnTheServer(t *testing.T) {
	t.Parallel()
	srv := newAPI(t)
	indexer := grabIndexer(t)
	client := newFakeClient(t)

	for _, setup := range []struct{ path, body string }{
		{"/api/v1/indexers", `{"name":"Tracker","protocol":"torznab","url":"` + indexer.URL + `"}`},
		{"/api/v1/media", `{"kind":"movie","tmdbId":603}`},
		{"/api/v1/download-clients", `{"name":"qBit","kind":"qbittorrent","url":"` + client.URL + `","username":"admin","password":"` + clientPassword + `"}`},
	} {
		if resp, body := call(t, srv, http.MethodPost, setup.path, setup.body); resp.StatusCode != http.StatusCreated {
			t.Fatalf("POST %s: status %d, body %v", setup.path, resp.StatusCode, body)
		}
	}
	ids := searchIDs(t, srv)
	for _, name := range []string{"FILE", "MAGNET"} {
		if resp, body := call(t, srv, http.MethodPost, "/api/v1/grabs", `{"releaseId":"`+ids[name]+`"}`); resp.StatusCode != http.StatusCreated {
			t.Fatalf("grab %s: status %d, body %v", name, resp.StatusCode, body)
		}
	}
	// Given up on, blocklisted, not searched again.
	if resp, body := call(t, srv, http.MethodPost, "/api/v1/grab-actions", `{"action":"fail","grabIds":[1],"searchAgain":false}`); resp.StatusCode != http.StatusOK {
		t.Fatalf("give up: status %d, body %v", resp.StatusCode, body)
	}
	file, magnet := "The.Matrix.1999.1080p.BluRay.x264-FILE", "The.Matrix.1999.1080p.BluRay.x264-MAGNET"

	// The history: what the criteria keep, how many, and how many each kind
	// would keep with the other criteria.
	for _, tc := range []struct {
		query string
		want  []string
		kinds []any
	}{
		{
			query: "kind=download_failed", want: []string{file},
			kinds: []any{map[string]any{"kind": "grabbed", "count": 2.0}, map[string]any{"kind": "download_failed", "count": 1.0}},
		},
		{
			query: "q=-file&indexer=Tracker&downloadClient=qBit", want: []string{file, file},
			kinds: []any{map[string]any{"kind": "download_failed", "count": 1.0}, map[string]any{"kind": "grabbed", "count": 1.0}},
		},
		{query: "mediaKind=series", want: []string{}, kinds: []any{}},
		{query: "since=2026-10-10T00:00:00Z", want: []string{}, kinds: []any{}},
		{
			query: "withinDays=1&kind=grabbed", want: []string{magnet, file},
			kinds: []any{map[string]any{"kind": "grabbed", "count": 2.0}, map[string]any{"kind": "download_failed", "count": 1.0}},
		},
	} {
		resp, page := call(t, srv, http.MethodGet, "/api/v1/events?"+tc.query, "")
		if got := releaseNames(page); resp.StatusCode != http.StatusOK || !reflect.DeepEqual(got, tc.want) || page["total"] != float64(len(tc.want)) {
			t.Errorf("GET /events?%s = %d %v (total %v), want %v", tc.query, resp.StatusCode, got, page["total"], tc.want)
		}
		if !reflect.DeepEqual(page["kinds"], tc.kinds) {
			t.Errorf("GET /events?%s kinds = %v, want %v", tc.query, page["kinds"], tc.kinds)
		}
	}
	// A next page says no counts.
	_, first := call(t, srv, http.MethodGet, "/api/v1/events?kind=grabbed&limit=1", "")
	cursor, _ := first["nextCursor"].(string)
	_, next := call(t, srv, http.MethodGet, "/api/v1/events?kind=grabbed&limit=1&cursor="+cursor, "")
	if got := releaseNames(next); !reflect.DeepEqual(got, []string{file}) || next["total"] != nil || next["kinds"] != nil {
		t.Errorf("next page of the grabs = %v (total %v, kinds %v), want the first grab without counts", got, next["total"], next["kinds"])
	}

	// The grabs: the queue or the ended, by status.
	for _, tc := range []struct {
		query    string
		want     []string
		statuses []any
	}{
		{query: "ended=true", want: []string{file}, statuses: []any{map[string]any{"status": "failed", "count": 1.0}}},
		{query: "active=true&status=sent", want: []string{magnet}, statuses: []any{map[string]any{"status": "sent", "count": 1.0}}},
		{
			query: "q=matrix&indexer=Tracker", want: []string{magnet, file},
			statuses: []any{map[string]any{"status": "failed", "count": 1.0}, map[string]any{"status": "sent", "count": 1.0}},
		},
	} {
		resp, page := call(t, srv, http.MethodGet, "/api/v1/grabs?"+tc.query, "")
		if got := releaseNames(page); resp.StatusCode != http.StatusOK || !reflect.DeepEqual(got, tc.want) || page["total"] != float64(len(tc.want)) {
			t.Errorf("GET /grabs?%s = %d %v (total %v), want %v", tc.query, resp.StatusCode, got, page["total"], tc.want)
		}
		if !reflect.DeepEqual(page["statuses"], tc.statuses) {
			t.Errorf("GET /grabs?%s statuses = %v, want %v", tc.query, page["statuses"], tc.statuses)
		}
	}

	// The blocklist.
	if _, page := call(t, srv, http.MethodGet, "/api/v1/blocked-releases?q=FILE&mediaKind=movie", ""); !reflect.DeepEqual(releaseNames(page), []string{file}) || page["total"] != 1.0 {
		t.Errorf("GET /blocked-releases?q=FILE = %v (total %v), want the release given up on", releaseNames(page), page["total"])
	}
	if _, page := call(t, srv, http.MethodGet, "/api/v1/blocked-releases?indexer=Other", ""); len(releaseNames(page)) != 0 || page["total"] != 0.0 {
		t.Errorf("GET /blocked-releases?indexer=Other = %v (total %v), want none", releaseNames(page), page["total"])
	}

	// What makes no sense.
	for _, path := range []string{
		"/api/v1/grabs?active=true&ended=true", "/api/v1/grabs?status=lost", "/api/v1/events?kind=request_changed",
		"/api/v1/events?since=2026-10-10T00:00:00Z&until=2026-10-09T00:00:00Z", "/api/v1/events?withinDays=0", "/api/v1/events?indexer=",
	} {
		if resp, problem := call(t, srv, http.MethodGet, path, ""); resp.StatusCode != http.StatusBadRequest || problem["code"] != "invalid_request" {
			t.Errorf("GET %s = %d %v, want 400 invalid_request", path, resp.StatusCode, problem)
		}
	}
}

func TestActivityFiltersAreKeptPerTab(t *testing.T) {
	t.Parallel()
	srv := newAPI(t)
	body := `{"tab":"history","name":"Échecs sur ALPHA","criteria":{"kind":["download_failed","import_failed"],"indexer":["ALPHA"],"withinDays":7}}`

	resp, saved := call(t, srv, http.MethodPost, "/api/v1/activity-filters", body)
	if resp.StatusCode != http.StatusCreated || resp.Header.Get("Location") != "/api/v1/activity-filters/1" {
		t.Fatalf("POST /activity-filters = %d %v (Location %q)", resp.StatusCode, saved, resp.Header.Get("Location"))
	}
	want := map[string]any{
		"id": 1.0, "tab": "history", "name": "Échecs sur ALPHA",
		"criteria": map[string]any{"kind": []any{"download_failed", "import_failed"}, "indexer": []any{"ALPHA"}, "withinDays": 7.0},
	}
	if !reflect.DeepEqual(saved, want) {
		t.Errorf("saved filter =\n%v\nwant\n%v", saved, want)
	}

	if resp, problem := call(t, srv, http.MethodPost, "/api/v1/activity-filters", `{"tab":"history","name":"ÉCHECS SUR alpha","criteria":{}}`); resp.StatusCode != http.StatusConflict || problem["code"] != "activity_filter_exists" {
		t.Errorf("a second filter of that name in the tab = %d %v, want 409 activity_filter_exists", resp.StatusCode, problem)
	}
	if resp, queue := call(t, srv, http.MethodPost, "/api/v1/activity-filters", `{"tab":"queue","name":"Échecs sur ALPHA","criteria":{"status":["stalled"]}}`); resp.StatusCode != http.StatusCreated {
		t.Errorf("the same name in another tab = %d %v, want 201", resp.StatusCode, queue)
	}
	for _, bad := range []string{
		`{"tab":"history","name":"Bloquées","criteria":{"status":["stalled"]}}`,
		`{"tab":"blocklist","name":"Client","criteria":{"downloadClient":["qBit"]}}`,
		`{"tab":"calendar","name":"x","criteria":{}}`,
	} {
		if resp, problem := call(t, srv, http.MethodPost, "/api/v1/activity-filters", bad); resp.StatusCode != http.StatusBadRequest {
			t.Errorf("POST /activity-filters %s = %d %v, want 400", bad, resp.StatusCode, problem)
		}
	}

	resp, replaced := call(t, srv, http.MethodPut, "/api/v1/activity-filters/1", `{"tab":"history","name":"Imports","criteria":{"kind":["imported"]}}`)
	if resp.StatusCode != http.StatusOK || replaced["name"] != "Imports" {
		t.Errorf("PUT /activity-filters/1 = %d %v", resp.StatusCode, replaced)
	}
	_, listed := call(t, srv, http.MethodGet, "/api/v1/activity-filters?tab=history", "")
	if items, _ := listed["items"].([]any); len(items) != 1 || !reflect.DeepEqual(items[0], replaced) {
		t.Errorf("GET /activity-filters?tab=history = %v, want the replaced filter", listed)
	}
	if _, all := call(t, srv, http.MethodGet, "/api/v1/activity-filters", ""); len(all["items"].([]any)) != 2 {
		t.Errorf("GET /activity-filters = %v, want both tabs", all)
	}

	if code := status(t, srv, http.MethodDelete, "/api/v1/activity-filters/1"); code != http.StatusNoContent {
		t.Errorf("DELETE /activity-filters/1 = %d, want 204", code)
	}
	if resp, problem := call(t, srv, http.MethodDelete, "/api/v1/activity-filters/1", ""); resp.StatusCode != http.StatusNotFound || problem["code"] != "activity_filter_not_found" {
		t.Errorf("second DELETE = %d %v, want 404 activity_filter_not_found", resp.StatusCode, problem)
	}
}
