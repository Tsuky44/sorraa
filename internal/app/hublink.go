package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
)

// sorraa reports to OnyxHub through its API (API-03, ADR 0021).
const (
	// JobPushHub tells OnyxHub what happened since the last event it took
	// and how far the downloads are.
	JobPushHub = "hub.push"
	// HubInterval is how often it runs.
	HubInterval = 5 * time.Second

	// hubHeartbeat is how long unchanged downloads go unreported: OnyxHub
	// forgets a report after a few minutes, so a quiet queue is repeated.
	hubHeartbeat = time.Minute
	// hubBatch bounds the events one request carries.
	hubBatch = 50

	// HubEventsPath and HubDownloadsPath are the entries of the API of
	// OnyxHub, under its address.
	HubEventsPath    = "/api/integration/sorraa/events"
	HubDownloadsPath = "/api/integration/sorraa/downloads"
)

// HubStore is the port to the link to OnyxHub, to the history it follows and
// to the downloads it reports.
type HubStore interface {
	HubLink(ctx context.Context) (core.HubLink, bool, error)
	SaveHubLink(ctx context.Context, link core.HubLink) error
	ClearHubLink(ctx context.Context) error
	AdvanceHubLink(ctx context.Context, cursor int64, lastError string) error
	EventsAfter(ctx context.Context, afterID int64, limit int) ([]core.DeliveredEvent, error)
	ActiveDownloads(ctx context.Context) ([]core.HubDownload, error)
}

// EventPayloads describes the events of the history to a receiver.
type EventPayloads interface {
	Payload(ctx context.Context, event core.DeliveredEvent) WebhookPayload
}

// HubStatus is the state of the link to OnyxHub.
type HubStatus struct {
	Linked bool
	URL    string
	// LastError says why the last push failed; empty when it did not.
	LastError string
}

// HubTest is the outcome of a test of the link.
type HubTest struct {
	OK     bool
	Detail string
}

// HubEvents is the body sent to HubEventsPath: events of the history, oldest
// first, in the shape of WebhookPayload. An empty list proves the link.
type HubEvents struct {
	Events []WebhookPayload `json:"events"`
}

// HubDownloads is the body sent to HubDownloadsPath: all the downloads under
// way, which replace what OnyxHub knew of them.
type HubDownloads struct {
	At        time.Time         `json:"at"`
	Downloads []HubDownloadItem `json:"downloads"`
}

// HubDownloadItem is a download under way.
type HubDownloadItem struct {
	ID      int64        `json:"id"`
	Media   PayloadMedia `json:"media"`
	Season  int          `json:"season,omitempty"`
	Release string       `json:"release"`
	State   string       `json:"state"`
	// Progress goes from 0 to 1.
	Progress float64 `json:"progress"`
	Size     int64   `json:"size"`
	Left     int64   `json:"left"`
	// Speed is in bytes per second; ETA in seconds, absent when unknown.
	Speed   int64  `json:"speed"`
	ETA     int64  `json:"eta,omitempty"`
	Message string `json:"message,omitempty"`
}

// HubLinks is the use cases around the link to OnyxHub.
type HubLinks struct {
	store    HubStore
	sender   WebhookSender
	payloads EventPayloads
	secrets  SecretBox
	now      func() time.Time
	logger   *slog.Logger

	mu sync.Mutex
	// lastDownloads is what OnyxHub was last told of the downloads, and
	// lastDownloadsAt when.
	lastDownloads   string
	lastDownloadsAt time.Time
}

// NewHubLinks wires the link use cases to their ports. The sender is the
// one of the webhooks: both post a JSON document.
func NewHubLinks(
	store HubStore, sender WebhookSender, payloads EventPayloads, secrets SecretBox, now func() time.Time, logger *slog.Logger,
) *HubLinks {
	return &HubLinks{store: store, sender: sender, payloads: payloads, secrets: secrets, now: now, logger: logger}
}

// Status returns the state of the link.
func (h *HubLinks) Status(ctx context.Context) (HubStatus, error) {
	link, ok, err := h.store.HubLink(ctx)
	if err != nil {
		return HubStatus{}, fmt.Errorf("read the link to OnyxHub: %w", err)
	}

	return HubStatus{Linked: ok, URL: link.URL, LastError: link.LastError}, nil
}

// Set links sorraa to an OnyxHub. It is told what happens from now on, and
// the downloads at once.
func (h *HubLinks) Set(ctx context.Context, address, key string) (HubStatus, error) {
	link, err := core.NewHubLink(address, key)
	if err != nil {
		return HubStatus{}, fmt.Errorf("link OnyxHub: %w", err)
	}
	if link.Key, err = h.secrets.Seal(link.Key); err != nil {
		return HubStatus{}, fmt.Errorf("seal the key of OnyxHub: %w", err)
	}
	if err := h.store.SaveHubLink(ctx, link); err != nil {
		return HubStatus{}, fmt.Errorf("link OnyxHub: %w", err)
	}
	h.forgetDownloads()

	return HubStatus{Linked: true, URL: link.URL}, nil
}

// Clear unlinks OnyxHub.
func (h *HubLinks) Clear(ctx context.Context) error {
	if err := h.store.ClearHubLink(ctx); err != nil {
		return fmt.Errorf("unlink OnyxHub: %w", err)
	}
	h.forgetDownloads()

	return nil
}

