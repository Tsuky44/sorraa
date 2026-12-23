package discord_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image/png"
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
		EventID: 18423, Event: core.EventImported, At: time.Date(2026, 11, 26, 19, 12, 0, 0, time.UTC), Language: "fr",
		Tone: core.ToneImport, Headline: "Importé", Subject: "Plus belle la vie S03E236", Episode: "Épisode 236",
		Release: "Plus.belle.la.vie.S03E236.FRENCH.1080p.WEB-BYOR @everyone",
		Fields: []core.MessageField{
			{Name: "Qualité", Value: "WEBDL-1080p"},
			{Name: "Fichier", Value: strings.Repeat("dossier/", 10) + "episode.mkv"},
		},
		PosterURL: "https://image.tmdb.org/t/p/w342/poster.jpg",
		Link:      "http://sorraa.lan/media/12",
	}
}

// readMessage reads what Discord is sent: the JSON of payload_json and the
// files, by the name of their part.
func readMessage(t *testing.T, r *http.Request) (map[string]any, map[string][]byte) {
	t.Helper()
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		t.Errorf("the message is not a multipart form: %v", err)

		return nil, nil
	}
	var payload map[string]any
	if err := json.Unmarshal([]byte(r.FormValue("payload_json")), &payload); err != nil {
		t.Errorf("payload_json is not JSON: %q", r.FormValue("payload_json"))
	}
	files := map[string][]byte{}
	for name, headers := range r.MultipartForm.File {
		file, err := headers[0].Open()
		if err != nil {
			t.Fatal(err)
		}
		content, _ := io.ReadAll(file)
		_ = file.Close()
		files[name+":"+headers[0].Filename] = content
	}

	return payload, files
}

func TestSendPostsAnEmbedToTheWebhook(t *testing.T) {
	var got map[string]any
	var files map[string][]byte
	var path string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		got, files = readMessage(t, r)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	err := discord.New(server.Client()).Send(context.Background(), map[string]string{
		discord.KeyWebhookURL: server.URL + "/api/webhooks/123/token", discord.KeyUsername: "sorraa",
	}, message())
	if err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	if path != "/api/webhooks/123/token" {
		t.Errorf("posted to %q", path)
	}
	// Every embed ends with a thin transparent image wider than Discord draws
	// an embed, sent with the message: they all have the same width.
	spacer, err := png.DecodeConfig(bytes.NewReader(files["files[0]:sorraa-width.png"]))
	if err != nil || spacer.Width < 1000 || spacer.Height > 2 {
		t.Errorf("spacer = %+v, %v; want a wide, thin PNG in files[0]", spacer, err)
	}
	if attachments := got["attachments"].([]any); len(attachments) != 1 ||
		attachments[0].(map[string]any)["filename"] != "sorraa-width.png" || attachments[0].(map[string]any)["id"].(float64) != 0 {
		t.Errorf("attachments = %v", attachments)
	}
	if got["username"] != "sorraa" {
		t.Errorf("username = %v", got["username"])
	}
	if parse := got["allowed_mentions"].(map[string]any)["parse"].([]any); len(parse) != 0 {
		t.Errorf("mentions allowed: %v", parse)
	}
	embed := got["embeds"].([]any)[0].(map[string]any)
	t.Logf("embed sent: %v", embed)
	if embed["author"].(map[string]any)["name"] != "Importé" || embed["title"] != "Plus belle la vie S03E236" ||
		embed["url"] != "http://sorraa.lan/media/12" {
		t.Errorf("the event heads the embed, the title links to its page: %v", embed)
	}
	if embed["color"].(float64) != 0xF2994A || embed["timestamp"] != "2026-11-26T19:12:00Z" || embed["footer"].(map[string]any)["text"] != "sorraa" {
		t.Errorf("an import is orange: %v", embed)
	}
	if embed["description"] != "*Épisode 236*\n`Plus.belle.la.vie.S03E236.FRENCH.1080p.WEB-BYOR @everyone`" {
		t.Errorf("description = %q", embed["description"])
	}
	if embed["thumbnail"].(map[string]any)["url"] != "https://image.tmdb.org/t/p/w342/poster.jpg" {
		t.Errorf("thumbnail = %v", embed["thumbnail"])
	}
	if embed["image"].(map[string]any)["url"] != "attachment://sorraa-width.png" {
		t.Errorf("image = %v, want the spacer sent with the message", embed["image"])
	}
	fields := embed["fields"].([]any)
	quality, file := fields[0].(map[string]any), fields[1].(map[string]any)
	if quality["name"] != "Qualité" || quality["inline"] != true || file["inline"] != false {
		t.Errorf("fields = %v: short values go side by side, long ones on their own line", fields)
	}
}

