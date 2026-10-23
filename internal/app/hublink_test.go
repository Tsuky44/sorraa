package app_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
	"github.com/Tsuky44/sorraa/internal/secret"
)

type hubFixture struct {
	webhookFixture
	hub *app.HubLinks
}

func newHub(t *testing.T) hubFixture {
	t.Helper()

	f := newWebhooks(t)
	box, err := secret.NewBox(bytes.Repeat([]byte{3}, secret.KeySize))
	if err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	return hubFixture{f, app.NewHubLinks(f.db, f.receiver, f.webhooks, box, func() time.Time { return now }, logger)}
}

// to returns the deliveries made to one entry of OnyxHub.
func (f hubFixture) to(path string) []delivery {
	var found []delivery
	for _, d := range f.receiver.deliveries {
		if strings.HasSuffix(d.address, path) {
			found = append(found, d)
		}
	}

	return found
}

func TestHubLinkReportsTheHistoryInOrderToTheAPI(t *testing.T) {
	t.Parallel()
	f := newHub(t)
	ctx := context.Background()

	view, _, err := f.requests.Create(ctx, app.NewRequest{Kind: core.MediaKindMovie, TMDBID: 603, RequesterName: "Ana"})
	if err != nil {
		t.Fatal(err)
	}
	f.record(t, core.Event{MediaID: view.MediaID, Kind: core.EventSearched, Message: "before the link"})
	if _, err := f.hub.Set(ctx, "https://hub.example/", "hub-key"); err != nil {
		t.Fatalf("Set() error = %v", err)
	}
	f.record(t, core.Event{MediaID: view.MediaID, Kind: core.EventGrabbed, ReleaseName: "one"})
	f.record(t, core.Event{MediaID: view.MediaID, Kind: core.EventImported, ReleaseName: "two"})

	if err := f.hub.PushJob(ctx, ""); err != nil {
		t.Fatalf("PushJob() error = %v", err)
	}

	sent := f.to(app.HubEventsPath)
	if len(sent) != 1 {
		t.Fatalf("pushes of events = %d, want one batch", len(sent))
	}
	if sent[0].address != "https://hub.example"+app.HubEventsPath || sent[0].headers["Authorization"] != "Bearer hub-key" {
		t.Errorf("push = %s with %v, want the entry of OnyxHub and its key", sent[0].address, sent[0].headers)
	}
	var batch app.HubEvents
	if err := json.Unmarshal(sent[0].body, &batch); err != nil {
		t.Fatal(err)
	}
	if len(batch.Events) != 2 || batch.Events[0].Event != core.EventGrabbed || batch.Events[1].Event != core.EventImported {
		t.Fatalf("events = %+v, want grabbed then imported, none from before the link", batch.Events)
	}
	if batch.Events[1].Media == nil || batch.Events[1].Media.TMDBID != 603 || len(batch.Events[1].Requests) != 1 {
		t.Errorf("event = %+v, want the film of TMDb 603 with its request", batch.Events[1])
	}

	t.Run("nothing is pushed twice", func(t *testing.T) {
		if err := f.hub.PushJob(ctx, ""); err != nil {
			t.Fatal(err)
		}
		if got := len(f.to(app.HubEventsPath)); got != 1 {
			t.Errorf("pushes of events = %d after a second pass, want still 1", got)
		}
	})
}

