package webhook_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/connector/notify/webhook"
	"github.com/Tsuky44/sorraa/internal/core"
)

func TestNotifierSendsTheDeliveryBodyWithItsSettings(t *testing.T) {
	var method, user, password, source, signature, event, delivery, stamp string
	var body []byte
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method = r.Method
		user, password, _ = r.BasicAuth()
		source, signature = r.Header.Get("X-Source"), r.Header.Get("X-Sorraa-Signature")
		event, delivery, stamp = r.Header.Get("X-Sorraa-Event"), r.Header.Get("X-Sorraa-Delivery"), r.Header.Get("X-Sorraa-Timestamp")
		body, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusAccepted)
	}))
	defer server.Close()
	at := time.Unix(1795720320, 0)
	notifier := webhook.NewNotifier(server.Client(), func() time.Time { return at })
	payload := []byte(`{"id":18423,"event":"imported"}`)

	err := notifier.Send(context.Background(), map[string]string{
		webhook.KeyURL: server.URL + "/api/webhook/sorraa", webhook.KeyMethod: http.MethodPut,
		webhook.KeyAuth: webhook.AuthBasic, webhook.KeyUsername: "sorraa", webhook.KeyPassword: "pw",
		webhook.KeyHeaders: "X-Source: sorraa\n\nx-other: 1", webhook.KeySecret: "signing",
	}, core.NotificationMessage{EventID: 18423, Event: core.EventImported, Payload: payload})
	if err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	if method != http.MethodPut || user != "sorraa" || password != "pw" || source != "sorraa" {
		t.Errorf("request: %s, %s:%s, X-Source %q", method, user, password, source)
	}
	if string(body) != string(payload) || event != "imported" || delivery != "18423" || stamp != "1795720320" {
		t.Errorf("delivery: %s, %s, %s, %s", body, event, delivery, stamp)
	}
	if signature != core.SignWebhook("signing", at.Unix(), payload) {
		t.Errorf("signature = %q", signature)
	}
}

func TestNotifierChecksItsSettings(t *testing.T) {
	notifier := webhook.NewNotifier(nil, time.Now)
	cases := map[string]map[string]string{
		"Basic without a user":   {webhook.KeyAuth: webhook.AuthBasic},
		"Bearer without a token": {webhook.KeyAuth: webhook.AuthBearer},
		"a header without colon": {webhook.KeyHeaders: "X-Source sorraa"},
		"a reserved header":      {webhook.KeyHeaders: "Content-Type: text/plain"},
		"a header of sorraa":     {webhook.KeyHeaders: "X-Sorraa-Event: x"},
		"too many headers":       {webhook.KeyHeaders: strings.Repeat("X-A: 1\n", 1) + "X-B: 1\nX-C: 1\nX-D: 1\nX-E: 1\nX-F: 1\nX-G: 1\nX-H: 1\nX-I: 1\nX-J: 1\nX-K: 1"},
	}
	for name, fields := range cases {
		if err := notifier.Check(fields); !errors.Is(err, core.ErrInvalid) {
			t.Errorf("%s: %v, want ErrInvalid", name, err)
		}
	}
	if err := notifier.Check(map[string]string{webhook.KeyAuth: webhook.AuthBearer, webhook.KeyToken: "t", webhook.KeyHeaders: "X-A: 1"}); err != nil {
		t.Errorf("valid settings refused: %v", err)
	}
}

func TestNotifierSaysWhyTheReceiverRefusedWithoutItsSecrets(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(w, "bad token tok3n-value-long")
	}))
	defer server.Close()

	err := webhook.NewNotifier(server.Client(), time.Now).Send(context.Background(), map[string]string{
		webhook.KeyURL: server.URL, webhook.KeyAuth: webhook.AuthBearer, webhook.KeyToken: "tok3n-value-long",
	}, core.NotificationMessage{Event: core.EventTest, Payload: []byte(`{}`)})
	if !errors.Is(err, core.ErrNotificationDelivery) || !strings.Contains(err.Error(), "HTTP 401") || strings.Contains(err.Error(), "tok3n") {
		t.Fatalf("error = %v", err)
	}
}
