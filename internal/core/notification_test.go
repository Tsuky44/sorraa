package core_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/Tsuky44/sorraa/internal/core"
)

func testSchema() core.NotificationSchema {
	return core.NotificationSchema{
		Provider: "chat",
		Name:     "Chat",
		Category: core.NotificationChat,
		Events:   core.PersonEvents(),
		Fields: []core.NotificationField{
			{Key: "url", Kind: core.FieldURL, Secret: true, Required: true},
			{Key: "username", Kind: core.FieldText, MaxLength: 20},
			{Key: "priority", Kind: core.FieldNumber, Min: 1, Max: 5, Default: "3"},
			{Key: "language", Kind: core.FieldChoice, Choices: []string{"fr", "en"}, Default: "fr"},
			{Key: "poster", Kind: core.FieldBoolean},
			{Key: "token", Kind: core.FieldText, Secret: true},
		},
	}
}

func TestNewNotificationChecksTheDraftAgainstItsSchema(t *testing.T) {
	valid := func() core.NotificationDraft {
		return core.NotificationDraft{
			Name: " Salon ", Provider: "chat", Enabled: true,
			Settings: map[string]string{"username": "sorraa", "priority": "4", "language": "en", "poster": "true"},
			Secrets:  map[string]string{"url": "https://chat.example/hook/abc"},
			Events:   []core.EventKind{core.EventImported, core.EventGrabbed, core.EventImported},
		}
	}

	notification, sealed, err := core.NewNotification(valid(), testSchema(), nil)
	if err != nil {
		t.Fatalf("valid draft refused: %v", err)
	}
	if notification.Name != "Salon" || notification.Secrets["url"] != "https://chat.example/hook/abc" || len(sealed) != 0 {
		t.Fatalf("notification = %+v, sealed %v", notification, sealed)
	}
	if !slices.Equal(notification.Events, []core.EventKind{core.EventGrabbed, core.EventImported}) {
		t.Fatalf("events = %v, want sorted without duplicates", notification.Events)
	}

	cases := []struct {
		name   string
		change func(*core.NotificationDraft)
	}{
		{"no name", func(d *core.NotificationDraft) { d.Name = " " }},
		{"another service", func(d *core.NotificationDraft) { d.Provider = "mail" }},
		{"unknown setting", func(d *core.NotificationDraft) { d.Settings["colour"] = "red" }},
		{"secret given as a setting", func(d *core.NotificationDraft) { d.Settings["url"] = "https://chat.example" }},
		{"setting given as a secret", func(d *core.NotificationDraft) { d.Secrets["username"] = "x" }},
		{"missing required secret", func(d *core.NotificationDraft) { delete(d.Secrets, "url") }},
		{"address without scheme", func(d *core.NotificationDraft) { d.Secrets["url"] = "chat.example/hook" }},
		{"address with credentials", func(d *core.NotificationDraft) { d.Secrets["url"] = "https://a:b@chat.example/hook" }},
		{"number out of range", func(d *core.NotificationDraft) { d.Settings["priority"] = "9" }},
		{"not a number", func(d *core.NotificationDraft) { d.Settings["priority"] = "high" }},
		{"unknown choice", func(d *core.NotificationDraft) { d.Settings["language"] = "de" }},
		{"not a boolean", func(d *core.NotificationDraft) { d.Settings["poster"] = "yes" }},
		{"too long", func(d *core.NotificationDraft) { d.Settings["username"] = strings.Repeat("x", 21) }},
		{"two lines", func(d *core.NotificationDraft) { d.Settings["username"] = "a\nb" }},
		{"event the service is not given", func(d *core.NotificationDraft) { d.Events = []core.EventKind{core.EventSearched} }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			draft := valid()
			tc.change(&draft)
			if _, _, err := core.NewNotification(draft, testSchema(), nil); !errors.Is(err, core.ErrInvalid) {
				t.Fatalf("err = %v, want ErrInvalid", err)
			}
		})
	}
}

