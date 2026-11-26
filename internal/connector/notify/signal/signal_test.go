package signal_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Tsuky44/sorraa/internal/connector/notify/signal"
	"github.com/Tsuky44/sorraa/internal/core"
)

func TestSendWritesToEveryRecipient(t *testing.T) {
	var got map[string]any
	var path, user, password string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		user, password, _ = r.BasicAuth()
		body, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(body, &got)
		w.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(w, `{"timestamp": "1"}`)
	}))
	defer server.Close()

	err := signal.New(server.Client()).Send(context.Background(), map[string]string{
		signal.KeyAPIURL: server.URL + "/", signal.KeyNumber: "+33600000000", signal.KeyRecipients: "+33611111111\ngroup.abc==",
		signal.KeyUsername: "sorraa", signal.KeyPassword: "pw",
	}, core.NotificationMessage{Title: "Importé : Dune", Body: "Dune.2021", Language: core.LanguageFrench})
	if err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	if path != "/v2/send" || user != "sorraa" || password != "pw" {
		t.Errorf("called %q as %q:%q", path, user, password)
	}
	if got["message"] != "Importé : Dune\nDune.2021" || got["number"] != "+33600000000" || len(got["recipients"].([]any)) != 2 {
		t.Errorf("request = %v", got)
	}
}

func TestCheckWantsOneToTenRecipients(t *testing.T) {
	client := signal.New(nil)
	if err := client.Check(map[string]string{signal.KeyRecipients: " , "}); !errors.Is(err, core.ErrInvalid) {
		t.Errorf("no recipient: %v", err)
	}
	if err := client.Check(map[string]string{signal.KeyRecipients: strings.Repeat("+33600000000,", 11)}); !errors.Is(err, core.ErrInvalid) {
		t.Errorf("eleven recipients: %v", err)
	}
	if err := client.Check(map[string]string{signal.KeyRecipients: "+33600000000"}); err != nil {
		t.Errorf("one recipient: %v", err)
	}
}

func TestSendSaysWhySignalRefused(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = io.WriteString(w, `{"error": "Invalid account (phone number), make sure you include the country code."}`)
	}))
	defer server.Close()

	err := signal.New(server.Client()).Send(context.Background(), map[string]string{signal.KeyAPIURL: server.URL, signal.KeyRecipients: "x"},
		core.NotificationMessage{Title: "t"})
	if !errors.Is(err, core.ErrNotificationDelivery) || !strings.Contains(err.Error(), "Invalid account") {
		t.Fatalf("error = %v", err)
	}
}
