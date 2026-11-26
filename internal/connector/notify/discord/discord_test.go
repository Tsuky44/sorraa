package discord_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/connector/notify/discord"
	"github.com/Tsuky44/sorraa/internal/core"
)

func message() core.NotificationMessage {
	return core.NotificationMessage{
		EventID: 18423, Event: core.EventImported, At: time.Date(2026, 11, 26, 19, 12, 0, 0, time.UTC),
		Tone: core.ToneImport, Title: "Importé : Plus belle la vie · S03E236",
		Body: "Plus.belle.la.vie.S03E236.FRENCH.1080p.WEB-BYOR @everyone",
		Fields: []core.MessageField{
			{Name: "Qualité", Value: "WEB-1080p"},
			{Name: "Fichier", Value: strings.Repeat("dossier/", 10) + "episode.mkv"},
		},
		PosterURL: "https://image.tmdb.org/t/p/w342/poster.jpg",
	}
}

func TestSendPostsAnEmbedToTheWebhook(t *testing.T) {
	var got map[string]any
	var path, contentType string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path, contentType = r.URL.Path, r.Header.Get("Content-Type")
		body, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(body, &got); err != nil {
			t.Errorf("body is not JSON: %s", body)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	err := discord.New(server.Client()).Send(context.Background(), map[string]string{
		discord.KeyWebhookURL: server.URL + "/api/webhooks/123/token", discord.KeyUsername: "sorraa",
	}, message())
	if err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	if path != "/api/webhooks/123/token" || contentType != "application/json" {
		t.Errorf("posted to %q as %q", path, contentType)
	}
	if got["username"] != "sorraa" {
		t.Errorf("username = %v", got["username"])
	}
	if parse := got["allowed_mentions"].(map[string]any)["parse"].([]any); len(parse) != 0 {
		t.Errorf("mentions allowed: %v", parse)
	}
	embed := got["embeds"].([]any)[0].(map[string]any)
	if embed["title"] != "Importé : Plus belle la vie · S03E236" || embed["color"].(float64) != 0x4CC38A ||
		embed["timestamp"] != "2026-11-26T19:12:00Z" || embed["footer"].(map[string]any)["text"] != "sorraa" {
		t.Errorf("embed = %v", embed)
	}
	if embed["thumbnail"].(map[string]any)["url"] != "https://image.tmdb.org/t/p/w342/poster.jpg" {
		t.Errorf("thumbnail = %v", embed["thumbnail"])
	}
	fields := embed["fields"].([]any)
	quality, file := fields[0].(map[string]any), fields[1].(map[string]any)
	if quality["name"] != "Qualité" || quality["inline"] != true || file["inline"] != false {
		t.Errorf("fields = %v: short values go side by side, long ones on their own line", fields)
	}
}

func TestSendSaysWhyDiscordRefusedWithoutTheAddress(t *testing.T) {
	cases := []struct {
		name   string
		status int
		body   string
		want   string
	}{
		{"webhook deleted", http.StatusUnauthorized, `{"message": "Invalid Webhook Token", "code": 50027}`, "Discord answered HTTP 401: Invalid Webhook Token"},
		{"too many messages", http.StatusTooManyRequests, `{"message": "You are being rate limited.", "retry_after": 0.5}`, "HTTP 429"},
		{"an answer that quotes the token", http.StatusBadRequest, `{"message": "bad token s3cr3t-token"}`, "bad token"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tc.status)
				_, _ = io.WriteString(w, tc.body)
			}))
			defer server.Close()
			address := server.URL + "/api/webhooks/123/s3cr3t-token"

			err := discord.New(server.Client()).Send(context.Background(), map[string]string{discord.KeyWebhookURL: address}, message())
			if !errors.Is(err, core.ErrNotificationDelivery) || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want one that says %q", err, tc.want)
			}
			if strings.Contains(err.Error(), "s3cr3t-token") || strings.Contains(err.Error(), server.URL) {
				t.Fatalf("error %q quotes the address of the webhook", err)
			}
		})
	}

	t.Run("no answer", func(t *testing.T) {
		server := httptest.NewServer(http.NotFoundHandler())
		address := server.URL + "/api/webhooks/123/s3cr3t-token"
		server.Close()
		err := discord.New(nil).Send(context.Background(), map[string]string{discord.KeyWebhookURL: address}, message())
		if !errors.Is(err, core.ErrNotificationDelivery) || strings.Contains(err.Error(), "s3cr3t") {
			t.Fatalf("error = %v", err)
		}
	})
}
