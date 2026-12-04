package core

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

const (
	maxWebhookNameLength = 100
	maxWebhookURLLength  = 500
	maxWebhookSecret     = 200

	// EventTest is the event a test delivery carries. It is not one of the
	// history: nothing happened to a media.
	EventTest EventKind = "test"
)

// EventKinds lists the kinds of event of the history, which are the events
// a webhook can be given.
func EventKinds() []EventKind {
	return []EventKind{
		EventSearched, EventGrabbed, EventImported, EventUpgraded, EventDownloadFailed, EventDownloadStuck, EventImportFailed, EventRequested,
		EventRequestChanged, EventHealthDegraded, EventHealthRestored, EventRenamed, EventDeleted,
	}
}

// Valid reports whether k is a kind of event of the history.
func (k EventKind) Valid() bool {
	return slices.Contains(EventKinds(), k)
}

// Webhook is an address sorraa calls to say what happens to the library
// (API-03). Deliveries follow the history in order and none is skipped: a
// webhook that cannot be reached is tried again from the same event.
type Webhook struct {
	ID   int64
	Name string
	// URL is the http or https address that receives the deliveries.
	URL string
	// Secret signs the deliveries. A secret (NF-05): sealed wherever it is
	// kept, in clear only in the value handed to the signing.
	Secret string
	// Events are the kinds of event delivered; none means all of them.
	Events  []EventKind
	Enabled bool
	// Cursor is the identifier of the last event of the history the webhook
	// went through.
	Cursor int64
	// LastError says why the last delivery failed; empty when it did not.
	LastError string
}

// WebhookDraft is the settings of a webhook as its administrator states
// them.
type WebhookDraft struct {
	Name    string
	URL     string
	Secret  string
	Events  []EventKind
	Enabled bool
}

// NewWebhook validates a draft. It returns an error wrapping ErrInvalid.
func NewWebhook(draft WebhookDraft) (Webhook, error) {
	name := strings.TrimSpace(draft.Name)
	if name == "" || len(name) > maxWebhookNameLength {
		return Webhook{}, fmt.Errorf("%w: a webhook needs a name of at most %d characters", ErrInvalid, maxWebhookNameLength)
	}
	address, err := url.Parse(strings.TrimSpace(draft.URL))
	switch {
	case err != nil || len(draft.URL) > maxWebhookURLLength:
		return Webhook{}, fmt.Errorf("%w: the address of a webhook is at most %d characters and a valid URL", ErrInvalid, maxWebhookURLLength)
	case address.Scheme != "http" && address.Scheme != "https", address.Host == "":
		return Webhook{}, fmt.Errorf("%w: the address of a webhook starts with http:// or https://", ErrInvalid)
	case address.User != nil:
		return Webhook{}, fmt.Errorf("%w: the address of a webhook carries no credentials: the deliveries are signed", ErrInvalid)
	case len(draft.Secret) > maxWebhookSecret:
		return Webhook{}, fmt.Errorf("%w: the secret of a webhook is at most %d characters", ErrInvalid, maxWebhookSecret)
	}
	for _, kind := range draft.Events {
		if !kind.Valid() {
			return Webhook{}, fmt.Errorf("%w: unknown event %q", ErrInvalid, kind)
		}
	}

	events := slices.Clone(draft.Events)
	slices.Sort(events)

	return Webhook{
		Name:    name,
		URL:     address.String(),
		Secret:  draft.Secret,
		Events:  slices.Compact(events),
		Enabled: draft.Enabled,
	}, nil
}

// Wants reports whether the webhook is delivered events of the kind.
func (w Webhook) Wants(kind EventKind) bool {
	return kind.Valid() && (len(w.Events) == 0 || slices.Contains(w.Events, kind))
}

// SignWebhook returns the signature of a delivery: the HMAC-SHA256, in
// hexadecimal and prefixed by its algorithm, of the Unix time of the
// delivery, a dot and the body. The receiver recomputes it with the same
// secret and refuses deliveries that are too old.
func SignWebhook(secret string, unixTime int64, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(strconv.FormatInt(unixTime, 10)))
	mac.Write([]byte("."))
	mac.Write(body)

	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

// DeliveredEvent is an event of the history with what a receiver needs to
// know about what it is about.
type DeliveredEvent struct {
	Event
	MediaKind MediaKind
	TMDBID    int64
	// TVDBID and IMDBID are the other numbers of the media, 0 and empty
	// when unknown.
	TVDBID int64
	IMDBID string
	// UnitTitle is the title of the unit the event is about.
	UnitTitle string
	// UnitKind is empty for an event about the whole media; Season and
	// Episode are meaningful for seasons and episodes only.
	UnitKind UnitKind
	Season   int
	Episode  int
	// Year and PosterPath are those of the media, for a message that names
	// it; PosterPath is the path of its poster at the source.
	Year       int
	PosterPath string
	// RequesterName is who made the request the event is about, for the
	// events of a request; empty otherwise.
	RequesterName string
}
