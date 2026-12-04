package api_test

import (
	"net/http"
	"reflect"
	"strconv"
	"testing"
)

func TestActOnManyGrabsEventsAndBlockedReleases(t *testing.T) {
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

	// Giving up on one and on one that does not exist, sparing the
	// blocklist and the search: each is answered on its own.
	resp, report := call(t, srv, http.MethodPost, "/api/v1/grab-actions", `{"action":"fail","grabIds":[1,42],"blocklist":false,"searchAgain":false}`)
	results, _ := report["results"].([]any)
	if resp.StatusCode != http.StatusOK || len(results) != 2 {
		t.Fatalf("POST grab-actions: status %d, body %v; want two results", resp.StatusCode, report)
	}
	for i, want := range []any{true, false} {
		if result, _ := results[i].(map[string]any); result["done"] != want {
			t.Errorf("result %d = %v, want done %v", i, result, want)
		}
	}
	if problem, _ := results[1].(map[string]any)["problem"].(map[string]any); problem["code"] != "grab_not_found" {
		t.Errorf("the unknown grab is answered %v, want grab_not_found", problem)
	}
	if _, blocklist := call(t, srv, http.MethodGet, "/api/v1/blocked-releases", ""); len(blocklist["items"].([]any)) != 0 {
		t.Errorf("blocklist = %v, want nothing", blocklist)
	}
	_, history := call(t, srv, http.MethodGet, "/api/v1/events?mediaId=1", "")
	events, _ := history["items"].([]any)
	failure, _ := events[0].(map[string]any)["failure"].(map[string]any)
	if want := map[string]any{"blocklisted": false, "searchedAgain": false}; !reflect.DeepEqual(failure, want) {
		t.Errorf("the failure says %v, want %v", failure, want)
	}

	// Forgotten: gone from the activity, not twice.
	if code := status(t, srv, http.MethodDelete, "/api/v1/grabs/1"); code != http.StatusNoContent {
		t.Errorf("DELETE grab: status %d, want 204", code)
	}
	if code := status(t, srv, http.MethodDelete, "/api/v1/grabs/1"); code != http.StatusNotFound {
		t.Errorf("DELETE grab again: status %d, want 404", code)
	}
	if _, grabs := call(t, srv, http.MethodGet, "/api/v1/grabs", ""); len(grabs["items"].([]any)) != 1 {
		t.Errorf("grabs = %v, want the other one", grabs)
	}

	// Events removed one at a time and many at once.
	first := strconv.Itoa(int(events[0].(map[string]any)["id"].(float64)))
	if code := status(t, srv, http.MethodDelete, "/api/v1/events/"+first); code != http.StatusNoContent {
		t.Errorf("DELETE event: status %d, want 204", code)
	}
	if resp, problem := call(t, srv, http.MethodDelete, "/api/v1/events/"+first, ""); resp.StatusCode != http.StatusNotFound || problem["code"] != "event_not_found" {
		t.Errorf("DELETE event again: status %d, body %v; want 404 event_not_found", resp.StatusCode, problem)
	}
	all := make([]string, 0, len(events))
	for _, event := range events[1:] {
		all = append(all, strconv.Itoa(int(event.(map[string]any)["id"].(float64))))
	}
	body := `{"ids":[` + join(all) + `]}`
	if resp, deleted := call(t, srv, http.MethodPost, "/api/v1/event-deletions", body); resp.StatusCode != http.StatusOK || deleted["deleted"] != float64(len(all)) {
		t.Errorf("POST event-deletions: status %d, body %v; want %d", resp.StatusCode, deleted, len(all))
	}

	// Blocked releases removed many at once; the unknown passed over.
	if resp, blocked := call(t, srv, http.MethodPost, "/api/v1/grab-actions", `{"action":"fail","grabIds":[2]}`); resp.StatusCode != http.StatusOK {
		t.Fatalf("give up with the blocklist: status %d, body %v", resp.StatusCode, blocked)
	}
	if resp, deleted := call(t, srv, http.MethodPost, "/api/v1/blocked-release-deletions", `{"ids":[1,42]}`); resp.StatusCode != http.StatusOK || deleted["deleted"] != 1.0 {
		t.Errorf("POST blocked-release-deletions: status %d, body %v; want one", resp.StatusCode, deleted)
	}

	// Followed again (ADR 0061): its client still lists the download of the
	// grab given up on, complete; an unknown grab is said so, and a grab
	// under way is not followed twice.
	resp, report = call(t, srv, http.MethodPost, "/api/v1/grab-actions", `{"action":"follow","grabIds":[2,42]}`)
	results, _ = report["results"].([]any)
	if resp.StatusCode != http.StatusOK || len(results) != 2 || results[0].(map[string]any)["done"] != true {
		t.Fatalf("POST grab-actions follow: status %d, body %v; want the grab followed again", resp.StatusCode, report)
	}
	if problem, _ := results[1].(map[string]any)["problem"].(map[string]any); problem["code"] != "grab_not_found" {
		t.Errorf("following an unknown grab is answered %v, want grab_not_found", problem)
	}
	if _, grab := call(t, srv, http.MethodGet, "/api/v1/grabs/2", ""); grab["status"] != "completed" {
		t.Errorf("the grab followed again = %v, want it completed as its client says", grab)
	}
	_, report = call(t, srv, http.MethodPost, "/api/v1/grab-actions", `{"action":"follow","grabIds":[2]}`)
	results, _ = report["results"].([]any)
	if problem, _ := results[0].(map[string]any)["problem"].(map[string]any); problem["code"] != "grab_not_followable" {
		t.Errorf("following a grab under way is answered %v, want grab_not_followable", problem)
	}
	// Only a stuck grab has its search relaunched (ADR 0066).
	_, report = call(t, srv, http.MethodPost, "/api/v1/grab-actions", `{"action":"relaunch","grabIds":[2]}`)
	results, _ = report["results"].([]any)
	if problem, _ := results[0].(map[string]any)["problem"].(map[string]any); problem["code"] != "grab_not_stuck" {
		t.Errorf("relaunching a grab that is not stuck is answered %v, want grab_not_stuck", problem)
	}

	// What a batch must be.
	for _, bad := range []string{`{"action":"explode","grabIds":[2]}`, `{"action":"forget","grabIds":[]}`} {
		if resp, problem := call(t, srv, http.MethodPost, "/api/v1/grab-actions", bad); resp.StatusCode != http.StatusBadRequest {
			t.Errorf("POST grab-actions %s: status %d, body %v; want 400", bad, resp.StatusCode, problem)
		}
	}
	if resp, problem := call(t, srv, http.MethodPost, "/api/v1/event-deletions", `{"ids":[]}`); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("POST event-deletions with none: status %d, body %v; want 400", resp.StatusCode, problem)
	}
}

func join(values []string) string {
	out := ""
	for i, value := range values {
		if i > 0 {
			out += ","
		}
		out += value
	}

	return out
}
