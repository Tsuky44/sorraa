package api_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/Tsuky44/sorraa/internal/core"
)

func TestWebhookLifecycle(t *testing.T) {
	t.Parallel()
	srv := newAPI(t)

	resp, created := call(t, srv, http.MethodPost, "/api/v1/webhooks",
		`{"name":"MediaHub","url":"https://onyx.example/hook","secret":"s3cret","events":["imported","grabbed"]}`)
	if resp.StatusCode != http.StatusCreated || resp.Header.Get("Location") != "/api/v1/webhooks/1" {
		t.Fatalf("POST /webhooks: status %d, location %q, body %v; want 201 at /api/v1/webhooks/1", resp.StatusCode, resp.Header.Get("Location"), created)
	}
	want := map[string]any{
		"id": 1.0, "name": "MediaHub", "url": "https://onyx.example/hook", "hasSecret": true, "enabled": true,
		"events": []any{"grabbed", "imported"},
	}
	if !reflect.DeepEqual(created, want) {
		t.Errorf("POST /webhooks body = %v, want %v (and no secret)", created, want)
	}

	resp, replaced := call(t, srv, http.MethodPut, "/api/v1/webhooks/1", `{"name":"Onyx","url":"https://onyx.example/hook","enabled":false}`)
	if resp.StatusCode != http.StatusOK || replaced["name"] != "Onyx" || replaced["enabled"] != false || replaced["hasSecret"] != true {
		t.Errorf("PUT /webhooks/1: status %d, body %v; want the changes with the secret kept", resp.StatusCode, replaced)
	}
	if _, list := call(t, srv, http.MethodGet, "/api/v1/webhooks", ""); len(list["items"].([]any)) != 1 {
		t.Errorf("GET /webhooks = %v, want the one webhook", list)
	}

	for name, tt := range map[string]struct {
		method, path, body, code string
		status                   int
	}{
		"no secret to declare":   {http.MethodPost, "/webhooks", `{"name":"b","url":"https://b.example"}`, "invalid_request", 400},
		"credentials in the url": {http.MethodPost, "/webhooks", `{"name":"b","url":"https://u:p@b.example","secret":"x"}`, "invalid_request", 400},
		"an unknown event":       {http.MethodPost, "/webhooks", `{"name":"b","url":"https://b.example","secret":"x","events":["exploded"]}`, "invalid_request", 400},
		"a name taken":           {http.MethodPost, "/webhooks", `{"name":"ONYX","url":"https://b.example","secret":"x"}`, "webhook_exists", 409},
		"an unknown webhook":     {http.MethodPut, "/webhooks/9", `{"name":"b","url":"https://b.example"}`, "webhook_not_found", 404},
	} {
		if resp, problem := call(t, srv, tt.method, "/api/v1"+tt.path, tt.body); resp.StatusCode != tt.status || problem["code"] != tt.code {
			t.Errorf("%s: status %d, body %v; want %d %s", name, resp.StatusCode, problem, tt.status, tt.code)
		}
	}

	if code := status(t, srv, http.MethodDelete, "/api/v1/webhooks/1"); code != http.StatusNoContent {
		t.Errorf("DELETE /webhooks/1 status = %d, want 204", code)
	}
	if code := status(t, srv, http.MethodDelete, "/api/v1/webhooks/1"); code != http.StatusNotFound {
		t.Errorf("DELETE /webhooks/1 twice status = %d, want 404", code)
	}
}

