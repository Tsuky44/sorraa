package api_test

import (
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"
)

// indexerKey is the API key the fake indexer accepts.
const indexerKey = "indexer-test-key"

// fakeIndexer answers the capabilities of a Newznab indexer to a request
// that carries indexerKey, and the Newznab error for wrong credentials
// otherwise.
func fakeIndexer(t *testing.T) *httptest.Server {
	t.Helper()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		file := "../connector/indexer/newznab/testdata/caps.xml"
		if r.URL.Query().Get("apikey") != indexerKey {
			file = "../connector/indexer/newznab/testdata/error_credentials.xml"
		}
		data, err := os.ReadFile(file)
		if err != nil {
			t.Error(err)
		}
		_, _ = w.Write(data)
	}))
	t.Cleanup(srv.Close)

	return srv
}

func TestIndexersLifeCycle(t *testing.T) {
	t.Parallel()
	srv := newAPI(t)
	remote := fakeIndexer(t)

	resp, created := call(t, srv, http.MethodPost, "/api/v1/indexers",
		`{"name":"Usenet","protocol":"newznab","url":"`+remote.URL+`/","apiKey":"wrong-key","dailyLimit":100,"minIntervalSeconds":2,"multiLanguages":["FR"]}`)
	want := map[string]any{
		"id": 1.0, "name": "Usenet", "protocol": "newznab", "url": remote.URL, "hasApiKey": true, "enabled": true,
		"priority": 25.0, "dailyLimit": 100.0, "minIntervalSeconds": 2.0, "multiLanguages": []any{"fr"}, "calls": 0.0,
	}
	if resp.StatusCode != http.StatusCreated || !reflect.DeepEqual(created, want) || resp.Header.Get("Location") != "/api/v1/indexers/1" {
		t.Fatalf("POST: status %d, location %q, body %v\nwant %v", resp.StatusCode, resp.Header.Get("Location"), created, want)
	}

	// The indexer refuses the key: an outcome of the test, not an error.
	resp, failed := call(t, srv, http.MethodPost, "/api/v1/indexers/1/test", "")
	if resp.StatusCode != http.StatusOK || failed["ok"] != false || failed["failure"] != "unauthorized" || failed["detail"] == "" {
		t.Errorf("test with a wrong key: status %d, body %v; want the unauthorized failure", resp.StatusCode, failed)
	}
	if detail, _ := failed["detail"].(string); strings.Contains(detail, "wrong-key") || strings.Contains(detail, remote.URL) {
		t.Errorf("the detail %q carries the key or the URL", detail)
	}

	// The right key, and nothing else changed about it afterwards.
	resp, replaced := call(t, srv, http.MethodPut, "/api/v1/indexers/1",
		`{"name":"Usenet","protocol":"newznab","url":"`+remote.URL+`","apiKey":"`+indexerKey+`","priority":3,"enabled":true}`)
	if resp.StatusCode != http.StatusOK || replaced["priority"] != 3.0 || replaced["hasApiKey"] != true || replaced["calls"] != 1.0 {
		t.Fatalf("PUT: status %d, body %v; want priority 3, a key, and the first test still counted", resp.StatusCode, replaced)
	}
	resp, renamed := call(t, srv, http.MethodPut, "/api/v1/indexers/1", `{"name":"NZB","protocol":"newznab","url":"`+remote.URL+`"}`)
	if resp.StatusCode != http.StatusOK || renamed["name"] != "NZB" || renamed["hasApiKey"] != true {
		t.Fatalf("PUT without a key: status %d, body %v; want the key kept", resp.StatusCode, renamed)
	}

	resp, passed := call(t, srv, http.MethodPost, "/api/v1/indexers/1/test", "")
	wantTest := map[string]any{"ok": true, "server": "NZB Example", "movieSearch": true, "tvSearch": true}
	if resp.StatusCode != http.StatusOK || !reflect.DeepEqual(passed, wantTest) {
		t.Errorf("test with the right key: status %d, body %v; want %v", resp.StatusCode, passed, wantTest)
	}

	// No answer ever shows the key.
	_, list := call(t, srv, http.MethodGet, "/api/v1/indexers", "")
	items, _ := list["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("GET = %v, want the one indexer", list)
	}
	listed, _ := items[0].(map[string]any)
	if listed["calls"] != 2.0 || listed["name"] != "NZB" {
		t.Errorf("GET = %v, want the indexer after 2 calls", listed)
	}
	if _, shown := listed["apiKey"]; shown {
		t.Errorf("GET shows an apiKey field: %v", listed)
	}

	if code := status(t, srv, http.MethodDelete, "/api/v1/indexers/1"); code != http.StatusNoContent {
		t.Errorf("DELETE: status %d, want 204", code)
	}
	if code := status(t, srv, http.MethodPost, "/api/v1/indexers/1/test"); code != http.StatusNotFound {
		t.Errorf("test of the removed indexer: status %d, want 404", code)
	}
}

