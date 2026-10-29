package api_test

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Tsuky44/sorraa/internal/api"
)

func TestAPIKeysAreMadeShownOnceAndRevoked(t *testing.T) {
	t.Parallel()
	srv := newAPI(t)

	resp, created := call(t, srv, http.MethodPost, "/api/v1/api-keys", `{"name":"MediaHub"}`)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /api-keys status = %d, body %v, want 201", resp.StatusCode, created)
	}
	key, _ := created["key"].(string)
	made, _ := created["apiKey"].(map[string]any)
	if !strings.HasPrefix(key, "srr_") || made["name"] != "MediaHub" || !strings.HasPrefix(key, made["prefix"].(string)) {
		t.Errorf("POST /api-keys body = %v, want the key and its listing", created)
	}

	_, list := call(t, srv, http.MethodGet, "/api/v1/api-keys", "")
	items := list["items"].([]any)
	if len(items) != 1 || strings.Contains(items[0].(map[string]any)["prefix"].(string), key[12:]) {
		t.Errorf("GET /api-keys = %v, want the key without more than its prefix", list)
	}
	for _, c := range []struct {
		body, code string
		status     int
	}{{`{"name":"mediahub"}`, "api_key_exists", 409}, {`{"name":""}`, "invalid_request", 400}} {
		if resp, problem := call(t, srv, http.MethodPost, "/api/v1/api-keys", c.body); resp.StatusCode != c.status || problem["code"] != c.code {
			t.Errorf("POST /api-keys %s: status %d, body %v; want %d %s", c.body, resp.StatusCode, problem, c.status, c.code)
		}
	}

	if resp, problem := call(t, srv, http.MethodPut, "/api/v1/api-access", `{"required":true}`); resp.StatusCode != http.StatusOK {
		t.Errorf("PUT /api-access status = %d, body %v, want 200 with a key made", resp.StatusCode, problem)
	}
	if code := status(t, srv, http.MethodDelete, "/api/v1/api-keys/1"); code != http.StatusNoContent {
		t.Errorf("DELETE /api-keys/1 status = %d, want 204", code)
	}
	if _, access := call(t, srv, http.MethodGet, "/api/v1/api-access", ""); access["required"] != false {
		t.Errorf("GET /api-access = %v, want the requirement released with the last key", access)
	}
	if resp, problem := call(t, srv, http.MethodPut, "/api/v1/api-access", `{"required":true}`); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("PUT /api-access without a key: status %d, body %v, want 400", resp.StatusCode, problem)
	}
}

func TestACallFromAnotherMachineNeedsAKeyWhileKeysAreRequired(t *testing.T) {
	t.Parallel()
	srv, _, services := newAPIWithServices(t)
	handler := api.NewHandler(services, "test", slog.New(slog.NewTextHandler(io.Discard, nil)))

	_, created := call(t, srv, http.MethodPost, "/api/v1/api-keys", `{"name":"MediaHub"}`)
	key := created["key"].(string)

	send := func(remote, path, authorization string) int {
		request := httptest.NewRequest(http.MethodGet, path, nil)
		request.RemoteAddr = remote
		if authorization != "" {
			request.Header.Set("Authorization", authorization)
		}
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)

		return recorder.Code
	}

	if got := send("192.168.1.20:5000", "/api/v1/media", ""); got != http.StatusOK {
		t.Errorf("a remote call while keys are optional: status %d, want 200", got)
	}
	if resp, problem := call(t, srv, http.MethodPut, "/api/v1/api-access", `{"required":true}`); resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT /api-access: %d %v", resp.StatusCode, problem)
	}

	for name, c := range map[string]struct {
		remote, path, authorization string
		want                        int
	}{
		"remote without a key":     {"192.168.1.20:5000", "/api/v1/media", "", http.StatusUnauthorized},
		"remote with a wrong key":  {"192.168.1.20:5000", "/api/v1/media", "Bearer srr_nope", http.StatusUnauthorized},
		"remote with the key":      {"192.168.1.20:5000", "/api/v1/media", "Bearer " + key, http.StatusOK},
		"remote health check":      {"192.168.1.20:5000", "/api/v1/health", "", http.StatusOK},
		"this machine without key": {"127.0.0.1:5000", "/api/v1/media", "", http.StatusOK},
	} {
		if got := send(c.remote, c.path, c.authorization); got != c.want {
			t.Errorf("%s: status %d, want %d", name, got, c.want)
		}
	}
}
