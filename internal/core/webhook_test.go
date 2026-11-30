package core_test

import (
	"errors"
	"reflect"
	"testing"

	"github.com/Tsuky44/sorraa/internal/core"
)

func TestNewWebhook(t *testing.T) {
	t.Parallel()

	valid := core.WebhookDraft{Name: " MediaHub ", URL: "https://onyx.example/api/webhooks/sorraa", Secret: "s3cret", Enabled: true}
	tests := []struct {
		name   string
		edit   func(*core.WebhookDraft)
		wantOK bool
	}{
		{"a name, an address and a secret", func(*core.WebhookDraft) {}, true},
		{"no name", func(d *core.WebhookDraft) { d.Name = " " }, false},
		{"an address that is not http", func(d *core.WebhookDraft) { d.URL = "ftp://onyx.example" }, false},
		{"an address without a host", func(d *core.WebhookDraft) { d.URL = "https://" }, false},
		{"credentials in the address", func(d *core.WebhookDraft) { d.URL = "https://user:pass@onyx.example" }, false},
		{"an unknown event", func(d *core.WebhookDraft) { d.Events = []core.EventKind{"exploded"} }, false},
		{"the test event is not one to subscribe to", func(d *core.WebhookDraft) { d.Events = []core.EventKind{core.EventTest} }, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			draft := valid
			tt.edit(&draft)
			webhook, err := core.NewWebhook(draft)
			if tt.wantOK != (err == nil) {
				t.Fatalf("NewWebhook() error = %v, want ok = %v", err, tt.wantOK)
			}
			if err != nil && !errors.Is(err, core.ErrInvalid) {
				t.Errorf("error = %v, want %v", err, core.ErrInvalid)
			}
			if err == nil && webhook.Name != "MediaHub" {
				t.Errorf("Name = %q, want it trimmed", webhook.Name)
			}
		})
	}
}

func TestWebhookEventsAreSortedAndDeduplicated(t *testing.T) {
	t.Parallel()

	webhook, err := core.NewWebhook(core.WebhookDraft{
		Name: "a", URL: "http://a.example", Events: []core.EventKind{core.EventImported, core.EventGrabbed, core.EventImported},
	})
	if err != nil {
		t.Fatal(err)
	}
	if want := []core.EventKind{core.EventGrabbed, core.EventImported}; !reflect.DeepEqual(webhook.Events, want) {
		t.Errorf("Events = %v, want %v", webhook.Events, want)
	}
	if every := (core.Webhook{}); !every.Wants(core.EventImported) || every.Wants(core.EventImportStarted) {
		t.Error("a webhook with no list is sent every event but the start of an import (ADR 0062)")
	}
	if !webhook.Wants(core.EventGrabbed) || webhook.Wants(core.EventUpgraded) {
		t.Errorf("Wants() = %v, %v, want the chosen events only", webhook.Wants(core.EventGrabbed), webhook.Wants(core.EventUpgraded))
	}

	all, err := core.NewWebhook(core.WebhookDraft{Name: "b", URL: "http://b.example"})
	if err != nil {
		t.Fatal(err)
	}
	if !all.Wants(core.EventUpgraded) {
		t.Error("a webhook with no events chosen must want every event")
	}
}

func TestSignWebhook(t *testing.T) {
	t.Parallel()

	// The HMAC-SHA256 of "1700000000.{}" under the key "secret", computed apart from this code.
	const want = "sha256=b8569b78799ff9e3cbff0fc2d63a33a2b57f3282abd07c37ae5e8e7d79a5f163"
	got := core.SignWebhook("secret", 1700000000, []byte("{}"))
	if got != want {
		t.Fatalf("SignWebhook() = %q, want %q", got, want)
	}
	if core.SignWebhook("secret", 1700000001, []byte("{}")) == got {
		t.Error("the time must be part of what is signed")
	}
	if core.SignWebhook("other", 1700000000, []byte("{}")) == got {
		t.Error("the secret must be part of what is signed")
	}
	if core.SignWebhook("secret", 1700000000, []byte("{ }")) == got {
		t.Error("the body must be part of what is signed")
	}
}
