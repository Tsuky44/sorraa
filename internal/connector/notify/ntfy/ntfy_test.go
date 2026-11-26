package ntfy_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Tsuky44/sorraa/internal/connector/notify/ntfy"
	"github.com/Tsuky44/sorraa/internal/core"
)

func TestSendPublishesToTheTopic(t *testing.T) {
	var got map[string]any
	var auth, path string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth, path = r.Header.Get("Authorization"), r.URL.Path
		body, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(body, &got)
		_, _ = io.WriteString(w, `{"id": "x"}`)
	}))
	defer server.Close()

	fields := map[string]string{
		ntfy.KeyServer: server.URL, ntfy.KeyTopic: "sorraa-films", ntfy.KeyToken: "tk_secret", ntfy.KeyPriority: "2", ntfy.KeyTags: "film, sorraa",
	}
	message := core.NotificationMessage{
		Event: core.EventImported, Tone: core.ToneImport, Title: "Importé : Dune", Body: "Dune.2021", Language: core.LanguageFrench,
		Fields: []core.MessageField{{Name: "Qualité", Value: "Bluray-2160p"}}, PosterURL: "https://image.tmdb.org/p.jpg",
	}
	if err := ntfy.New(server.Client()).Send(context.Background(), fields, message); err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	if path != "/" || auth != "Bearer tk_secret" {
		t.Errorf("called %q with %q", path, auth)
	}
	if got["topic"] != "sorraa-films" || got["title"] != "Importé : Dune" || got["message"] != "Dune.2021\nQualité : Bluray-2160p" ||
		got["priority"].(float64) != 2 || len(got["tags"].([]any)) != 2 || got["attach"] != "https://image.tmdb.org/p.jpg" {
		t.Errorf("request = %v", got)
	}

	t.Run("a failure is urgent", func(t *testing.T) {
		message.Tone = core.ToneFailure
		if err := ntfy.New(server.Client()).Send(context.Background(), fields, message); err != nil {
			t.Fatal(err)
		}
		if got["priority"].(float64) != 4 {
			t.Errorf("priority = %v, want 4", got["priority"])
		}
	})
}

func TestSendSaysWhyNtfyRefused(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = io.WriteString(w, `{"code": 40301, "http": 403, "error": "forbidden"}`)
	}))
	defer server.Close()

	err := ntfy.New(server.Client()).Send(context.Background(), map[string]string{ntfy.KeyServer: server.URL, ntfy.KeyTopic: "t"},
		core.NotificationMessage{Title: "t"})
	if !errors.Is(err, core.ErrNotificationDelivery) || !strings.Contains(err.Error(), "ntfy answered HTTP 403: forbidden") {
		t.Fatalf("error = %v", err)
	}
}
