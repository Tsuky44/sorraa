package pushover_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/connector/notify/pushover"
	"github.com/Tsuky44/sorraa/internal/core"
)

func TestSendPostsAForm(t *testing.T) {
	var got url.Values
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		got, _ = url.ParseQuery(string(body))
		_, _ = io.WriteString(w, `{"status": 1, "request": "r"}`)
	}))
	defer server.Close()

	err := pushover.New(server.Client(), server.URL).Send(context.Background(), map[string]string{
		pushover.KeyUserKey: "user", pushover.KeyAppToken: "app", pushover.KeyDevices: "phone, tablet", pushover.KeySound: "magic",
	}, core.NotificationMessage{
		Tone: core.ToneImport, Headline: "Importé", Subject: "Tom & Jerry", Release: "Tom.and.Jerry", Language: core.LanguageFrench,
		Fields: []core.MessageField{{Name: "Qualité", Value: "<HD>"}}, At: time.Unix(1795720320, 0), Link: "http://sorraa.lan/media/3",
	})
	if err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	want := url.Values{
		"token": {"app"}, "user": {"user"}, "title": {"🟠 Importé · Tom & Jerry"},
		"message": {"Tom.and.Jerry\n<font color=\"#F2994A\"><b>Qualité</b></font> &lt;HD&gt;"},
		"html":    {"1"}, "priority": {"0"}, "device": {"phone,tablet"}, "sound": {"magic"}, "timestamp": {"1795720320"},
		"url": {"http://sorraa.lan/media/3"}, "url_title": {"Ouvrir la fiche"},
	}
	t.Logf("form sent: %v", got)
	for key := range want {
		if got.Get(key) != want.Get(key) {
			t.Errorf("%s = %q, want %q", key, got.Get(key), want.Get(key))
		}
	}
}

func TestSendSaysWhyPushoverRefused(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = io.WriteString(w, `{"user": "invalid", "errors": ["user identifier is not a valid user, group, or subscribed user key"], "status": 0}`)
	}))
	defer server.Close()

	err := pushover.New(server.Client(), server.URL).Send(context.Background(), map[string]string{pushover.KeyUserKey: "u", pushover.KeyAppToken: "a"},
		core.NotificationMessage{Headline: "t"})
	if !errors.Is(err, core.ErrNotificationDelivery) || !strings.Contains(err.Error(), "user identifier is not a valid") {
		t.Fatalf("error = %v", err)
	}
}

func TestEveryToneHasItsPushoverPriority(t *testing.T) {
	cases := []struct {
		tone    core.MessageTone
		setting string
		want    string
	}{
		{core.ToneGrab, "", "-1"},
		{core.ToneImport, "", "0"},
		{core.ToneAvailable, "", "0"},
		{core.ToneFailure, "", "0"},
		{core.ToneHealthProblem, "", "1"},
		{core.ToneRename, "", "-1"},
		// A connection set at 1 shifts every priority by one, never to an
		// emergency; one at -2 never goes under -2.
		{core.ToneHealthProblem, "1", "1"},
		{core.ToneImport, "1", "1"},
		{core.ToneGrab, "-2", "-2"},
	}
	for _, tc := range cases {
		var got url.Values
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			body, _ := io.ReadAll(r.Body)
			got, _ = url.ParseQuery(string(body))
		}))
		err := pushover.New(server.Client(), server.URL).Send(context.Background(), map[string]string{
			pushover.KeyUserKey: "u", pushover.KeyAppToken: "a", pushover.KeyPriority: tc.setting,
		}, core.NotificationMessage{Tone: tc.tone, Headline: "x"})
		server.Close()
		if err != nil {
			t.Fatal(err)
		}
		if got.Get("priority") != tc.want {
			t.Errorf("%s at %q: priority %q, want %q", tc.tone, tc.setting, got.Get("priority"), tc.want)
		}
	}
}
