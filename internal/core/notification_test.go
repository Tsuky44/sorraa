package core_test

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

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
}

func TestNotificationOfTellsTheEvent(t *testing.T) {
	at := time.Date(2026, 11, 26, 19, 12, 0, 0, time.UTC)
	episode := core.DeliveredEvent{
		Event: core.Event{
			ID: 7, Kind: core.EventImported, MediaTitle: "Plus belle la vie", Quality: "WEB-1080p",
			ReleaseName: "Plus.belle.la.vie.S03E236.FRENCH.1080p.WEB-BYOR", Indexer: "TR4KER", DownloadClient: "Qbittorrent",
			Message: "Plus belle la vie/Season 03/S03E236.mkv", At: at,
		},
		MediaKind: core.MediaKindSeries, UnitKind: core.UnitKindEpisode, Season: 3, Episode: 236,
	}

	cases := []struct {
		name     string
		event    core.DeliveredEvent
		language string
		title    string
		body     string
		fields   []core.MessageField
		tone     core.MessageTone
	}{
		{
			name: "import of an episode, in French", event: episode, language: "fr",
			title:  "Importé : Plus belle la vie · S03E236",
			body:   "Plus.belle.la.vie.S03E236.FRENCH.1080p.WEB-BYOR",
			fields: []core.MessageField{{"Qualité", "WEB-1080p"}, {"Source", "TR4KER → Qbittorrent"}, {"Fichier", "Plus belle la vie/Season 03/S03E236.mkv"}},
			tone:   core.ToneImport,
		},
		{
			name: "grab of a film, in English",
			event: core.DeliveredEvent{
				Event:     core.Event{Kind: core.EventGrabbed, MediaTitle: "The Matrix", ReleaseName: "The.Matrix.1999.1080p", Indexer: "C411"},
				MediaKind: core.MediaKindMovie, UnitKind: core.UnitKindMovie, Year: 1999,
			},
			language: "en", title: "Grabbed: The Matrix (1999)", body: "The.Matrix.1999.1080p",
			fields: []core.MessageField{{"Source", "C411"}}, tone: core.ToneGrab,
		},
		{
			name: "failure says why",
			event: core.DeliveredEvent{
				Event:     core.Event{Kind: core.EventDownloadFailed, MediaTitle: "Dune", ReleaseName: "Dune.2021", Message: "marked as failed by the user"},
				MediaKind: core.MediaKindMovie,
			},
			language: "fr", title: "Téléchargement échoué : Dune", body: "Dune.2021",
			fields: []core.MessageField{{"Raison", "marked as failed by the user"}}, tone: core.ToneFailure,
		},
		{
			name: "rename of several files",
			event: core.DeliveredEvent{
				Event: core.Event{Kind: core.EventRenamed, MediaTitle: "Lost", Message: "12 files"}, MediaKind: core.MediaKindSeries,
			},
			language: "fr", title: "Renommé : Lost", body: "12 fichiers renommés", tone: core.ToneOther,
		},
		{
			name: "removal of a season with its files",
			event: core.DeliveredEvent{
				Event:     core.Event{Kind: core.EventDeleted, MediaTitle: "Lost", Message: core.DeletedWithFiles},
				MediaKind: core.MediaKindSeries, UnitKind: core.UnitKindSeason, Season: 2,
			},
			language: "en", title: "Deleted: Lost · Season 2", fields: []core.MessageField{{"Files", "deleted"}}, tone: core.ToneOther,
		},
		{
			name:     "health, about no media",
			event:    core.DeliveredEvent{Event: core.Event{Kind: core.EventHealthDegraded, Message: "indexer C411 unreachable"}},
			language: "xx", title: "Problème de santé", body: "indexer C411 unreachable", tone: core.ToneHealth,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := core.NotificationOf(tc.event, tc.language)
			if got.Title != tc.title || got.Body != tc.body || got.Tone != tc.tone || !slices.Equal(got.Fields, tc.fields) {
				t.Fatalf("message = %+v\nwant title %q body %q tone %q fields %v", got, tc.title, tc.body, tc.tone, tc.fields)
			}
		})
	}

	text := core.NotificationOf(episode, "fr").Text()
	if !strings.HasPrefix(text, "Importé : Plus belle la vie · S03E236\nPlus.belle") || !strings.Contains(text, "\nQualité : WEB-1080p") {
		t.Fatalf("text = %q", text)
	}
	test := core.NotificationTest("Salon", "en", at)
	if test.Event != core.EventTest || test.Title != "Test from sorraa" || !strings.Contains(test.Body, "(Salon)") {
		t.Fatalf("test = %+v", test)
	}
}