func TestWebhookTestReachesTheReceiverSigned(t *testing.T) {
	t.Parallel()
	srv := newAPI(t)

	var event, signature, timestamp, body string
	receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		event, signature, timestamp, body = r.Header.Get("X-Sorraa-Event"), r.Header.Get("X-Sorraa-Signature"), r.Header.Get("X-Sorraa-Timestamp"), string(raw)
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(receiver.Close)

	if resp, created := call(t, srv, http.MethodPost, "/api/v1/webhooks", `{"name":"local","url":"`+receiver.URL+`","secret":"s3cret"}`); resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /webhooks: status %d, body %v", resp.StatusCode, created)
	}

	resp, outcome := call(t, srv, http.MethodPost, "/api/v1/webhooks/1/test", "")
	if resp.StatusCode != http.StatusOK || outcome["ok"] != true {
		t.Fatalf("POST /webhooks/1/test: status %d, body %v; want ok", resp.StatusCode, outcome)
	}
	at, _ := strconv.ParseInt(timestamp, 10, 64)
	if event != "test" || signature != core.SignWebhook("s3cret", at, []byte(body)) || !strings.Contains(body, `"event":"test"`) {
		t.Errorf("receiver got event %q, signature %q, body %q; want a signed test", event, signature, body)
	}

	// A receiver that has gone is an outcome, not an error.
	receiver.Close()
	resp, outcome = call(t, srv, http.MethodPost, "/api/v1/webhooks/1/test", "")
	if resp.StatusCode != http.StatusOK || outcome["ok"] != false || outcome["detail"] == nil {
		t.Errorf("POST /webhooks/1/test of a gone receiver: status %d, body %v; want ok false with a detail", resp.StatusCode, outcome)
	}
	if detail, _ := outcome["detail"].(string); strings.Contains(detail, "127.0.0.1") {
		t.Errorf("detail %q quotes the address", detail)
	}
}

func TestWebhookTestOfSettingsNotSaved(t *testing.T) {
	t.Parallel()
	srv := newAPI(t)

	var path, signature, timestamp, body string
	receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		path, signature, timestamp, body = r.URL.Path, r.Header.Get("X-Sorraa-Signature"), r.Header.Get("X-Sorraa-Timestamp"), string(raw)
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(receiver.Close)
	signedWith := func(secret string) bool {
		at, _ := strconv.ParseInt(timestamp, 10, 64)

		return signature == core.SignWebhook(secret, at, []byte(body))
	}

	resp, outcome := call(t, srv, http.MethodPost, "/api/v1/webhooks/test", `{"name":"MediaHub","url":"`+receiver.URL+`/new","secret":"n3w"}`)
	if resp.StatusCode != http.StatusOK || outcome["ok"] != true || path != "/new" || !signedWith("n3w") {
		t.Errorf("POST /webhooks/test: status %d, body %v, receiver got %q; want ok, signed with the secret typed", resp.StatusCode, outcome, path)
	}
	if _, list := call(t, srv, http.MethodGet, "/api/v1/webhooks", ""); len(list["items"].([]any)) != 0 {
		t.Errorf("GET /webhooks after a test = %v, want nothing saved", list)
	}

	if resp, created := call(t, srv, http.MethodPost, "/api/v1/webhooks", `{"name":"local","url":"`+receiver.URL+`/saved","secret":"s3cret"}`); resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /webhooks: status %d, body %v", resp.StatusCode, created)
	}
	resp, outcome = call(t, srv, http.MethodPost, "/api/v1/webhooks/1/test", `{"name":"local","url":"`+receiver.URL+`/moved"}`)
	if resp.StatusCode != http.StatusOK || outcome["ok"] != true || path != "/moved" || !signedWith("s3cret") {
		t.Errorf("POST /webhooks/1/test with a body: status %d, body %v, receiver got %q; want ok at the address typed, signed with the stored secret", resp.StatusCode, outcome, path)
	}
	if _, saved := call(t, srv, http.MethodGet, "/api/v1/webhooks", ""); saved["items"].([]any)[0].(map[string]any)["url"] != receiver.URL+"/saved" {
		t.Errorf("GET /webhooks after a test = %v, want the address saved untouched", saved)
	}

	for name, tt := range map[string]struct {
		path, body, code string
		status           int
	}{
		"a new webhook without a body":     {"/webhooks/test", "", "invalid_request", 400},
		"a new webhook without a secret":   {"/webhooks/test", `{"name":"b","url":"https://b.example"}`, "invalid_request", 400},
		"credentials in the address":       {"/webhooks/test", `{"name":"b","url":"https://u:p@b.example","secret":"x"}`, "invalid_request", 400},
		"an unknown webhook with settings": {"/webhooks/9/test", `{"name":"b","url":"https://b.example"}`, "webhook_not_found", 404},
	} {
		if resp, problem := call(t, srv, http.MethodPost, "/api/v1"+tt.path, tt.body); resp.StatusCode != tt.status || problem["code"] != tt.code {
			t.Errorf("%s: status %d, body %v; want %d %s", name, resp.StatusCode, problem, tt.status, tt.code)
		}
	}
}
