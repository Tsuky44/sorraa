package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
)

// The webhooks are delivered by following the history (API-03, ADR 0020).
const (
	// JobDeliverWebhooks tells every webhook what happened since the last
	// event it went through.
	JobDeliverWebhooks = "webhooks.deliver"
	// WebhookInterval is how often it runs.
	WebhookInterval = 15 * time.Second

	// webhookBatch bounds the events one webhook goes through in one pass.
	webhookBatch = 50
	// requestsPerEvent bounds the requests an event reports on.
	requestsPerEvent = 20
)

// WebhookStore is the port to the persisted webhooks and to the history
// they follow.
type WebhookStore interface {
	// CreateWebhook returns core.ErrWebhookExists for a name another
	// webhook has. The new webhook starts after the last event.
	CreateWebhook(ctx context.Context, webhook core.Webhook) (core.Webhook, error)
	Webhook(ctx context.Context, id int64) (core.Webhook, error)
	// Webhooks returns the webhooks by name.
	Webhooks(ctx context.Context) ([]core.Webhook, error)
	UpdateWebhook(ctx context.Context, webhook core.Webhook) error
	DeleteWebhook(ctx context.Context, id int64) error
	// AdvanceWebhook moves the cursor of a webhook and sets or clears the
	// error of its last delivery.
	AdvanceWebhook(ctx context.Context, id, cursor int64, lastError string) error
	// EventsAfter returns at most limit events above afterID, oldest first.
	EventsAfter(ctx context.Context, afterID int64, limit int) ([]core.DeliveredEvent, error)
	// Media returns a media with the files it holds and where their root
	// folders are.
	Media(ctx context.Context, id int64) (core.Media, error)
}

// WebhookSender is the port to the receivers.
type WebhookSender interface {
	Send(ctx context.Context, address string, headers map[string]string, body []byte) error
}

// RequestLister is the port to the requests an event is about, and to the
// watch that turns a request served further or less into an event.
type RequestLister interface {
	List(ctx context.Context, filter core.RequestFilter, afterID int64, limit int) (RequestPage, error)
	// RecordChanges writes down the requests whose state changed.
	RecordChanges(ctx context.Context) error
}

// WebhookSettings is what an administrator states of a webhook.
type WebhookSettings struct {
	Name string
	URL  string
	// Secret is the secret in clear; nil keeps the one the webhook has. A
	// new webhook needs one: every delivery is signed.
	Secret  *string
	Events  []core.EventKind
	Enabled bool
}

// WebhookTest is the outcome of a test delivery.
type WebhookTest struct {
	OK bool
	// Detail says why a delivery failed.
	Detail string
}

// WebhookPayload is the body of a delivery. It is the contract with the
// receivers: it changes additively.
type WebhookPayload struct {
	// ID is the event in the history; 0 for a test.
	ID      int64          `json:"id"`
	Event   core.EventKind `json:"event"`
	At      time.Time      `json:"at"`
	Media   *PayloadMedia  `json:"media,omitempty"`
	Unit    *PayloadUnit   `json:"unit,omitempty"`
	Quality string         `json:"quality,omitempty"`
	Release string         `json:"release,omitempty"`
	Message string         `json:"message,omitempty"`
	// Path is where a file was put, for an import, an upgrade or the
	// renaming of one file: relative to the root folder of the version,
	// with slashes.
	Path string `json:"path,omitempty"`
	// AbsolutePath is Path under its root folder, as the service sees it.
	// Absent when the file is no longer the one the media holds.
	AbsolutePath string `json:"absolutePath,omitempty"`
	// PreviousPath and PreviousAbsolutePath are where the one file a
	// renaming moved was.
	PreviousPath         string `json:"previousPath,omitempty"`
	PreviousAbsolutePath string `json:"previousAbsolutePath,omitempty"`
	// Renames are the files a renamed event moved, each with where it was
	// and where it is (ADR 0069).
	Renames []PayloadRename `json:"renames,omitempty"`
	// RequestID is the request an event is about, for request_changed.
	RequestID int64 `json:"requestId,omitempty"`
	// Requests are the requests for the media, as they stand after the
	// event: a receiver need not ask for them.
	Requests []PayloadRequest `json:"requests,omitempty"`
}

// PayloadMedia is the media an event is about.
type PayloadMedia struct {
	ID     int64          `json:"id"`
	Kind   core.MediaKind `json:"kind"`
	TMDBID int64          `json:"tmdbId"`
	TVDBID int64          `json:"tvdbId,omitempty"`
	IMDBID string         `json:"imdbId,omitempty"`
	Title  string         `json:"title"`
	// EpisodeGroupID is, for a series, the order its seasons and episodes
	// are numbered in, in the units as in the names of its files (ADR
	// 0069): empty for the aired order, else the episode group of the
	// metadata source it follows. Absent for a film.
	EpisodeGroupID *string `json:"episodeGroupId,omitempty"`
}

