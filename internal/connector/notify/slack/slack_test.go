package slack_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Tsuky44/sorraa/internal/connector/notify/slack"
	"github.com/Tsuky44/sorraa/internal/core"
)

func TestSendPostsBlocksToTheWebhook(t *testing.T) {
	var got map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(body, &got)
		_, _ = io.WriteString(w, "ok")
	}))
	defer server.Close()

	err := slack.New(server.Client()).Send(context.Background(), map[string]string{slack.KeyWebhookURL: server.URL + "/services/T/B/x"},
		core.NotificationMessage{
			Title: "Importé : Dune <!channel>", Body: "Dune.2021", Language: core.LanguageFrench,
			Fields: []core.MessageField{{Name: "Qualité", Value: "Bluray-2160p"}}, PosterURL: "https://image.tmdb.org/p.jpg",
		})
	if err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	blocks := got["blocks"].([]any)
	head := blocks[0].(map[string]any)
	if head["text"].(map[string]any)["text"] != "*Importé : Dune &lt;!channel&gt;*\nDune.2021" {
		t.Errorf("section = %v: a mention must not get through", head["text"])
	}
	if head["accessory"].(map[string]any)["image_url"] != "https://image.tmdb.org/p.jpg" {
		t.Errorf("accessory = %v", head["accessory"])
	}
	if fields := blocks[1].(map[string]any)["fields"].([]any); fields[0].(map[string]any)["text"] != "*Qualité*\nBluray-2160p" {
		t.Errorf("fields = %v", fields)
	}
	if fallback := got["text"].(string); !strings.HasPrefix(fallback, "Importé : Dune &lt;!channel&gt;") {
		t.Errorf("fallback text = %q", fallback)
	}
}

func TestSendSaysWhySlackRefused(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = io.WriteString(w, "no_service")
	}))
	defer server.Close()

	err := slack.New(server.Client()).Send(context.Background(), map[string]string{slack.KeyWebhookURL: server.URL + "/services/T/B/s3cr3tpart"},
		core.NotificationMessage{Title: "t"})
	if !errors.Is(err, core.ErrNotificationDelivery) || !strings.Contains(err.Error(), "HTTP 404: no_service") || strings.Contains(err.Error(), "s3cr3t") {
		t.Fatalf("error = %v", err)
	}
}
