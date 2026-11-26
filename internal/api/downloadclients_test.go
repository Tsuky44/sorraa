package api_test

import (
	"net/http"
	"testing"
)

func TestDownloadClientSettingsAreTestedBeforeTheyAreSaved(t *testing.T) {
	t.Parallel()
	srv := newAPI(t)
	client := newFakeClient(t)

	// A client not declared yet.
	resp, test := call(t, srv, http.MethodPost, "/api/v1/download-clients/test",
		`{"name":"New","kind":"qbittorrent","url":"`+client.URL+`","username":"admin","password":"`+clientPassword+`"}`)
	if resp.StatusCode != http.StatusOK || test["ok"] != true || test["version"] != "v5.0.2" {
		t.Errorf("test of new settings: status %d, body %v; want a success and the version", resp.StatusCode, test)
	}
	if _, list := call(t, srv, http.MethodGet, "/api/v1/download-clients", ""); len(list["items"].([]any)) != 0 {
		t.Errorf("GET after a test = %v, want nothing declared", list["items"])
	}

	// The settings of a declared client, tried with its stored password and
	// not saved.
	if resp, created := call(t, srv, http.MethodPost, "/api/v1/download-clients",
		`{"name":"qBit","kind":"qbittorrent","url":"http://127.0.0.1:1","username":"admin","password":"`+clientPassword+`"}`); resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST: status %d, body %v", resp.StatusCode, created)
	}
	resp, test = call(t, srv, http.MethodPost, "/api/v1/download-clients/1/test", `{"name":"qBit","kind":"qbittorrent","url":"`+client.URL+`","username":"admin"}`)
	if resp.StatusCode != http.StatusOK || test["ok"] != true {
		t.Errorf("test of changed settings: status %d, body %v; want a success with the stored password", resp.StatusCode, test)
	}
	if _, list := call(t, srv, http.MethodGet, "/api/v1/download-clients", ""); list["items"].([]any)[0].(map[string]any)["url"] != "http://127.0.0.1:1" {
		t.Errorf("GET after a test = %v, want the address saved before", list["items"])
	}

	for path, want := range map[string]int{"/api/v1/download-clients/test": http.StatusBadRequest, "/api/v1/download-clients/42/test": http.StatusNotFound} {
		if resp, problem := call(t, srv, http.MethodPost, path, `{"name":"X","kind":"aria2","url":"http://x.example"}`); resp.StatusCode != want {
			t.Errorf("POST %s: status %d, body %v; want %d", path, resp.StatusCode, problem, want)
		}
	}
}