// PayloadRename is one file a renaming moved.
type PayloadRename struct {
	Path                 string       `json:"path"`
	AbsolutePath         string       `json:"absolutePath,omitempty"`
	PreviousPath         string       `json:"previousPath"`
	PreviousAbsolutePath string       `json:"previousAbsolutePath,omitempty"`
	Unit                 *PayloadUnit `json:"unit,omitempty"`
}

// PayloadUnit is the film, season or episode an event is about; absent for
// an event about the whole media. Season and Episode are numbered in the
// order of PayloadMedia.EpisodeGroupID; a season that order spreads over
// several of its own keeps its aired number.
type PayloadUnit struct {
	ID      int64         `json:"id"`
	Kind    core.UnitKind `json:"kind"`
	Season  int           `json:"season,omitempty"`
	Episode int           `json:"episode,omitempty"`
	Title   string        `json:"title,omitempty"`
}

// PayloadRequest is how far a request is served.
type PayloadRequest struct {
	ID int64 `json:"id"`
	// Requester is how the requester is shown, RequesterRef what the
	// application that made the request knows them by, as it gave it.
	Requester    string               `json:"requester,omitempty"`
	RequesterRef string               `json:"requesterRef,omitempty"`
	State        core.RequestState    `json:"state"`
	Seasons      []PayloadSeasonState `json:"seasons,omitempty"`
	// Progress and ETASeconds sum up the downloads under way for the
	// request; absent while none is.
	Progress   *float64 `json:"progress,omitempty"`
	ETASeconds int      `json:"etaSeconds,omitempty"`
}

// PayloadSeasonState is the state of one season of a request.
type PayloadSeasonState struct {
	Number           int               `json:"number"`
	State            core.RequestState `json:"state"`
	EpisodesHeld     int               `json:"episodesHeld"`
	EpisodesReleased int               `json:"episodesReleased"`
	EpisodesTotal    int               `json:"episodesTotal"`
}

// Webhooks is the use cases around webhooks (API-03).
type Webhooks struct {
	store    WebhookStore
	sender   WebhookSender
	requests RequestLister
	secrets  SecretBox
	now      func() time.Time
	logger   *slog.Logger
}

// NewWebhooks wires the webhook use cases to their ports.
func NewWebhooks(
	store WebhookStore, sender WebhookSender, requests RequestLister, secrets SecretBox, now func() time.Time, logger *slog.Logger,
) *Webhooks {
	return &Webhooks{store: store, sender: sender, requests: requests, secrets: secrets, now: now, logger: logger}
}

// List returns the webhooks by name.
func (w *Webhooks) List(ctx context.Context) ([]core.Webhook, error) {
	hooks, err := w.store.Webhooks(ctx)
	if err != nil {
		return nil, fmt.Errorf("list webhooks: %w", err)
	}

	return hooks, nil
}

// Add declares a webhook. It is told what happens from now on.
func (w *Webhooks) Add(ctx context.Context, settings WebhookSettings) (core.Webhook, error) {
	if settings.Secret == nil || *settings.Secret == "" {
		return core.Webhook{}, fmt.Errorf("add webhook: %w: a webhook needs a secret to sign its deliveries with", core.ErrInvalid)
	}
	hook, err := w.build(settings, "")
	if err != nil {
		return core.Webhook{}, fmt.Errorf("add webhook: %w", err)
	}
	created, err := w.store.CreateWebhook(ctx, hook)
	if err != nil {
		return core.Webhook{}, fmt.Errorf("add webhook %q: %w", hook.Name, err)
	}

	return created, nil
}

// Replace changes the settings of a webhook. Its secret and its place in the
// history stay unless another secret is stated.
func (w *Webhooks) Replace(ctx context.Context, id int64, settings WebhookSettings) (core.Webhook, error) {
	current, err := w.store.Webhook(ctx, id)
	if err != nil {
		return core.Webhook{}, fmt.Errorf("replace webhook %d: %w", id, err)
	}
	if settings.Secret != nil && *settings.Secret == "" {
		return core.Webhook{}, fmt.Errorf("replace webhook %d: %w: a webhook cannot go without a secret", id, core.ErrInvalid)
	}
	hook, err := w.build(settings, current.Secret)
	if err != nil {
		return core.Webhook{}, fmt.Errorf("replace webhook %d: %w", id, err)
	}
	hook.ID, hook.Cursor, hook.LastError = id, current.Cursor, current.LastError
	if err := w.store.UpdateWebhook(ctx, hook); err != nil {
		return core.Webhook{}, fmt.Errorf("replace webhook %d: %w", id, err)
	}

	return hook, nil
}

