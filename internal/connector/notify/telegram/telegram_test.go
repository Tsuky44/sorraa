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
		Headline: "Release prise", Subject: "Tom & Jerry <1940>", Link: "http://sorraa.lan/media/3",
		Release: "Tom.and.Jerry.1940.1080p",
		Fields:  []core.MessageField{{Name: "Indexeur", Value: "ALPHA"}},
	}
}

// bot is a fake bot API that keeps the calls it is made and answers each
// with the message 41.
type bot struct {
	server *httptest.Server
	paths  []string
	bodies []map[string]any
	answer string
	status int
}

func newBot(t *testing.T) *bot {
	t.Helper()
	b := &bot{answer: `{"ok": true, "result": {"message_id": 41}}`, status: http.StatusOK}
	b.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var decoded map[string]any
		_ = json.Unmarshal(body, &decoded)
		b.paths, b.bodies = append(b.paths, r.URL.Path), append(b.bodies, decoded)
		w.WriteHeader(b.status)
		_, _ = io.WriteString(w, b.answer)
	}))
	t.Cleanup(b.server.Close)

	return b
}

func TestSendWritesHTMLThroughTheBot(t *testing.T) {
	b := newBot(t)
	err := telegram.New(b.server.Client(), b.server.URL).Send(context.Background(), map[string]string{
		telegram.KeyBotToken: "123:ABC", telegram.KeyChatID: "-1001234567890", telegram.KeyTopicID: "42", telegram.KeySilent: "true",
	}, message())
	if err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	got := b.bodies[0]
	t.Logf("text sent: %s", got["text"])
	if b.paths[0] != "/bot123:ABC/sendMessage" {
		t.Errorf("path = %q", b.paths[0])
	}
	want := "🟡 <b>Release prise</b>\n<b><a href=\"http://sorraa.lan/media/3\">Tom &amp; Jerry &lt;1940&gt;</a></b>\n" +
		"<code>Tom.and.Jerry.1940.1080p</code>\n<b>Indexeur</b> : ALPHA"
	if got["text"] != want || got["parse_mode"] != "HTML" || got["chat_id"] != "-1001234567890" {
		t.Errorf("request = %v\nwant text %q", got, want)
	}
	if got["message_thread_id"].(float64) != 42 || got["disable_notification"] != true {
		t.Errorf("topic and silence = %v, %v", got["message_thread_id"], got["disable_notification"])
	}
}

func TestEveryToneHasItsMark(t *testing.T) {
	marks := map[core.MessageTone]string{
		core.ToneRequest: "🟣", core.ToneGrab: "🟡", core.ToneImport: "🟠", core.ToneAvailable: "🟢", core.ToneUpgrade: "🔵",
		core.ToneFailure: "🔴", core.ToneHealthProblem: "🚨", core.ToneHealthRestored: "✅", core.ToneRename: "✏️",
		core.ToneDelete: "🗑️", core.ToneTest: "🔔",
	}
	for tone, mark := range marks {
		b := newBot(t)
		err := telegram.New(b.server.Client(), b.server.URL).Send(context.Background(), map[string]string{
			telegram.KeyBotToken: "1:A", telegram.KeyChatID: "1",
		}, core.NotificationMessage{Tone: tone, Headline: "Évènement"})
		if err != nil {
			t.Fatal(err)
		}
		if text := b.bodies[0]["text"].(string); !strings.HasPrefix(text, mark+" <b>Évènement</b>") {
			t.Errorf("%s starts %q, want the mark %s", tone, text, mark)
		}
	}
}

func TestTheMessageOfAGrabIsAPhotoChangedAsItsDownloadMoves(t *testing.T) {
	b := newBot(t)
	client := telegram.New(b.server.Client(), b.server.URL)
	fields := map[string]string{telegram.KeyBotToken: "123:ABC", telegram.KeyChatID: "-100"}
	grab := message()
	grab.PosterURL, grab.LiveKey = "https://image.tmdb.org/t/p/w342/poster.jpg", "grab-466"

	ref, err := client.SendLive(context.Background(), fields, grab)
	if err != nil || ref != "photo:41" {
		t.Fatalf("SendLive() = %q, %v", ref, err)
	}
	if b.paths[0] != "/bot123:ABC/sendPhoto" || b.bodies[0]["photo"] != grab.PosterURL ||
		!strings.HasPrefix(b.bodies[0]["caption"].(string), "🟡 <b>Release prise</b>") {
		t.Fatalf("the poster goes with the message as its caption: %v %v", b.paths, b.bodies[0])
	}

	importing := grab
	importing.Tone, importing.Headline, importing.Progress = core.ToneImport, "Téléchargement · 42 %", "████░░░░░░ · 1,7 Go / 4,0 Go"
	if err := client.Edit(context.Background(), fields, ref, importing); err != nil {
		t.Fatalf("Edit() error = %v", err)
	}
	edit := b.bodies[1]
	t.Logf("caption changed to: %s", edit["caption"])
	if b.paths[1] != "/bot123:ABC/editMessageCaption" || edit["message_id"].(float64) != 41 || edit["chat_id"] != "-100" ||
		!strings.HasPrefix(edit["caption"].(string), "🟠 <b>Téléchargement · 42 %</b>") || !strings.Contains(edit["caption"].(string), "\n████░░░░░░ · 1,7 Go / 4,0 Go\n") {
		t.Errorf("the caption of the photo changes: %v %v", b.paths[1], edit)
	}

	if err := client.Edit(context.Background(), fields, "text:41", importing); err != nil || b.paths[2] != "/bot123:ABC/editMessageText" {
		t.Errorf("a text is changed by editMessageText: %v %v", b.paths, err)
	}

	b.status, b.answer = http.StatusBadRequest, `{"ok": false, "error_code": 400, "description": "Bad Request: message is not modified: specified new message content and reply markup are exactly the same"}`
	if err := client.Edit(context.Background(), fields, ref, importing); err != nil {
		t.Errorf("a change to the same message is no failure: %v", err)
	}
	b.answer = `{"ok": false, "error_code": 400, "description": "Bad Request: message to edit not found"}`
	if err := client.Edit(context.Background(), fields, ref, importing); !errors.Is(err, core.ErrNotificationMessageGone) {
		t.Errorf("a deleted message = %v, want ErrNotificationMessageGone", err)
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