func TestEveryToneHasItsColour(t *testing.T) {
	want := map[core.MessageTone]float64{
		core.ToneRequest: 0xA78BFA, core.ToneGrab: 0xF2C94C, core.ToneImport: 0xF2994A, core.ToneAvailable: 0x4CC38A,
		core.ToneUpgrade: 0x7EA7F6, core.ToneFailure: 0xF4796D, core.ToneHealthProblem: 0xF06BA8, core.ToneHealthRestored: 0x4CC38A,
		core.ToneRename: 0x3FC6B1, core.ToneDelete: 0x9DA1AA, core.ToneTest: 0xE9EAEC,
	}
	for tone, colour := range want {
		var got map[string]any
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			got, _ = readMessage(t, r)
			w.WriteHeader(http.StatusNoContent)
		}))
		health := core.NotificationMessage{Tone: tone, Headline: "Santé", Body: "Un indexeur est en échec : ALPHA"}
		err := discord.New(server.Client()).Send(context.Background(), map[string]string{discord.KeyWebhookURL: server.URL + "/w"}, health)
		server.Close()
		if err != nil {
			t.Fatal(err)
		}
		embed := got["embeds"].([]any)[0].(map[string]any)
		if embed["color"].(float64) != colour {
			t.Errorf("colour of %s = %06X, want %06X", tone, int(embed["color"].(float64)), int(colour))
		}
		if _, ok := embed["author"]; ok || embed["title"] != "Santé" {
			t.Errorf("an event about no title has the event as its title: %v", embed)
		}
	}
}

func TestALiveMessageIsPostedThenChanged(t *testing.T) {
	type call struct {
		method, path, query string
		body                map[string]any
		files               map[string][]byte
	}
	var calls []call
	gone := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		decoded, files := readMessage(t, r)
		calls = append(calls, call{r.Method, r.URL.Path, r.URL.RawQuery, decoded, files})
		switch {
		case gone:
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, `{"message": "Unknown Message", "code": 10008}`)
		case r.Method == http.MethodPost:
			_, _ = io.WriteString(w, `{"id": "1311000000000000042", "channel_id": "9"}`)
		default:
			_, _ = io.WriteString(w, `{"id": "1311000000000000042"}`)
		}
	}))
	defer server.Close()
	client := discord.New(server.Client())
	fields := map[string]string{discord.KeyWebhookURL: server.URL + "/api/webhooks/123/s3cr3t-token?thread_id=77", discord.KeyUsername: "sorraa"}

	grab := message()
	grab.Tone, grab.Headline, grab.LiveKey = core.ToneGrab, "Release prise", "grab-466"
	ref, err := client.SendLive(context.Background(), fields, grab)
	if err != nil || ref != "1311000000000000042" {
		t.Fatalf("SendLive() = %q, %v", ref, err)
	}
	importing := grab
	importing.Tone, importing.Headline, importing.Progress = core.ToneImport, "Téléchargement · 42 %", "████░░░░░░ · 1,7 Go / 4,0 Go · 12 min restantes"
	if err := client.Edit(context.Background(), fields, ref, importing); err != nil {
		t.Fatalf("Edit() error = %v", err)
	}

	if len(calls) != 2 {
		t.Fatalf("calls = %+v", calls)
	}
	if calls[0].method != http.MethodPost || calls[0].path != "/api/webhooks/123/s3cr3t-token" ||
		!strings.Contains(calls[0].query, "wait=true") || !strings.Contains(calls[0].query, "thread_id=77") {
		t.Errorf("the message is posted with wait, in its thread: %+v", calls[0])
	}
	edit := calls[1]
	t.Logf("change sent: %v", edit.body)
	if edit.method != http.MethodPatch || edit.path != "/api/webhooks/123/s3cr3t-token/messages/1311000000000000042" || edit.query != "thread_id=77" {
		t.Errorf("the message is changed where it is: %+v", edit)
	}
	embed := edit.body["embeds"].([]any)[0].(map[string]any)
	if embed["color"].(float64) != 0xF2994A || embed["author"].(map[string]any)["name"] != "Téléchargement · 42 %" ||
		!strings.HasSuffix(embed["description"].(string), "\n████░░░░░░ · 1,7 Go / 4,0 Go · 12 min restantes") {
		t.Errorf("the change turns the message orange with its progress: %v", embed)
	}
	if _, ok := edit.body["username"]; ok {
		t.Errorf("a change does not send the name again: %v", edit.body)
	}
	// A change keeps only the files it lists: it sends the spacer again, so
	// that the message keeps its width.
	if _, ok := edit.files["files[0]:sorraa-width.png"]; !ok || len(edit.body["attachments"].([]any)) != 1 ||
		embed["image"].(map[string]any)["url"] != "attachment://sorraa-width.png" {
		t.Errorf("the change sends the spacer again: files %v, body %v", edit.files, edit.body)
	}

	gone = true
	err = client.Edit(context.Background(), fields, ref, importing)
	if !errors.Is(err, core.ErrNotificationMessageGone) || strings.Contains(err.Error(), "s3cr3t") {
		t.Fatalf("Edit() of a deleted message = %v, want ErrNotificationMessageGone", err)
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