// Remove forgets a webhook.
func (w *Webhooks) Remove(ctx context.Context, id int64) error {
	if err := w.store.DeleteWebhook(ctx, id); err != nil {
		return fmt.Errorf("remove webhook %d: %w", id, err)
	}

	return nil
}

// Test delivers a test event to a webhook, which proves its address and its
// secret. A receiver that refuses it is an outcome, not an error.
func (w *Webhooks) Test(ctx context.Context, id int64) (WebhookTest, error) {
	hook, err := w.store.Webhook(ctx, id)
	if err != nil {
		return WebhookTest{}, fmt.Errorf("test webhook %d: %w", id, err)
	}
	outcome, err := w.testDelivery(ctx, hook)
	if err != nil {
		return WebhookTest{}, fmt.Errorf("test webhook %d: %w", id, err)
	}

	return outcome, nil
}

// TestSettings delivers a test event with settings not saved yet: those of a
// new webhook when id is 0, else those a webhook is being changed to, signed
// with its own secret when they state none. Nothing is saved.
func (w *Webhooks) TestSettings(ctx context.Context, id int64, settings WebhookSettings) (WebhookTest, error) {
	sealed := ""
	if id != 0 {
		current, err := w.store.Webhook(ctx, id)
		if err != nil {
			return WebhookTest{}, fmt.Errorf("test webhook %d: %w", id, err)
		}
		sealed = current.Secret
	}
	if (settings.Secret == nil && sealed == "") || (settings.Secret != nil && *settings.Secret == "") {
		return WebhookTest{}, fmt.Errorf("test webhook: %w: a webhook needs a secret to sign its deliveries with", core.ErrInvalid)
	}
	hook, err := w.build(settings, sealed)
	if err != nil {
		return WebhookTest{}, fmt.Errorf("test webhook: %w", err)
	}
	outcome, err := w.testDelivery(ctx, hook)
	if err != nil {
		return WebhookTest{}, fmt.Errorf("test webhook: %w", err)
	}

	return outcome, nil
}

// testDelivery sends a webhook an event named test. A receiver that refuses
// it, or a secret that cannot be opened, is an outcome, not an error.
func (w *Webhooks) testDelivery(ctx context.Context, hook core.Webhook) (WebhookTest, error) {
	if err := w.send(ctx, hook, WebhookPayload{Event: core.EventTest, At: w.now().UTC(), Message: "a test delivery from sorraa"}); err != nil {
		if errors.Is(err, core.ErrWebhookDelivery) || errors.Is(err, core.ErrWebhookSecretUnreadable) {
			return WebhookTest{Detail: err.Error()}, nil
		}

		return WebhookTest{}, err
	}

	return WebhookTest{OK: true}, nil
}

// DeliverJob is the handler of JobDeliverWebhooks. A webhook that fails is
// tried again from the same event at the next pass; it does not fail the
// job, which has other webhooks to serve.
func (w *Webhooks) DeliverJob(ctx context.Context, _ string) error {
	// What changed since the last pass is written to the history first, so
	// that this pass tells it. A failure to look must not stop the others
	// from being told.
	if err := w.requests.RecordChanges(ctx); err != nil && ctx.Err() == nil {
		w.logger.WarnContext(ctx, "request changes not recorded", "error", err)
	}
	hooks, err := w.store.Webhooks(ctx)
	if err != nil {
		return fmt.Errorf("deliver webhooks: %w", err)
	}
	for _, hook := range hooks {
		if !hook.Enabled {
			continue
		}
		if err := w.deliver(ctx, hook); err != nil && ctx.Err() == nil {
			w.logger.WarnContext(ctx, "webhook not delivered", "webhook_id", hook.ID, "error", err)
		}
	}

	return nil
}