// Test proves the address and the key with an empty list of events. A
// refusal is an outcome, not an error.
func (h *HubLinks) Test(ctx context.Context) (HubTest, error) {
	link, ok, err := h.store.HubLink(ctx)
	if err != nil {
		return HubTest{}, fmt.Errorf("read the link to OnyxHub: %w", err)
	}
	if !ok {
		return HubTest{}, fmt.Errorf("test OnyxHub: %w", core.ErrHubNotLinked)
	}
	if err := h.post(ctx, link, HubEventsPath, HubEvents{Events: []WebhookPayload{}}); err != nil {
		if errors.Is(err, core.ErrWebhookDelivery) || errors.Is(err, core.ErrWebhookSecretUnreadable) {
			return HubTest{Detail: err.Error()}, nil
		}

		return HubTest{}, fmt.Errorf("test OnyxHub: %w", err)
	}

	return HubTest{OK: true}, nil
}

// PushJob is the handler of JobPushHub. A push that fails is tried again
// from the same place at the next pass.
func (h *HubLinks) PushJob(ctx context.Context, _ string) error {
	link, ok, err := h.store.HubLink(ctx)
	if err != nil {
		return fmt.Errorf("push to OnyxHub: %w", err)
	}
	if !ok {
		return nil
	}

	failure := h.pushEvents(ctx, link)
	if err := h.pushDownloads(ctx, link); err != nil && failure == nil {
		failure = err
	}
	switch {
	case failure != nil && ctx.Err() == nil:
		h.logger.WarnContext(ctx, "OnyxHub not told", "error", failure)
		if link.LastError != failure.Error() {
			return h.store.AdvanceHubLink(context.WithoutCancel(ctx), h.cursorOf(ctx, link), failure.Error())
		}
	case failure == nil && link.LastError != "":
		return h.store.AdvanceHubLink(context.WithoutCancel(ctx), h.cursorOf(ctx, link), "")
	}

	return nil
}

// cursorOf returns the cursor the link has now: pushing events moved it.
func (h *HubLinks) cursorOf(ctx context.Context, link core.HubLink) int64 {
	current, ok, err := h.store.HubLink(ctx)
	if err != nil || !ok {
		return link.Cursor
	}

	return current.Cursor
}

// pushEvents sends OnyxHub the events it has not taken, oldest first, and
// stops at the first batch it refuses.
func (h *HubLinks) pushEvents(ctx context.Context, link core.HubLink) error {
	cursor := link.Cursor
	for {
		events, err := h.store.EventsAfter(ctx, cursor, hubBatch)
		if err != nil {
			return err
		}
		if len(events) == 0 {
			return nil
		}

		batch := HubEvents{Events: make([]WebhookPayload, 0, len(events))}
		for _, event := range events {
			batch.Events = append(batch.Events, h.payloads.Payload(ctx, event))
		}
		if err := h.post(ctx, link, HubEventsPath, batch); err != nil {
			return err
		}
		cursor = events[len(events)-1].ID
		if err := h.store.AdvanceHubLink(context.WithoutCancel(ctx), cursor, link.LastError); err != nil {
			return err
		}
		if len(events) < hubBatch {
			return nil
		}
	}
}

// pushDownloads tells OnyxHub how far the downloads are, when that changed
// or when it has not been said for a while.
func (h *HubLinks) pushDownloads(ctx context.Context, link core.HubLink) error {
	downloads, err := h.store.ActiveDownloads(ctx)
	if err != nil {
		return err
	}
	report := HubDownloads{Downloads: make([]HubDownloadItem, 0, len(downloads))}
	for _, d := range downloads {
		report.Downloads = append(report.Downloads, HubDownloadItem{
			ID:       d.GrabID,
			Media:    PayloadMedia{ID: d.MediaID, Kind: d.MediaKind, TMDBID: d.TMDBID, Title: d.Title},
			Season:   d.Season,
			Release:  d.Release,
			State:    string(d.Status),
			Progress: d.Progress,
			Size:     d.Size,
			Left:     d.Left,
			Speed:    d.Speed,
			ETA:      int64(d.ETA / time.Second),
			Message:  d.Message,
		})
	}

	// The time of the report is left out of the comparison.
	fingerprint, err := json.Marshal(report.Downloads)
	if err != nil {
		return fmt.Errorf("encode the downloads: %w", err)
	}
	now := h.now()
	h.mu.Lock()
	unchanged := h.lastDownloads == string(fingerprint) && now.Sub(h.lastDownloadsAt) < hubHeartbeat
	h.mu.Unlock()
	if unchanged {
		return nil
	}

	report.At = now.UTC()
	if err := h.post(ctx, link, HubDownloadsPath, report); err != nil {
		return err
	}
	h.mu.Lock()
	h.lastDownloads, h.lastDownloadsAt = string(fingerprint), now
	h.mu.Unlock()

	return nil
}

func (h *HubLinks) forgetDownloads() {
	h.mu.Lock()
	h.lastDownloads, h.lastDownloadsAt = "", time.Time{}
	h.mu.Unlock()
}

// post delivers a JSON document to an entry of OnyxHub under its key.
func (h *HubLinks) post(ctx context.Context, link core.HubLink, path string, document any) error {
	key, err := h.secrets.Open(link.Key)
	if err != nil {
		// The cause is dropped: it must never quote what it failed to open.
		return core.ErrWebhookSecretUnreadable
	}
	body, err := json.Marshal(document)
	if err != nil {
		return fmt.Errorf("encode the push: %w", err)
	}

	return h.sender.Send(ctx, link.URL+path, map[string]string{
		"User-Agent":    "sorraa",
		"Authorization": "Bearer " + key,
	}, body)
}
