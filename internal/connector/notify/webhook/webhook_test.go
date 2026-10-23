package webhook_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Tsuky44/sorraa/internal/connector/notify/webhook"
	"github.com/Tsuky44/sorraa/internal/core"
)

func TestSendPostsTheBodyWithItsHeaders(t *testing.T) {
	t.Parallel()

	var gotBody, gotHeader, gotType string
	receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		gotBody, gotHeader, gotType = string(body), r.Header.Get("X-Sorraa-Event"), r.Header.Get("Content-Type")
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(receiver.Close)

	err := webhook.New(nil).Send(context.Background(), receiver.URL, map[string]string{"X-Sorraa-Event": "imported"}, []byte(`{"a":1}`))
	if err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	if gotBody != `{"a":1}` || gotHeader != "imported" || gotType != "application/json" {
		t.Errorf("receiver got body %q, event %q, type %q", gotBody, gotHeader, gotType)
	}
}

func TestSendFailsWithoutLeakingTheAddress(t *testing.T) {
	t.Parallel()

	refusing := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusBadGateway) }))
	t.Cleanup(refusing.Close)
	moved := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/elsewhere", http.StatusFound)
	}))
	t.Cleanup(moved.Close)
	gone := httptest.NewServer(http.NotFoundHandler())
	goneURL := gone.URL + "/hook?secret=hunter2"
	gone.Close()

	for name, address := range map[string]string{
		"an answer that is not 2xx": refusing.URL + "/hook?secret=hunter2",
		"a redirect":                moved.URL + "/hook?secret=hunter2",
		"no receiver":               goneURL,
		"an address that is none":   "://bad?secret=hunter2",
	} {
		err := webhook.New(nil).Send(context.Background(), address, nil, []byte("{}"))
		if !errors.Is(err, core.ErrWebhookDelivery) {
			t.Errorf("%s: Send() error = %v, want %v", name, err, core.ErrWebhookDelivery)
			continue
		}
		if strings.Contains(err.Error(), "hunter2") || strings.Contains(err.Error(), "127.0.0.1") {
			t.Errorf("%s: error %q quotes the address", name, err)
		}
	}
}