// deliver sends a webhook the events it has not gone through, in order,
// stopping at the first it cannot deliver.
func (w *Webhooks) deliver(ctx context.Context, hook core.Webhook) error {
	cursor := hook.Cursor
	for {
		events, err := w.store.EventsAfter(ctx, cursor, webhookBatch)
		if err != nil {
			return err
		}
		for _, event := range events {
			if hook.Wants(event.Kind) {
				if err := w.send(ctx, hook, w.Payload(ctx, event)); err != nil {
					// The place is kept, with the reason.
					if advanceErr := w.store.AdvanceWebhook(context.WithoutCancel(ctx), hook.ID, cursor, err.Error()); advanceErr != nil {
						return advanceErr
					}

					return err
				}
			}
			cursor = event.ID
		}
		if len(events) < webhookBatch {
			break
		}
	}

	if cursor != hook.Cursor || hook.LastError != "" {
		return w.store.AdvanceWebhook(context.WithoutCancel(ctx), hook.ID, cursor, "")
	}

	return nil
}

// send signs a payload and delivers it.
func (w *Webhooks) send(ctx context.Context, hook core.Webhook, payload WebhookPayload) error {
	secret, err := w.secrets.Open(hook.Secret)
	if err != nil {
		// The cause is dropped: it must never quote what it failed to open.
		return core.ErrWebhookSecretUnreadable
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("encode the delivery: %w", err)
	}
	at := w.now().Unix()

	return w.sender.Send(ctx, hook.URL, map[string]string{
		"User-Agent":         "sorraa",
		"X-Sorraa-Event":     string(payload.Event),
		"X-Sorraa-Delivery":  strconv.FormatInt(payload.ID, 10),
		"X-Sorraa-Timestamp": strconv.FormatInt(at, 10),
		"X-Sorraa-Signature": core.SignWebhook(secret, at, body),
	}, body)
}

// Payload describes an event, with the requests for its media as they stand
// now. Requests that cannot be read leave the payload without them: the
// event is still worth delivering.
func (w *Webhooks) Payload(ctx context.Context, event core.DeliveredEvent) WebhookPayload {
	payload := WebhookPayload{
		ID:      event.ID,
		Event:   event.Kind,
		At:      event.At,
		Quality: string(event.Quality),
		Release: event.ReleaseName,
		Message: event.Message,
	}
	if event.Kind == core.EventRequestChanged || event.Kind == core.EventRequested {
		payload.RequestID = event.RequestID
	}
	if event.MediaID == 0 {
		// An event about no media, such as a change of health, has nothing
		// to say of media or requests; the removal of a media says what it
		// was.
		if removed := event.Removed; removed != nil {
			payload.Media = &PayloadMedia{
				ID: removed.ID, Kind: removed.Kind, TMDBID: removed.TMDBID, TVDBID: removed.TVDBID, IMDBID: removed.IMDBID, Title: removed.Title,
			}
		}

		return payload
	}
	payload.Media = &PayloadMedia{
		ID: event.MediaID, Kind: event.MediaKind, TMDBID: event.TMDBID, TVDBID: event.TVDBID, IMDBID: event.IMDBID, Title: event.MediaTitle,
	}
	if event.UnitKind != "" {
		payload.Unit = &PayloadUnit{
			ID: event.UnitID, Kind: event.UnitKind, Season: event.Season, Episode: event.Episode, Title: event.UnitTitle,
		}
	}
	w.describeFiles(ctx, event, &payload)

	page, err := w.requests.List(ctx, core.RequestFilter{Kind: event.MediaKind, TMDBID: event.TMDBID}, 0, requestsPerEvent)
	if err != nil {
		w.logger.WarnContext(ctx, "requests not read for a delivery", "event_id", event.ID, "error", err)

		return payload
	}
	for _, view := range page.Items {
		request := PayloadRequest{
			ID: view.ID, Requester: view.RequesterName, RequesterRef: view.RequesterRef, State: view.Progress.State,
		}
		if view.Kind == core.MediaKindSeries {
			for _, season := range view.Progress.Seasons {
				request.Seasons = append(request.Seasons, PayloadSeasonState{
					Number: season.Season, State: season.State,
					EpisodesHeld: season.Held, EpisodesReleased: season.Released, EpisodesTotal: season.Total,
				})
			}
		}
		if view.Download != nil {
			fraction := view.Download.Fraction
			request.Progress, request.ETASeconds = &fraction, int(view.Download.ETA.Seconds())
		}
		payload.Requests = append(payload.Requests, request)
	}

	return payload
}

