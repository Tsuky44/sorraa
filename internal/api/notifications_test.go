package api_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestNotificationLifecycleNeverReturnsASecret(t *testing.T) {
	t.Parallel()
	srv := newAPI(t)

	var received []map[string]any
	channel := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &body)
		received = append(received, body)
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(channel.Close)
	address := channel.URL + "/api/webhooks/1/s3cr3t-token"

	_, providers := call(t, srv, http.MethodGet, "/api/v1/notification-providers", "")
	items := providers["items"].([]any)
	discord := items[0].(map[string]any)
	if len(items) != 2 || discord["provider"] != "discord" || discord["category"] != "chat" || discord["wholeHistory"] != false {
		t.Fatalf("GET /notification-providers = %v", providers)
	}
	if field := discord["fields"].([]any)[0].(map[string]any); field["key"] != "webhookUrl" || field["secret"] != true || field["required"] != true {
		t.Errorf("first field of Discord = %v", field)
	}

	t.Run("a draft is tested before it is saved", func(t *testing.T) {
		resp, outcome := call(t, srv, http.MethodPost, "/api/v1/notification-tests",
			`{"draft":{"name":"Salon","provider":"discord","secrets":{"webhookUrl":"`+address+`"}}}`)
		if resp.StatusCode != http.StatusOK || outcome["ok"] != true || len(received) != 1 {
			t.Fatalf("POST /notification-tests: status %d, body %v, %d messages", resp.StatusCode, outcome, len(received))
		}
	})

	resp, created := call(t, srv, http.MethodPost, "/api/v1/notifications",
		`{"name":"Salon","provider":"discord","settings":{"username":"sorraa"},"secrets":{"webhookUrl":"`+address+`"},"events":["imported","grabbed"]}`)
	if resp.StatusCode != http.StatusCreated || resp.Header.Get("Location") != "/api/v1/notifications/1" {
		t.Fatalf("POST /notifications: status %d, body %v", resp.StatusCode, created)
	}
	if encoded, _ := json.Marshal(created); strings.Contains(string(encoded), "s3cr3t") {
		t.Fatalf("the answer holds the address of the webhook: %s", encoded)
	}
	if created["secrets"].([]any)[0] != "webhookUrl" || created["settings"].(map[string]any)["username"] != "sorraa" ||
		len(created["events"].([]any)) != 2 || created["enabled"] != true {
		t.Errorf("POST /notifications body = %v", created)
	}

	resp, replaced := call(t, srv, http.MethodPut, "/api/v1/notifications/1", `{"name":"Salon #films","provider":"discord","enabled":false}`)
	if resp.StatusCode != http.StatusOK || replaced["name"] != "Salon #films" || len(replaced["secrets"].([]any)) != 1 {
		t.Errorf("PUT /notifications/1: status %d, body %v; want the secret kept", resp.StatusCode, replaced)
	}
	resp, outcome := call(t, srv, http.MethodPost, "/api/v1/notifications/1/test", "")
	if resp.StatusCode != http.StatusOK || outcome["ok"] != true || len(received) != 2 {
		t.Errorf("POST /notifications/1/test: status %d, body %v, %d messages", resp.StatusCode, outcome, len(received))
	}
	if _, list := call(t, srv, http.MethodGet, "/api/v1/notifications", ""); len(list["items"].([]any)) != 1 {
		t.Errorf("GET /notifications = %v", list)
	}

	for name, tt := range map[string]struct {
		method, path, body, code string
		status                   int
	}{
		"an unknown service":       {http.MethodPost, "/notifications", `{"name":"b","provider":"fax"}`, "invalid_request", 400},
		"a required secret missed": {http.MethodPost, "/notifications", `{"name":"b","provider":"discord"}`, "invalid_request", 400},
		"an event not for a person": {
			http.MethodPost, "/notifications", `{"name":"b","provider":"discord","secrets":{"webhookUrl":"https://d.example/h"},"events":["searched"]}`,
			"invalid_request", 400,
		},
		"a name taken": {
			http.MethodPost, "/notifications", `{"name":"SALON #FILMS","provider":"discord","secrets":{"webhookUrl":"https://d.example/h"}}`,
			"notification_exists", 409,
		},
		"a change of service":  {http.MethodPut, "/notifications/1", `{"name":"b","provider":"webhook","settings":{"url":"https://h.example"}}`, "invalid_request", 400},
		"an unknown one":       {http.MethodPut, "/notifications/9", `{"name":"b","provider":"discord"}`, "notification_not_found", 404},
		"a test of a draft of": {http.MethodPost, "/notification-tests", `{"draft":{"name":"b","provider":"discord"},"notificationId":9}`, "notification_not_found", 404},
	} {
		if resp, problem := call(t, srv, tt.method, "/api/v1"+tt.path, tt.body); resp.StatusCode != tt.status || problem["code"] != tt.code {
			t.Errorf("%s: status %d, body %v; want %d %s", name, resp.StatusCode, problem, tt.status, tt.code)
		}
	}

	if code := status(t, srv, http.MethodDelete, "/api/v1/notifications/1"); code != http.StatusNoContent {
		t.Errorf("DELETE /notifications/1 status = %d, want 204", code)
	}
	if code := status(t, srv, http.MethodPost, "/api/v1/notifications/1/test"); code != http.StatusNotFound {
		t.Errorf("test of a forgotten notification status = %d, want 404", code)
	}
}

func TestNotificationSamplesShowEachColour(t *testing.T) {
	t.Parallel()
	srv := newAPI(t)

	resp, samples := call(t, srv, http.MethodGet, "/api/v1/notification-samples?language=en", "")
	items, _ := samples["items"].([]any)
	if resp.StatusCode != http.StatusOK || len(items) != 15 {
		t.Fatalf("GET /notification-samples = %d %v, want 15 messages", resp.StatusCode, samples)
	}
	var tones []string
	for _, item := range items {
		tones = append(tones, item.(map[string]any)["tone"].(string))
	}
	if want := "request grab grab import import import import available upgrade failure health_problem health_restored rename delete test"; strings.Join(tones, " ") != want {
		t.Errorf("tones = %v, want %s", tones, want)
	}
	grab := items[1].(map[string]any)
	if grab["subject"] != "Dune : Deuxième partie (2024)" || grab["release"] == nil || len(grab["fields"].([]any)) == 0 ||
		!strings.Contains(grab["link"].(string), "themoviedb.org") {
		t.Errorf("sample of a grab = %v, want its title, release, fields and a link to TMDb", grab)
	}

	if _, french := call(t, srv, http.MethodGet, "/api/v1/notification-samples", ""); french["items"].([]any)[1].(map[string]any)["headline"] != "Release prise" {
		t.Errorf("samples without a language = %v, want French", french["items"].([]any)[1])
	}
}
