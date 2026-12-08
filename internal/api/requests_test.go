package api_test

import (
	"net/http"
	"reflect"
	"testing"
)

func TestRequestAFilmThenFollowIt(t *testing.T) {
	t.Parallel()
	srv := newAPI(t)

	resp, created := call(t, srv, http.MethodPost, "/api/v1/requests",
		`{"kind":"movie","tmdbId":603,"requester":{"name":"Ana","ref":"7"}}`)
	if resp.StatusCode != http.StatusCreated || resp.Header.Get("Location") != "/api/v1/requests/1" {
		t.Fatalf("POST /requests: status %d, location %q, body %v; want 201 at /api/v1/requests/1", resp.StatusCode, resp.Header.Get("Location"), created)
	}
	want := map[string]any{
		"id": 1.0, "mediaId": 1.0, "kind": "movie", "tmdbId": 603.0, "state": "pending",
		"requester": map[string]any{"name": "Ana", "ref": "7"}, "createdAt": "2026-10-09T10:00:00Z",
	}
	if !reflect.DeepEqual(created, want) {
		t.Errorf("POST /requests body = %v, want %v", created, want)
	}

	// The title was added to the library by the request.
	if resp, media := call(t, srv, http.MethodGet, "/api/v1/media/1", ""); resp.StatusCode != http.StatusOK || media["title"] != "The Matrix" {
		t.Errorf("GET /media/1: status %d, body %v; want The Matrix", resp.StatusCode, media)
	}

	// Asking again is not an error: the same request comes back.
	resp, again := call(t, srv, http.MethodPost, "/api/v1/requests",
		`{"kind":"movie","tmdbId":603,"requester":{"name":"Ana","ref":"7"}}`)
	if resp.StatusCode != http.StatusOK || again["id"] != 1.0 {
		t.Errorf("POST /requests again: status %d, body %v; want 200 and request 1", resp.StatusCode, again)
	}

	if resp, got := call(t, srv, http.MethodGet, "/api/v1/requests/1", ""); resp.StatusCode != http.StatusOK || !reflect.DeepEqual(got, want) {
		t.Errorf("GET /requests/1: status %d, body %v; want %v", resp.StatusCode, got, want)
	}

	resp, page := call(t, srv, http.MethodGet, "/api/v1/requests?kind=movie&tmdbId=603&requester=7", "")
	if items, _ := page["items"].([]any); resp.StatusCode != http.StatusOK || len(items) != 1 || page["nextCursor"] != nil {
		t.Errorf("GET /requests filtered: status %d, body %v; want the one request", resp.StatusCode, page)
	}
	if _, none := call(t, srv, http.MethodGet, "/api/v1/requests?requester=nobody", ""); len(none["items"].([]any)) != 0 {
		t.Errorf("GET /requests of nobody = %v, want no request", none)
	}

	if code := status(t, srv, http.MethodDelete, "/api/v1/requests/1"); code != http.StatusNoContent {
		t.Errorf("DELETE /requests/1 status = %d, want 204", code)
	}
	if resp, problem := call(t, srv, http.MethodGet, "/api/v1/requests/1", ""); resp.StatusCode != http.StatusNotFound || problem["code"] != "request_not_found" {
		t.Errorf("GET /requests/1 after cancel: status %d, body %v; want 404 request_not_found", resp.StatusCode, problem)
	}
}

func TestRequestSeasonsOfASeries(t *testing.T) {
	t.Parallel()
	srv := newAPI(t)

	resp, created := call(t, srv, http.MethodPost, "/api/v1/requests",
		`{"kind":"series","tmdbId":1396,"seasons":[1],"requester":{"name":"Bo"}}`)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /requests: status %d, body %v", resp.StatusCode, created)
	}
	if want := []any{map[string]any{"number": 1.0, "state": "pending", "episodesHeld": 0.0, "episodesReleased": 1.0, "episodesTotal": 2.0}}; !reflect.DeepEqual(created["seasons"], want) {
		t.Errorf("seasons = %v, want %v", created["seasons"], want)
	}
	if requester := created["requester"].(map[string]any); requester["ref"] != nil {
		t.Errorf("requester = %v, want no reference", requester)
	}

	for name, tt := range map[string]struct {
		body, code string
		status     int
	}{
		"a season the series lacks": {`{"kind":"series","tmdbId":1396,"seasons":[9],"requester":{"name":"Bo"}}`, "invalid_request", 400},
		// The seasons are numbered in an order the series must have (ADR 0070).
		"an episode group the series lacks": {`{"kind":"series","tmdbId":1396,"seasons":[1],"episodeGroupId":"dvd","requester":{"name":"Bo"}}`, "invalid_request", 400},
		"seasons of a film":                 {`{"kind":"movie","tmdbId":603,"seasons":[1],"requester":{"name":"Bo"}}`, "invalid_request", 400},
		"nobody asking":                     {`{"kind":"movie","tmdbId":603,"requester":{"name":" "}}`, "invalid_request", 400},
		"an unknown title":                  {`{"kind":"movie","tmdbId":1,"requester":{"name":"Bo"}}`, "title_not_found", 404},
	} {
		if resp, problem := call(t, srv, http.MethodPost, "/api/v1/requests", tt.body); resp.StatusCode != tt.status || problem["code"] != tt.code {
			t.Errorf("POST /requests, %s: status %d, body %v; want %d %s", name, resp.StatusCode, problem, tt.status, tt.code)
		}
	}
}
