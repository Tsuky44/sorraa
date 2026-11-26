package api_test

import (
	"net"
	"net/http"
	"reflect"
	"strconv"
	"testing"
)

func TestRemoteSharesAreDeclaredListedTestedAndRemoved(t *testing.T) {
	t.Parallel()
	srv := newAPI(t)

	// A port nothing listens on: the test fails the way a dead seedbox does.
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	_ = listener.Close()

	resp, created := call(t, srv, http.MethodPost, "/api/v1/remote-shares",
		`{"name":"Seedbox","protocol":"sftp","host":"127.0.0.1","port":`+strconv.Itoa(port)+`,"username":"me","password":"hunter2"}`)
	want := map[string]any{
		"id": 1.0, "name": "Seedbox", "protocol": "sftp", "host": "127.0.0.1", "port": float64(port), "username": "me",
		"hasPassword": true, "share": "", "hostKey": "",
	}
	if resp.StatusCode != http.StatusCreated || !reflect.DeepEqual(created, want) || resp.Header.Get("Location") != "/api/v1/remote-shares/1" {
		t.Fatalf("POST remote share: status %d, location %q, body %v\nwant %v, the password never returned", resp.StatusCode, resp.Header.Get("Location"), created, want)
	}

	resp, test := call(t, srv, http.MethodPost, "/api/v1/remote-shares/1/test", "")
	if resp.StatusCode != http.StatusOK || test["ok"] != false || test["failure"] != "unreachable" {
		t.Errorf("test of a dead host: status %d, body %v; want 200 with the failure named", resp.StatusCode, test)
	}

	// The password stays when the change does not state one.
	resp, replaced := call(t, srv, http.MethodPut, "/api/v1/remote-shares/1", `{"name":"Seedbox 2","protocol":"sftp","host":"127.0.0.1","port":`+strconv.Itoa(port)+`}`)
	if resp.StatusCode != http.StatusOK || replaced["name"] != "Seedbox 2" || replaced["hasPassword"] != true {
		t.Errorf("PUT: status %d, body %v; want the new name and the password kept", resp.StatusCode, replaced)
	}
	if _, list := call(t, srv, http.MethodGet, "/api/v1/remote-shares", ""); len(list["items"].([]any)) != 1 {
		t.Errorf("GET = %v, want one share", list["items"])
	}

	// A share a path mapping names stays.
	if resp, body := call(t, srv, http.MethodPost, "/api/v1/download-clients", `{"name":"qBit","kind":"qbittorrent","url":"http://127.0.0.1:1"}`); resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST client: status %d, body %v", resp.StatusCode, body)
	}
	resp, mapping := call(t, srv, http.MethodPost, "/api/v1/path-mappings", `{"downloadClientId":1,"remotePath":"/downloads","localPath":"/home/me/files","remoteShareId":1}`)
	if resp.StatusCode != http.StatusCreated || mapping["remoteShareId"] != 1.0 {
		t.Fatalf("POST mapping on a share: status %d, body %v; want it to name the share", resp.StatusCode, mapping)
	}
	if resp, problem := call(t, srv, http.MethodDelete, "/api/v1/remote-shares/1", ""); resp.StatusCode != http.StatusConflict || problem["code"] != "remote_share_in_use" {
		t.Errorf("DELETE of a share in use: status %d, body %v; want 409 remote_share_in_use", resp.StatusCode, problem)
	}
	if code := status(t, srv, http.MethodDelete, "/api/v1/path-mappings/1"); code != http.StatusNoContent {
		t.Fatalf("DELETE mapping: status %d", code)
	}
	if code := status(t, srv, http.MethodDelete, "/api/v1/remote-shares/1"); code != http.StatusNoContent {
		t.Errorf("DELETE: status %d, want 204", code)
	}
}

func TestRemoteShareErrors(t *testing.T) {
	t.Parallel()
	srv := newAPI(t)
	if resp, body := call(t, srv, http.MethodPost, "/api/v1/remote-shares", `{"name":"Box","protocol":"sftp","host":"box.example.net"}`); resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST: status %d, body %v", resp.StatusCode, body)
	}
	tests := []struct {
		name       string
		method     string
		path       string
		body       string
		wantStatus int
		wantCode   string
	}{
		{"a name already used", http.MethodPost, "/remote-shares", `{"name":"Box","protocol":"ftp","host":"other"}`, http.StatusConflict, "remote_share_exists"},
		{"an smb share without its name", http.MethodPost, "/remote-shares", `{"name":"NAS","protocol":"smb","host":"nas"}`, http.StatusBadRequest, "invalid_request"},
		{"an unknown share to test", http.MethodPost, "/remote-shares/42/test", "", http.StatusNotFound, "remote_share_not_found"},
		{"an unknown share to remove", http.MethodDelete, "/remote-shares/42", "", http.StatusNotFound, "remote_share_not_found"},
		{"a mapping on an unknown share", http.MethodPost, "/path-mappings", `{"downloadClientId":1,"remotePath":"/a","localPath":"/b","remoteShareId":42}`, http.StatusNotFound, "remote_share_not_found"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			resp, problem := call(t, srv, tt.method, "/api/v1"+tt.path, tt.body)
			if resp.StatusCode != tt.wantStatus || problem["code"] != tt.wantCode {
				t.Errorf("status %d, body %v; want %d %s", resp.StatusCode, problem, tt.wantStatus, tt.wantCode)
			}
		})
	}
}

func TestRemoteShareSettingsAreTestedBeforeTheyAreSaved(t *testing.T) {
	t.Parallel()
	srv := newAPI(t)

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := strconv.Itoa(listener.Addr().(*net.TCPAddr).Port)
	_ = listener.Close()

	resp, test := call(t, srv, http.MethodPost, "/api/v1/remote-shares/test", `{"name":"New","protocol":"sftp","host":"127.0.0.1","port":`+port+`}`)
	if resp.StatusCode != http.StatusOK || test["ok"] != false || test["failure"] != "unreachable" {
		t.Errorf("test of new settings: status %d, body %v; want 200 with the failure named", resp.StatusCode, test)
	}
	if _, list := call(t, srv, http.MethodGet, "/api/v1/remote-shares", ""); len(list["items"].([]any)) != 0 {
		t.Errorf("GET after a test = %v, want nothing declared", list["items"])
	}

	if resp, body := call(t, srv, http.MethodPost, "/api/v1/remote-shares", `{"name":"Box","protocol":"sftp","host":"box.example.net"}`); resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST: status %d, body %v", resp.StatusCode, body)
	}
	resp, test = call(t, srv, http.MethodPost, "/api/v1/remote-shares/1/test", `{"name":"Box","protocol":"sftp","host":"127.0.0.1","port":`+port+`}`)
	if resp.StatusCode != http.StatusOK || test["failure"] != "unreachable" {
		t.Errorf("test of changed settings: status %d, body %v; want the new host tried", resp.StatusCode, test)
	}
	if _, list := call(t, srv, http.MethodGet, "/api/v1/remote-shares", ""); list["items"].([]any)[0].(map[string]any)["host"] != "box.example.net" {
		t.Errorf("GET after a test = %v, want the host saved before", list["items"])
	}

	for path, want := range map[string]int{"/api/v1/remote-shares/test": http.StatusBadRequest, "/api/v1/remote-shares/42/test": http.StatusNotFound} {
		if resp, problem := call(t, srv, http.MethodPost, path, `{"name":"X","protocol":"nfs","host":"x"}`); resp.StatusCode != want {
			t.Errorf("POST %s: status %d, body %v; want %d", path, resp.StatusCode, problem, want)
		}
	}
}
