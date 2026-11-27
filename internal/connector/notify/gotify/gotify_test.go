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
		Tone: core.ToneImport, Headline: "Importé", Subject: "Dune (2021)", Release: "Dune.2021", Body: "Dune_2021*", Language: core.LanguageFrench,
		Fields: []core.MessageField{{Name: "Qualité", Value: "Bluray-2160p"}}, PosterURL: "https://image.tmdb.org/p.jpg", Link: "http://sorraa.lan/media/9",
	})
	if err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	if path != "/message" || key != "AppToken" {
		t.Errorf("called %q with key %q", path, key)
	}
	t.Logf("sent: %v", got)
	// An import is at 5 for a connection at 5: one set at 8 shifts it by 3.
	if got["title"] != "🟠 Importé · Dune (2021)" || got["message"] != "`Dune.2021`  \n"+`Dune\_2021\*  `+"\n"+`**Qualité** : Bluray-2160p` ||
		got["priority"].(float64) != 8 {
		t.Errorf("request = %v", got)
	}
	extras := got["extras"].(map[string]any)
	notification := extras["client::notification"].(map[string]any)
	if extras["client::display"].(map[string]any)["contentType"] != "text/markdown" || notification["bigImageUrl"] != "https://image.tmdb.org/p.jpg" ||
		notification["click"].(map[string]any)["url"] != "http://sorraa.lan/media/9" {
		t.Errorf("extras = %v", extras)
	}
}

func TestEveryToneHasItsGotifyPriority(t *testing.T) {
	want := map[core.MessageTone]float64{
		core.ToneRequest: 3, core.ToneGrab: 3, core.ToneImport: 5, core.ToneAvailable: 7, core.ToneUpgrade: 3, core.ToneFailure: 8,
		core.ToneHealthProblem: 8, core.ToneHealthRestored: 5, core.ToneRename: 1, core.ToneDelete: 3, core.ToneTest: 5,
	}
	for tone, priority := range want {
		var got map[string]any
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			body, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(body, &got)
		}))
		err := gotify.New(server.Client()).Send(context.Background(), map[string]string{gotify.KeyServer: server.URL, gotify.KeyToken: "t"},
			core.NotificationMessage{Tone: tone, Headline: "x"})
		server.Close()
		if err != nil {
			t.Fatal(err)
		}
		if got["priority"].(float64) != priority {
			t.Errorf("priority of %s = %v, want %v", tone, got["priority"], priority)
		}
	}
}

func TestSendSaysWhyGotifyRefused(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(w, `{"error": "Unauthorized", "errorCode": 401, "errorDescription": "you need to provide a valid access token"}`)
	}))
	defer server.Close()

	err := gotify.New(server.Client()).Send(context.Background(), map[string]string{gotify.KeyServer: server.URL, gotify.KeyToken: "bad"},
		core.NotificationMessage{Headline: "t"})
	if !errors.Is(err, core.ErrNotificationDelivery) || !strings.Contains(err.Error(), "valid access token") {
		t.Fatalf("error = %v", err)
	}
}
