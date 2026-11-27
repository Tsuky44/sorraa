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
			Tone: core.ToneAvailable, Headline: "Disponible", Subject: "Dune <!channel>", Body: "La demande est satisfaite.", Language: core.LanguageFrench,
			Fields: []core.MessageField{{Name: "Qualité", Value: "Bluray-2160p"}}, PosterURL: "https://image.tmdb.org/p.jpg",
			Link: "http://sorraa.lan/media/9",
		})
	if err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	t.Logf("posted: %v", got)
	attachment := got["attachments"].([]any)[0].(map[string]any)
	if attachment["color"] != "#4CC38A" {
		t.Errorf("colour = %v, want the green of a request served", attachment["color"])
	}
	blocks := attachment["blocks"].([]any)
	headline := blocks[0].(map[string]any)["elements"].([]any)[0].(map[string]any)
	if headline["text"] != "*Disponible*" {
		t.Errorf("headline = %v", headline)
	}
	head := blocks[1].(map[string]any)
	if head["text"].(map[string]any)["text"] != "*<http://sorraa.lan/media/9|Dune &lt;!channel&gt;>*\nLa demande est satisfaite." {
		t.Errorf("section = %v: the title links to its page, a mention must not get through", head["text"])
	}
	if head["accessory"].(map[string]any)["image_url"] != "https://image.tmdb.org/p.jpg" {
		t.Errorf("accessory = %v", head["accessory"])
	}
	if fields := blocks[2].(map[string]any)["fields"].([]any); fields[0].(map[string]any)["text"] != "*Qualité*\nBluray-2160p" {
		t.Errorf("fields = %v", fields)
	}
	if text := got["text"].(string); text != "Disponible · Dune &lt;!channel&gt;" {
		t.Errorf("text of the notification = %q", text)
	}
	if fallback := attachment["fallback"].(string); !strings.HasPrefix(fallback, "Disponible · Dune &lt;!channel&gt;\n") {
		t.Errorf("fallback = %q", fallback)
	}
}

func TestSendSaysWhySlackRefused(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = io.WriteString(w, "no_service")
	}))
	defer server.Close()

	err := slack.New(server.Client()).Send(context.Background(), map[string]string{slack.KeyWebhookURL: server.URL + "/services/T/B/s3cr3tpart"},
		core.NotificationMessage{Headline: "t"})
	if !errors.Is(err, core.ErrNotificationDelivery) || !strings.Contains(err.Error(), "HTTP 404: no_service") || strings.Contains(err.Error(), "s3cr3t") {
		t.Fatalf("error = %v", err)
	}
}
