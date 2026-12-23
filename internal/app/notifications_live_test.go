package app_test

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
)

// liveRecorder is a person's service that can change a message it sent: it
// keeps the messages it is sent and the changes it is asked for.
type liveRecorder struct {
	sent  []core.NotificationMessage
	edits []core.NotificationMessage
	gone  bool
}

func (r *liveRecorder) Schema() core.NotificationSchema {
	return core.NotificationSchema{
		Provider: "live", Name: "Live", Category: core.NotificationChat, Events: core.PersonEvents(),
		Fields: []core.NotificationField{
			{Key: core.FieldKeyAddress, Kind: core.FieldURL},
			{Key: core.FieldKeyLive, Kind: core.FieldBoolean, Default: "true"},
		},
	}
}

func (r *liveRecorder) Send(_ context.Context, _ map[string]string, message core.NotificationMessage) error {
	r.sent = append(r.sent, message)

	return nil
}

func (r *liveRecorder) SendLive(_ context.Context, _ map[string]string, message core.NotificationMessage) (string, error) {
	r.sent = append(r.sent, message)

	return "message-" + strconv.Itoa(len(r.sent)), nil
}

func (r *liveRecorder) Edit(_ context.Context, _ map[string]string, ref string, message core.NotificationMessage) error {
	if r.gone {
		return fmt.Errorf("%w: %w", core.ErrNotificationDelivery, core.ErrNotificationMessageGone)
	}
	if ref != "message-2" {
		return fmt.Errorf("%w: unknown message %q", core.ErrNotificationDelivery, ref)
	}
	r.edits = append(r.edits, message)

	return nil
}