func TestNewNotificationKeepsSetsAndClearsSecrets(t *testing.T) {
	kept := map[string]string{"url": "sealed-url", "token": "sealed-token", "gone": "sealed-gone"}

	t.Run("left out is kept, sealed", func(t *testing.T) {
		n, sealed, err := core.NewNotification(core.NotificationDraft{Name: "a", Provider: "chat"}, testSchema(), kept)
		if err != nil {
			t.Fatal(err)
		}
		if n.Secrets["url"] != "sealed-url" || n.Secrets["token"] != "sealed-token" || !slices.Equal(sealed, []string{"token", "url"}) {
			t.Fatalf("secrets = %v, sealed = %v", n.Secrets, sealed)
		}
		if _, ok := n.Secrets["gone"]; ok {
			t.Fatal("a secret the service no longer takes is kept")
		}
	})

	t.Run("given is set in clear, empty clears", func(t *testing.T) {
		draft := core.NotificationDraft{Name: "a", Provider: "chat", Secrets: map[string]string{"url": "https://new.example/h", "token": ""}}
		n, sealed, err := core.NewNotification(draft, testSchema(), kept)
		if err != nil {
			t.Fatal(err)
		}
		if n.Secrets["url"] != "https://new.example/h" || len(sealed) != 0 {
			t.Fatalf("secrets = %v, sealed = %v", n.Secrets, sealed)
		}
		if _, ok := n.Secrets["token"]; ok {
			t.Fatal("an emptied secret is kept")
		}
	})

	t.Run("a required secret cannot be cleared", func(t *testing.T) {
		draft := core.NotificationDraft{Name: "a", Provider: "chat", Secrets: map[string]string{"url": ""}}
		if _, _, err := core.NewNotification(draft, testSchema(), kept); !errors.Is(err, core.ErrInvalid) {
			t.Fatalf("err = %v, want ErrInvalid", err)
		}
	})

	t.Run("the error never quotes a secret", func(t *testing.T) {
		draft := core.NotificationDraft{Name: "a", Provider: "chat", Secrets: map[string]string{"url": "not an address s3cr3t"}}
		_, _, err := core.NewNotification(draft, testSchema(), nil)
		if err == nil || strings.Contains(err.Error(), "s3cr3t") {
			t.Fatalf("err = %v", err)
		}
	})
}

func TestNotificationWantsWhatItsServiceTakes(t *testing.T) {
	schema := testSchema()
	all := core.Notification{}
	if !all.Wants(schema, core.EventDeleted) || all.Wants(schema, core.EventSearched) {
		t.Fatal("no event chosen means every event the service takes, and only those")
	}
	some := core.Notification{Events: []core.EventKind{core.EventImported}}
	if !some.Wants(schema, core.EventImported) || some.Wants(schema, core.EventGrabbed) {
		t.Fatal("chosen events are the only ones given")
	}
	if got := all.Setting(schema, "priority"); got != "3" {
		t.Fatalf("default setting = %q", got)
	}
	// The summary of a removal of tidy findings goes where the files it
	// removes or imports would (ADR 0076).
	deletes := core.Notification{Events: []core.EventKind{core.EventDeleted}}
	grabs := core.Notification{Events: []core.EventKind{core.EventGrabbed}}
	if !some.Wants(schema, core.EventLibraryTidied) || !deletes.Wants(schema, core.EventLibraryTidied) || grabs.Wants(schema, core.EventLibraryTidied) {
		t.Fatal("the summary of a removal goes to those told deletions or imports, only")
	}
	// So does that of an import of existing folders, to those told imports
	// (ADR 0078).
	if !some.Wants(schema, core.EventExistingImported) || deletes.Wants(schema, core.EventExistingImported) {
		t.Fatal("the summary of an import of existing folders goes to those told imports, only")
	}
}

func TestARunOverTheLibraryIsToldAPersonByItsSummaryAndAMachineFileByFile(t *testing.T) {
	t.Parallel()
	person, machine := core.NotificationSchema{}, core.NotificationSchema{WholeHistory: true}
	for _, event := range []core.DeliveredEvent{
		{Event: core.Event{Kind: core.EventImported, Bulk: true}},
		{Event: core.Event{Kind: core.EventRenamed, Bulk: true}},
	} {
		if person.Tells(event) || !machine.Tells(event) {
			t.Errorf("%s of a run: person told %v, machine told %v; want the machine only", event.Kind, person.Tells(event), machine.Tells(event))
		}
	}
	for _, kind := range []core.EventKind{core.EventLibraryRenamed, core.EventLibraryTidied, core.EventExistingImported} {
		summary := core.DeliveredEvent{Event: core.Event{Kind: kind}}
		if !person.Tells(summary) || machine.Tells(summary) {
			t.Errorf("%s: person told %v, machine told %v; want the person only", kind, person.Tells(summary), machine.Tells(summary))
		}
	}
}
