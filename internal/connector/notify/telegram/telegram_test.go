package telegram_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Tsuky44/sorraa/internal/connector/notify/telegram"
	"github.com/Tsuky44/sorraa/internal/core"
)

func message() core.NotificationMessage {
	return core.NotificationMessage{
		Event: core.EventGrabbed, Tone: core.ToneGrab, Language: core.LanguageFrench,
		Title:  "Release prise : Tom & Jerry <1940>",
		Body:   "Tom.and.Jerry.1940.1080p",
		Fields: []core.MessageField{{Name: "Source", Value: "C411 → Qbittorrent"}},
	}
}

func TestSendWritesHTMLThroughTheBot(t *testing.T) {
	var got map[string]any
	var path string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		body, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(body, &got)
		_, _ = io.WriteString(w, `{"ok": true, "result": {"message_id": 1}}`)
	}))
	defer server.Close()

	err := telegram.New(server.Client(), server.URL).Send(context.Background(), map[string]string{
		telegram.KeyBotToken: "123:ABC", telegram.KeyChatID: "-1001234567890", telegram.KeyTopicID: "42", telegram.KeySilent: "true",
	}, message())
	if err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	if path != "/bot123:ABC/sendMessage" {
		t.Errorf("path = %q", path)
	}
	want := "<b>Release prise : Tom &amp; Jerry &lt;1940&gt;</b>\nTom.and.Jerry.1940.1080p\n<b>Source</b> : C411 → Qbittorrent"
	if got["text"] != want || got["parse_mode"] != "HTML" || got["chat_id"] != "-1001234567890" {
		t.Errorf("request = %v\nwant text %q", got, want)
	}
	if got["message_thread_id"].(float64) != 42 || got["disable_notification"] != true {
		t.Errorf("topic and silence = %v, %v", got["message_thread_id"], got["disable_notification"])
	}
}

func TestSendSaysWhyTheBotWasRefusedWithoutItsToken(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = io.WriteString(w, `{"ok": false, "error_code": 400, "description": "Bad Request: chat not found"}`)
	}))
	defer server.Close()

	err := telegram.New(server.Client(), server.URL).Send(context.Background(), map[string]string{
		telegram.KeyBotToken: "123:SECRET", telegram.KeyChatID: "1",
	}, message())
	if !errors.Is(err, core.ErrNotificationDelivery) || !strings.Contains(err.Error(), "chat not found") || strings.Contains(err.Error(), "SECRET") {
		t.Fatalf("error = %v", err)
	}
}