func TestAGrabIsOneMessageThatFollowsItsDownload(t *testing.T) {
	t.Parallel()
	service := &liveRecorder{}
	f := newNotifications(t, service)
	ctx := context.Background()
	if _, err := f.notifications.Add(ctx, app.NotificationSettings{
		Name: "salon", Provider: "live", Enabled: true, Settings: map[string]string{core.FieldKeyAddress: "http://sorraa.lan:8787/"},
	}); err != nil {
		t.Fatal(err)
	}

	view, _, err := f.requests.Create(ctx, app.NewRequest{Kind: core.MediaKindMovie, TMDBID: 603, RequesterName: "Ana"})
	if err != nil {
		t.Fatal(err)
	}
	media, err := f.db.Media(ctx, view.MediaID)
	if err != nil {
		t.Fatal(err)
	}
	f.deliver(ctx, t)
	if len(service.sent) != 1 || service.sent[0].Headline != "Demandé" || service.sent[0].Body != "Demandé par Ana. Une recherche est lancée." ||
		service.sent[0].Link != "http://sorraa.lan:8787/media/"+strconv.FormatInt(media.ID, 10) {
		t.Fatalf("sent = %+v, want the request made, linking to the title in sorraa", service.sent)
	}

	grab, err := f.db.CreateGrab(ctx, core.Grab{
		MediaID: media.ID, UnitID: media.Units[0].ID, VersionID: media.Versions[0].ID, IndexerID: 1, Indexer: "ALPHA", DownloadClientID: 1,
		DownloadClient: "qBittorrent", ReleaseName: "The.Matrix.1999.1080p", Protocol: core.DownloadTorrent, DownloadID: "aaaa",
		Status: core.GrabSent, Size: 4 << 30, GrabbedAt: now,
	})
	if err != nil {
		t.Fatal(err)
	}
	grabbed := grab.Event(core.EventGrabbed, "", now)
	grabbed.Quality = core.QualityBluray1080p
	f.note(ctx, t, grabbed)
	f.deliver(ctx, t)
	if len(service.sent) != 2 || service.sent[1].Headline != "Release prise" || service.sent[1].Tone != core.ToneGrab ||
		service.sent[1].LiveKey != "grab-"+strconv.FormatInt(grab.ID, 10) {
		t.Fatalf("sent = %+v, want the grab as a message that follows its download", service.sent)
	}

	t.Run("the message changes as the download moves", func(t *testing.T) {
		grab.Status, grab.Progress, grab.Left = core.GrabDownloading, 0.42, 2491081032
		if err := f.db.UpdateGrabState(ctx, grab); err != nil {
			t.Fatal(err)
		}
		f.deliver(ctx, t)
		if len(service.edits) != 1 {
			t.Fatalf("edits = %d, want one", len(service.edits))
		}
		edit := service.edits[0]
		if edit.Headline != "Téléchargement · 42 %" || edit.Tone != core.ToneImport || edit.Progress != "████░░░░░░ · 1,7 Go / 4,0 Go" {
			t.Fatalf("edit = %+v", edit)
		}

		f.deliver(ctx, t)
		if len(service.edits) != 1 {
			t.Fatalf("a download that did not move changed its message again: %d edits", len(service.edits))
		}
	})

	t.Run("a failed import is said, and relaunched it is followed again", func(t *testing.T) {
		f.note(ctx, t, grab.Event(core.EventImportFailed, "nothing at /data/The.Matrix.1999.1080p", now))
		grab.Status, grab.Progress, grab.Left = core.GrabImportFailed, 1, 0
		if err := f.db.UpdateGrabState(ctx, grab); err != nil {
			t.Fatal(err)
		}
		f.deliver(ctx, t)
		last := service.edits[len(service.edits)-1]
		if len(service.sent) != 2 || len(service.edits) != 2 || last.Headline != "Import échoué" || last.Tone != core.ToneFailure ||
			!containsField(last.Fields, "Raison", "nothing at /data/The.Matrix.1999.1080p") {
			t.Fatalf("sent %d, edits %d, last change = %+v; want the failure said in the message of the grab", len(service.sent), len(service.edits), last)
		}
		if followed, err := f.db.LiveMessages(ctx, 1); err != nil || len(followed) != 1 {
			t.Fatalf("followed = %+v, %v; want the message kept: the import can be relaunched", followed, err)
		}

		grab.Status = core.GrabCompleted
		if err := f.db.UpdateGrabState(ctx, grab); err != nil {
			t.Fatal(err)
		}
		f.deliver(ctx, t)
		last = service.edits[len(service.edits)-1]
		if len(service.edits) != 3 || last.Headline != "En attente d'import" || last.Tone != core.ToneImport {
			t.Fatalf("edits %d, last change = %+v; want the wait for the import said", len(service.edits), last)
		}
	})

	t.Run("its import is folded into it, then it is left", func(t *testing.T) {
		imported := grab.Event(core.EventImported, "The Matrix (1999)/The Matrix (1999) - Bluray-1080p.mkv", now)
		imported.Quality = core.QualityBluray1080p
		f.note(ctx, t, imported)
		grab.Status, grab.Progress, grab.Left = core.GrabImported, 1, 0
		if err := f.db.UpdateGrabState(ctx, grab); err != nil {
			t.Fatal(err)
		}
		f.deliver(ctx, t)

		if len(service.sent) != 2 {
			t.Fatalf("sent = %d messages, want the import folded into the message of the grab", len(service.sent))
		}
		last := service.edits[len(service.edits)-1]
		if last.Headline != "Importé" || last.Progress != "" || !containsField(last.Fields, "Fichier", "The Matrix (1999) - Bluray-1080p.mkv") {
			t.Fatalf("last change = %+v", last)
		}
		followed, err := f.db.LiveMessages(ctx, 1)
		if err != nil || len(followed) != 0 {
			t.Fatalf("followed = %+v, %v; want none once the grab is over", followed, err)
		}
		edits := len(service.edits)
		f.deliver(ctx, t)
		if len(service.edits) != edits {
			t.Fatal("a message over was changed again")
		}
	})
}

