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

// server is a fake ntfy server that keeps what it is published.
func server(t *testing.T) (*httptest.Server, *[]map[string]any, *string) {
	t.Helper()
	var published []map[string]any
	var auth string
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			t.Errorf("published to %q, want the root", r.URL.Path)
		}
		auth = r.Header.Get("Authorization")
		body, _ := io.ReadAll(r.Body)
		var decoded map[string]any
		_ = json.Unmarshal(body, &decoded)
		published = append(published, decoded)
		_, _ = io.WriteString(w, `{"id": "x"}`)
	}))
	t.Cleanup(s.Close)

	return s, &published, &auth
}

func TestSendPublishesToTheTopic(t *testing.T) {
	s, published, auth := server(t)
	fields := map[string]string{
		ntfy.KeyServer: s.URL, ntfy.KeyTopic: "sorraa-films", ntfy.KeyToken: "tk_secret", ntfy.KeyTags: "film, sorraa",
	}
	message := core.NotificationMessage{
		Event: core.EventImported, Tone: core.ToneImport, Headline: "Importé", Subject: "Dune (2021)", Release: "Dune.2021",
		Language: core.LanguageFrench, Link: "http://sorraa.lan/media/9",
		Fields: []core.MessageField{{Name: "Qualité", Value: "Bluray-2160p"}}, PosterURL: "https://image.tmdb.org/p.jpg",
	}
	if err := ntfy.New(s.Client()).Send(context.Background(), fields, message); err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	got := (*published)[0]
	t.Logf("published: %v", got)
	if *auth != "Bearer tk_secret" {
		t.Errorf("authorization = %q", *auth)
	}
	tags := got["tags"].([]any)
	if got["topic"] != "sorraa-films" || got["title"] != "Importé · Dune (2021)" || got["message"] != "Dune.2021\nQualité : Bluray-2160p" ||
		got["priority"].(float64) != 3 || got["attach"] != "https://image.tmdb.org/p.jpg" || got["click"] != "http://sorraa.lan/media/9" {
		t.Errorf("request = %v", got)
	}
	if len(tags) != 3 || tags[0] != "orange_circle" || tags[1] != "film" {
		t.Errorf("tags = %v, want the mark of an import first, then those of the connection", tags)
	}
	if _, ok := got["sequence_id"]; ok {
		t.Errorf("a message told once has no sequence id: %v", got)
	}
}

func TestEveryToneHasItsTagAndPriority(t *testing.T) {
	cases := []struct {
		tone     core.MessageTone
		setting  string
		tag      string
		priority float64
	}{
		{core.ToneRequest, "", "purple_circle", 2},
		{core.ToneGrab, "", "yellow_circle", 2},
		{core.ToneImport, "", "orange_circle", 3},
		{core.ToneAvailable, "", "green_circle", 4},
		{core.ToneUpgrade, "", "large_blue_circle", 2},
		{core.ToneFailure, "", "red_circle", 4},
		{core.ToneHealthProblem, "", "rotating_light", 4},
		{core.ToneHealthRestored, "", "white_check_mark", 3},
		{core.ToneRename, "", "pencil2", 1},
		{core.ToneDelete, "", "wastebasket", 2},
		{core.ToneTest, "", "bell", 3},
		// A connection set higher shifts every priority, within 1 to 5.
		{core.ToneAvailable, "5", "green_circle", 5},
		{core.ToneImport, "5", "orange_circle", 5},
		// A connection set lower keeps failures urgent.
		{core.ToneFailure, "1", "red_circle", 4},
		{core.ToneImport, "1", "orange_circle", 1},
	}
	for _, tc := range cases {
		s, published, _ := server(t)
		fields := map[string]string{ntfy.KeyServer: s.URL, ntfy.KeyTopic: "t", ntfy.KeyPriority: tc.setting}
		if err := ntfy.New(s.Client()).Send(context.Background(), fields, core.NotificationMessage{Tone: tc.tone, Headline: "x"}); err != nil {
			t.Fatal(err)
		}
		got := (*published)[0]
		if tags := got["tags"].([]any); tags[0] != tc.tag || got["priority"].(float64) != tc.priority {
			t.Errorf("%s at %q: tags %v, priority %v; want %s, %v", tc.tone, tc.setting, tags, got["priority"], tc.tag, tc.priority)
		}
	}
}

func TestTheNotificationOfAGrabIsReplacedQuietly(t *testing.T) {
	s, published, _ := server(t)
	client := ntfy.New(s.Client())
	fields := map[string]string{ntfy.KeyServer: s.URL, ntfy.KeyTopic: "t"}
	grab := core.NotificationMessage{Tone: core.ToneGrab, Headline: "Release prise", Subject: "Dune (2021)", LiveKey: "grab-466"}

	ref, err := client.SendLive(context.Background(), fields, grab)
	if err != nil || ref != "sorraa-grab-466" {
		t.Fatalf("SendLive() = %q, %v", ref, err)
	}
	importing := grab
	importing.Tone, importing.Headline, importing.Progress = core.ToneImport, "Téléchargement · 42 %", "████░░░░░░"
	if err := client.Edit(context.Background(), fields, ref, importing); err != nil {
		t.Fatal(err)
	}
	failed := grab
	failed.Tone, failed.Headline = core.ToneFailure, "Téléchargement échoué"
	if err := client.Edit(context.Background(), fields, ref, failed); err != nil {
		t.Fatal(err)
	}

	first, change, failure := (*published)[0], (*published)[1], (*published)[2]
	t.Logf("replaced by: %v", change)
	if first["sequence_id"] != "sorraa-grab-466" || change["sequence_id"] != "sorraa-grab-466" || failure["sequence_id"] != "sorraa-grab-466" {
		t.Errorf("every change keeps the sequence id: %v %v %v", first, change, failure)
	}
	if change["title"] != "Téléchargement · 42 % · Dune (2021)" || change["priority"].(float64) != 2 || change["tags"].([]any)[0] != "orange_circle" {
		t.Errorf("a change is quiet and orange: %v", change)
	}
	if failure["priority"].(float64) != 4 {
		t.Errorf("a failure stays urgent: %v", failure)
	}
}

func TestSendSaysWhyNtfyRefused(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = io.WriteString(w, `{"code": 40301, "http": 403, "error": "forbidden"}`)
	}))
	defer s.Close()

	err := ntfy.New(s.Client()).Send(context.Background(), map[string]string{ntfy.KeyServer: s.URL, ntfy.KeyTopic: "t"},
		core.NotificationMessage{Headline: "t"})
	if !errors.Is(err, core.ErrNotificationDelivery) || !strings.Contains(err.Error(), "ntfy answered HTTP 403: forbidden") {
		t.Fatalf("error = %v", err)
	}
}
