package gotify_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Tsuky44/sorraa/internal/connector/notify/gotify"
	"github.com/Tsuky44/sorraa/internal/core"
)

func TestSendWritesMarkdownWithTheApplicationToken(t *testing.T) {
	var got map[string]any
	var key, path string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key, path = r.Header.Get("X-Gotify-Key"), r.URL.Path
		body, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(body, &got)
		_, _ = io.WriteString(w, `{"id": 1}`)
	}))
	defer server.Close()

	err := gotify.New(server.Client()).Send(context.Background(), map[string]string{
		gotify.KeyServer: server.URL + "/", gotify.KeyToken: "AppToken", gotify.KeyPriority: "8",
	}, core.NotificationMessage{
		Title: "Importé : Dune", Body: "Dune_2021*", Fields: []core.MessageField{{Name: "Qualité", Value: "Bluray-2160p"}},
		PosterURL: "https://image.tmdb.org/p.jpg",
	})
	if err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	if path != "/message" || key != "AppToken" {
		t.Errorf("called %q with key %q", path, key)
	}
	if got["title"] != "Importé : Dune" || got["message"] != `Dune\_2021\*  `+"\n"+`**Qualité** Bluray-2160p` || got["priority"].(float64) != 8 {
		t.Errorf("request = %v", got)
	}
	extras := got["extras"].(map[string]any)
	if extras["client::display"].(map[string]any)["contentType"] != "text/markdown" ||
		extras["client::notification"].(map[string]any)["bigImageUrl"] != "https://image.tmdb.org/p.jpg" {
		t.Errorf("extras = %v", extras)
	}
}

func TestSendSaysWhyGotifyRefused(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(w, `{"error": "Unauthorized", "errorCode": 401, "errorDescription": "you need to provide a valid access token"}`)
	}))
	defer server.Close()

	err := gotify.New(server.Client()).Send(context.Background(), map[string]string{gotify.KeyServer: server.URL, gotify.KeyToken: "bad"},
		core.NotificationMessage{Title: "t"})
	if !errors.Is(err, core.ErrNotificationDelivery) || !strings.Contains(err.Error(), "valid access token") {
		t.Fatalf("error = %v", err)
	}
}