func TestAPersonIsToldARequestServedOnly(t *testing.T) {
	t.Parallel()
	service := &liveRecorder{}
	f := newNotifications(t, service)
	ctx := context.Background()
	if _, err := f.notifications.Add(ctx, app.NotificationSettings{Name: "salon", Provider: "live", Enabled: true}); err != nil {
		t.Fatal(err)
	}
	view, _, err := f.requests.Create(ctx, app.NewRequest{Kind: core.MediaKindMovie, TMDBID: 603, RequesterName: "Ana"})
	if err != nil {
		t.Fatal(err)
	}
	for _, state := range []core.RequestState{core.RequestProcessing, core.RequestPartial, core.RequestAvailable} {
		f.note(ctx, t, core.Event{MediaID: view.MediaID, Kind: core.EventRequestChanged, Message: core.RequestChangeMessage(view.ID, state), RequestID: view.ID})
	}
	f.deliver(ctx, t)

	if len(service.sent) != 2 || service.sent[0].Headline != "Demandé" {
		t.Fatalf("sent = %+v, want the request made then served", service.sent)
	}
	if served := service.sent[1]; served.Headline != "Disponible" || served.Tone != core.ToneAvailable ||
		!strings.HasPrefix(served.Body, "La demande de Ana est satisfaite") || !strings.HasPrefix(served.Link, "https://www.themoviedb.org/movie/") {
		t.Fatalf("served = %+v", served)
	}
}

func TestAMessageGoneIsNoLongerFollowed(t *testing.T) {
	t.Parallel()
	service := &liveRecorder{}
	f := newNotifications(t, service)
	ctx := context.Background()
	if _, err := f.notifications.Add(ctx, app.NotificationSettings{
		Name: "salon", Provider: "live", Enabled: true, Events: []core.EventKind{core.EventGrabbed, core.EventImported},
	}); err != nil {
		t.Fatal(err)
	}
	view, _, err := f.requests.Create(ctx, app.NewRequest{Kind: core.MediaKindMovie, TMDBID: 603, RequesterName: "Ana"})
	if err != nil {
		t.Fatal(err)
	}
	media, err := f.db.Media(ctx, view.MediaID)
	if err != nil {
		t.Fatal(err)
	}
	grab, err := f.db.CreateGrab(ctx, core.Grab{
		MediaID: media.ID, UnitID: media.Units[0].ID, VersionID: media.Versions[0].ID, IndexerID: 1, Indexer: "ALPHA", DownloadClientID: 1,
		DownloadClient: "qBittorrent", ReleaseName: "The.Matrix.1999.1080p", Protocol: core.DownloadTorrent, DownloadID: "bbbb",
		Status: core.GrabSent, Size: 1 << 30, GrabbedAt: now,
	})
	if err != nil {
		t.Fatal(err)
	}
	// A message is sent before the grab, so that the grab is message-2.
	f.note(ctx, t, core.Event{MediaID: media.ID, Kind: core.EventImported, Message: "another.mkv"})
	f.note(ctx, t, grab.Event(core.EventGrabbed, "", now))
	f.deliver(ctx, t)

	service.gone = true
	grab.Status, grab.Progress = core.GrabDownloading, 0.5
	if err := f.db.UpdateGrabState(ctx, grab); err != nil {
		t.Fatal(err)
	}
	f.deliver(ctx, t)
	if followed, err := f.db.LiveMessages(ctx, 1); err != nil || len(followed) != 0 {
		t.Fatalf("followed = %+v, %v; want none once the service lost the message", followed, err)
	}

	// Its import, no longer folded, is told on its own.
	f.note(ctx, t, grab.Event(core.EventImported, "The Matrix (1999).mkv", now))
	f.deliver(ctx, t)
	if last := service.sent[len(service.sent)-1]; last.Headline != "Importé" || len(service.sent) != 3 {
		t.Fatalf("sent = %+v", service.sent)
	}
}

func containsField(fields []core.MessageField, name, value string) bool {
	for _, field := range fields {
		if field.Name == name && field.Value == value {
			return true
		}
	}

	return false
}