func TestHubLinkResumesFromTheEventOnyxHubRefused(t *testing.T) {
	t.Parallel()
	f := newHub(t)
	ctx := context.Background()

	view, _, err := f.requests.Create(ctx, app.NewRequest{Kind: core.MediaKindMovie, TMDBID: 603, RequesterName: "Ana"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.hub.Set(ctx, "https://hub.example", "hub-key"); err != nil {
		t.Fatal(err)
	}
	f.record(t, core.Event{MediaID: view.MediaID, Kind: core.EventGrabbed, ReleaseName: "one"})

	f.receiver.failing = true
	if err := f.hub.PushJob(ctx, ""); err != nil {
		t.Fatalf("PushJob() error = %v, want an unreachable OnyxHub not to fail the job", err)
	}
	status, err := f.hub.Status(ctx)
	if err != nil || status.LastError == "" {
		t.Fatalf("Status() = %+v, %v, want the reason of the failure", status, err)
	}
	if strings.Contains(status.LastError, "hub-key") || strings.Contains(status.LastError, "hub.example") {
		t.Errorf("lastError = %q, want neither the key nor the address", status.LastError)
	}

	f.receiver.failing = false
	if err := f.hub.PushJob(ctx, ""); err != nil {
		t.Fatal(err)
	}
	var batch app.HubEvents
	sent := f.to(app.HubEventsPath)
	if len(sent) != 1 {
		t.Fatalf("pushes of events = %d, want the event pushed once OnyxHub answers", len(sent))
	}
	if err := json.Unmarshal(sent[0].body, &batch); err != nil || len(batch.Events) != 1 {
		t.Fatalf("batch = %+v, %v, want the event that was refused", batch, err)
	}
	if status, _ := f.hub.Status(ctx); status.LastError != "" {
		t.Errorf("lastError = %q, want it cleared", status.LastError)
	}
}

func TestHubLinkReportsHowFarTheDownloadsAreWhenItChanges(t *testing.T) {
	t.Parallel()
	f := newHub(t)
	ctx := context.Background()

	view, _, err := f.requests.Create(ctx, app.NewRequest{Kind: core.MediaKindMovie, TMDBID: 603, RequesterName: "Ana"})
	if err != nil {
		t.Fatal(err)
	}
	media, err := f.db.Media(ctx, view.MediaID)
	if err != nil {
		t.Fatal(err)
	}
	grab, err := f.db.CreateGrab(ctx, core.Grab{
		MediaID: media.ID, UnitID: media.Units[0].ID, VersionID: media.Versions[0].ID, IndexerID: 1, Indexer: "Tracker", DownloadClientID: 1,
		DownloadClient: "qBit", ReleaseName: "The.Matrix.1999", Protocol: core.DownloadTorrent, DownloadID: "aaaa", Status: core.GrabDownloading,
		Size: 1000, GrabbedAt: now,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.hub.Set(ctx, "https://hub.example", "hub-key"); err != nil {
		t.Fatal(err)
	}

	if err := f.hub.PushJob(ctx, ""); err != nil {
		t.Fatal(err)
	}
	if err := f.hub.PushJob(ctx, ""); err != nil {
		t.Fatal(err)
	}
	if got := len(f.to(app.HubDownloadsPath)); got != 1 {
		t.Fatalf("pushes of downloads = %d, want one: nothing changed between the passes", got)
	}
	var report app.HubDownloads
	if err := json.Unmarshal(f.to(app.HubDownloadsPath)[0].body, &report); err != nil {
		t.Fatal(err)
	}
	if len(report.Downloads) != 1 || report.Downloads[0].Media.TMDBID != 603 || report.Downloads[0].State != "downloading" {
		t.Fatalf("downloads = %+v, want the film of TMDb 603 downloading", report.Downloads)
	}

	grab.Progress, grab.Left, grab.Speed = 0.4, 600, 50
	if err := f.db.UpdateGrabState(ctx, grab); err != nil {
		t.Fatal(err)
	}
	if err := f.hub.PushJob(ctx, ""); err != nil {
		t.Fatal(err)
	}
	if got := len(f.to(app.HubDownloadsPath)); got != 2 {
		t.Fatalf("pushes of downloads = %d, want the progress pushed", got)
	}

	grab.Status = core.GrabImported
	if err := f.db.UpdateGrabState(ctx, grab); err != nil {
		t.Fatal(err)
	}
	if err := f.hub.PushJob(ctx, ""); err != nil {
		t.Fatal(err)
	}
	last := f.to(app.HubDownloadsPath)
	if err := json.Unmarshal(last[len(last)-1].body, &report); err != nil || len(report.Downloads) != 0 {
		t.Errorf("downloads = %+v, %v, want an empty report once the download ended", report.Downloads, err)
	}
}

func TestHubLinkTestProvesTheAddressAndTheKey(t *testing.T) {
	t.Parallel()
	f := newHub(t)
	ctx := context.Background()

	if _, err := f.hub.Test(ctx); !errors.Is(err, core.ErrHubNotLinked) {
		t.Errorf("Test() without a link error = %v, want ErrHubNotLinked", err)
	}
	if _, err := f.hub.Set(ctx, "ftp://hub.example", "k"); !errors.Is(err, core.ErrInvalid) {
		t.Errorf("Set() with a bad address error = %v, want ErrInvalid", err)
	}
	if _, err := f.hub.Set(ctx, "https://hub.example", "hub-key"); err != nil {
		t.Fatal(err)
	}

	if outcome, err := f.hub.Test(ctx); err != nil || !outcome.OK {
		t.Fatalf("Test() = %+v, %v, want ok", outcome, err)
	}
	f.receiver.failing = true
	if outcome, err := f.hub.Test(ctx); err != nil || outcome.OK || outcome.Detail == "" {
		t.Fatalf("Test() against a refusal = %+v, %v, want an outcome that says why", outcome, err)
	}

	if err := f.hub.Clear(ctx); err != nil {
		t.Fatal(err)
	}
	if status, err := f.hub.Status(ctx); err != nil || status.Linked {
		t.Errorf("Status() after Clear() = %+v, %v, want unlinked", status, err)
	}
}
