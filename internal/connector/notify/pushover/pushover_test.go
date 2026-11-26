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
		pushover.KeyUserKey: "user", pushover.KeyAppToken: "app", pushover.KeyPriority: "1", pushover.KeyDevices: "phone, tablet", pushover.KeySound: "magic",
	}, core.NotificationMessage{
		Title: "Importé : Tom & Jerry", Body: "Tom.and.Jerry", Fields: []core.MessageField{{Name: "Qualité", Value: "<HD>"}},
		At: time.Unix(1795720320, 0),
	})
	if err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	want := url.Values{
		"token": {"app"}, "user": {"user"}, "title": {"Importé : Tom & Jerry"}, "message": {"Tom.and.Jerry\n<b>Qualité</b> &lt;HD&gt;"},
		"html": {"1"}, "priority": {"1"}, "device": {"phone,tablet"}, "sound": {"magic"}, "timestamp": {"1795720320"},
	}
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
		core.NotificationMessage{Title: "t"})
	if !errors.Is(err, core.ErrNotificationDelivery) || !strings.Contains(err.Error(), "user identifier is not a valid") {
		t.Fatalf("error = %v", err)
	}
}