func TestIndexerProblems(t *testing.T) {
	t.Parallel()
	srv := newAPI(t)

	if resp, created := call(t, srv, http.MethodPost, "/api/v1/indexers", `{"name":"Tracker","protocol":"torznab","url":"http://tracker.example"}`); resp.StatusCode != http.StatusCreated || created["hasApiKey"] != false {
		t.Fatalf("POST: status %d, body %v", resp.StatusCode, created)
	}

	tests := []struct {
		name       string
		method     string
		path       string
		body       string
		wantStatus int
		wantCode   string
	}{
		{"a name already used", http.MethodPost, "/indexers", `{"name":"tracker","protocol":"torznab","url":"http://other.example"}`, http.StatusConflict, "indexer_exists"},
		{"an unknown protocol", http.MethodPost, "/indexers", `{"name":"Feed","protocol":"rss","url":"http://feed.example"}`, http.StatusBadRequest, "invalid_request"},
		{"a URL that holds the key", http.MethodPost, "/indexers", `{"name":"Keyed","protocol":"newznab","url":"http://nzb.example/api?apikey=abc"}`, http.StatusBadRequest, "invalid_request"},
		{"a URL that is not HTTP", http.MethodPost, "/indexers", `{"name":"File","protocol":"newznab","url":"file:///etc/passwd"}`, http.StatusBadRequest, "invalid_request"},
		{"a priority of zero", http.MethodPost, "/indexers", `{"name":"Zero","protocol":"newznab","url":"http://nzb.example","priority":0}`, http.StatusBadRequest, "invalid_request"},
		{"a priority out of range", http.MethodPost, "/indexers", `{"name":"Far","protocol":"newznab","url":"http://nzb.example","priority":51}`, http.StatusBadRequest, "invalid_request"},
		{"a pause too long", http.MethodPost, "/indexers", `{"name":"Slow","protocol":"newznab","url":"http://nzb.example","minIntervalSeconds":999999999999}`, http.StatusBadRequest, "invalid_request"},
		{"an unknown indexer to replace", http.MethodPut, "/indexers/42", `{"name":"X","protocol":"newznab","url":"http://nzb.example"}`, http.StatusNotFound, "indexer_not_found"},
		{"an unknown indexer to test", http.MethodPost, "/indexers/42/test", "", http.StatusNotFound, "indexer_not_found"},
		{"an unknown indexer to remove", http.MethodDelete, "/indexers/42", "", http.StatusNotFound, "indexer_not_found"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			resp, problem := call(t, srv, tt.method, "/api/v1"+tt.path, tt.body)
			if resp.StatusCode != tt.wantStatus || problem["code"] != tt.wantCode {
				t.Errorf("status %d, body %v; want %d %s", resp.StatusCode, problem, tt.wantStatus, tt.wantCode)
			}
			if detail, _ := problem["detail"].(string); strings.Contains(detail, "apikey=abc") {
				t.Errorf("the detail %q quotes a URL that holds a key", detail)
			}
		})
	}
}

func TestIndexerSettingsAreTestedBeforeTheyAreSaved(t *testing.T) {
	t.Parallel()
	srv := newAPI(t)
	remote := fakeIndexer(t)

	// An indexer not declared yet.
	resp, passed := call(t, srv, http.MethodPost, "/api/v1/indexers/test",
		`{"name":"New","protocol":"newznab","url":"`+remote.URL+`","apiKey":"`+indexerKey+`"}`)
	wantTest := map[string]any{"ok": true, "server": "NZB Example", "movieSearch": true, "tvSearch": true}
	if resp.StatusCode != http.StatusOK || !reflect.DeepEqual(passed, wantTest) {
		t.Errorf("test of new settings: status %d, body %v; want %v", resp.StatusCode, passed, wantTest)
	}
	if _, list := call(t, srv, http.MethodGet, "/api/v1/indexers", ""); len(list["items"].([]any)) != 0 {
		t.Errorf("GET after a test = %v, want nothing declared", list["items"])
	}

	// The settings of a declared indexer, tried with its stored key and not
	// saved.
	if resp, created := call(t, srv, http.MethodPost, "/api/v1/indexers",
		`{"name":"Usenet","protocol":"newznab","url":"http://nzb.example","apiKey":"`+indexerKey+`"}`); resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST: status %d, body %v", resp.StatusCode, created)
	}
	resp, passed = call(t, srv, http.MethodPost, "/api/v1/indexers/1/test", `{"name":"Usenet","protocol":"newznab","url":"`+remote.URL+`"}`)
	if resp.StatusCode != http.StatusOK || passed["ok"] != true {
		t.Errorf("test of changed settings: status %d, body %v; want a success with the stored key", resp.StatusCode, passed)
	}
	if _, list := call(t, srv, http.MethodGet, "/api/v1/indexers", ""); list["items"].([]any)[0].(map[string]any)["url"] != "http://nzb.example" {
		t.Errorf("GET after a test = %v, want the address saved before", list["items"])
	}

	tests := []struct {
		name       string
		path       string
		body       string
		wantStatus int
		wantCode   string
	}{
		{"new settings without a body", "/indexers/test", "", http.StatusBadRequest, "invalid_request"},
		{"new settings of an unknown protocol", "/indexers/test", `{"name":"Feed","protocol":"rss","url":"http://feed.example"}`, http.StatusBadRequest, "invalid_request"},
		{"settings of an unknown indexer", "/indexers/42/test", `{"name":"X","protocol":"newznab","url":"http://nzb.example"}`, http.StatusNotFound, "indexer_not_found"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			resp, problem := call(t, srv, http.MethodPost, "/api/v1"+tt.path, tt.body)
			if resp.StatusCode != tt.wantStatus || problem["code"] != tt.wantCode {
				t.Errorf("status %d, body %v; want %d %s", resp.StatusCode, problem, tt.wantStatus, tt.wantCode)
			}
		})
	}
}