// describeFiles adds to the payload of an event about a media what its files
// say: where the file of an import or an upgrade is, which files a renaming
// moved, and for a series the order it is numbered in, with the numbers of
// its units in that order (ADR 0069). A media that cannot be read leaves the
// payload with the relative paths and the aired numbers of the history: the
// event is still worth delivering.
func (w *Webhooks) describeFiles(ctx context.Context, event core.DeliveredEvent, payload *WebhookPayload) {
	placed := (event.Kind == core.EventImported || event.Kind == core.EventUpgraded) && event.Message != ""
	if placed {
		payload.Path = event.Message
	}
	for _, file := range event.Renames {
		payload.Renames = append(payload.Renames, PayloadRename{Path: file.To, PreviousPath: file.From})
	}
	series := event.MediaKind == core.MediaKindSeries
	if !series && !placed && len(payload.Renames) == 0 {
		return
	}
	media, err := w.store.Media(ctx, event.MediaID)
	if err != nil {
		w.logger.WarnContext(ctx, "media not read for a delivery", "event_id", event.ID, "error", err)
		oneRename(payload)

		return
	}

	if series {
		order := media.EpisodeGroupID
		payload.Media.EpisodeGroupID = &order
		numberInOrder(media, payload.Unit)
	}
	if placed {
		// The file the media holds at that path, now: absent when it was
		// replaced or removed since.
		if file, found := heldAt(media, event.Message, event.UnitID); found {
			payload.AbsolutePath = file.AbsolutePath()
		}
	}
	for i, file := range event.Renames {
		rename := &payload.Renames[i]
		if held, found := heldAt(media, file.To, 0); found {
			rename.AbsolutePath = held.AbsolutePath()
			rename.PreviousAbsolutePath = core.AbsolutePath(held.RootPath, file.From)
		}
		if unit, found := unitOf(media, file.UnitID); found {
			rename.Unit = &PayloadUnit{
				ID: unit.ID, Kind: unit.Kind, Season: unit.SeasonNumber, Episode: unit.EpisodeNumber, Title: unit.Title,
			}
			numberInOrder(media, rename.Unit)
		}
	}
	oneRename(payload)
}

// oneRename says the one file a renaming moved as an import says its file,
// for a receiver that reads path and unit.
func oneRename(payload *WebhookPayload) {
	if len(payload.Renames) != 1 {
		return
	}
	only := payload.Renames[0]
	payload.Path, payload.AbsolutePath = only.Path, only.AbsolutePath
	payload.PreviousPath, payload.PreviousAbsolutePath = only.PreviousPath, only.PreviousAbsolutePath
	if payload.Unit == nil && only.Unit != nil {
		unit := *only.Unit
		payload.Unit = &unit
	}
}

// heldAt returns the file the media holds at a path, for the unit given
// unless it is 0.
func heldAt(media core.Media, path string, unitID int64) (core.MediaFile, bool) {
	for _, file := range media.Files {
		if file.Path == path && (unitID == 0 || file.UnitID == unitID) {
			return file, true
		}
	}

	return core.MediaFile{}, false
}

// unitOf returns the unit of the media with that id.
func unitOf(media core.Media, id int64) (core.Unit, bool) {
	for _, unit := range media.Units {
		if unit.ID == id && id != 0 {
			return unit, true
		}
	}

	return core.Unit{}, false
}

// numberInOrder gives a unit of a series the numbers of the order the
// series follows: those of its file name.
func numberInOrder(media core.Media, unit *PayloadUnit) {
	if unit == nil {
		return
	}
	unit.Season, unit.Episode = numbersInOrder(media, unit.Kind, unit.Season, unit.Episode)
}

// numbersInOrder returns the aired season and episode of a unit of a series
// in the order the series follows. A season that order spreads over several
// of its own keeps its aired number.
func numbersInOrder(media core.Media, kind core.UnitKind, season, episode int) (int, int) {
	aired := core.Unit{Kind: kind, SeasonNumber: season, EpisodeNumber: episode}
	switch kind {
	case core.UnitKindEpisode:
		return media.ReleaseNumbers(aired)
	case core.UnitKindSeason:
		if number, ok := media.OrderSeason(aired); ok {
			return number, episode
		}
	case core.UnitKindMovie:
	}

	return season, episode
}

// build validates settings and seals the secret they state; without one the
// webhook keeps sealedSecret.
func (w *Webhooks) build(settings WebhookSettings, sealedSecret string) (core.Webhook, error) {
	draft := core.WebhookDraft{Name: settings.Name, URL: settings.URL, Events: settings.Events, Enabled: settings.Enabled}
	if settings.Secret != nil {
		draft.Secret = *settings.Secret
	}
	hook, err := core.NewWebhook(draft)
	if err != nil {
		return core.Webhook{}, err
	}

	if settings.Secret == nil {
		hook.Secret = sealedSecret

		return hook, nil
	}
	sealed, err := w.secrets.Seal(hook.Secret)
	if err != nil {
		return core.Webhook{}, fmt.Errorf("seal the secret: %w", err)
	}
	hook.Secret = sealed

	return hook, nil
}
