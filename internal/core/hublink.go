package core

import (
	"fmt"
	"net/url"
	"strings"
	"time"
)

const maxHubKeyLength = 200

// HubLink is the OnyxHub sorraa reports to (API-03, ADR 0021): its address
// and the key it presents. What happens to the library and how far the
// downloads are go to its API, with no webhook in between.
type HubLink struct {
	// URL is the root of OnyxHub, without a trailing slash.
	URL string
	// Key is the integration key of OnyxHub. A secret (NF-05): sealed
	// wherever it is kept.
	Key string
	// Cursor is the identifier of the last event of the history OnyxHub
	// has taken.
	Cursor int64
	// LastError says why the last push failed; empty when it did not.
	LastError string
}

// NewHubLink validates the address and the key an administrator states. It
// returns an error wrapping ErrInvalid.
func NewHubLink(rawURL, key string) (HubLink, error) {
	address, err := url.Parse(strings.TrimSpace(rawURL))
	switch {
	case err != nil || len(rawURL) > maxWebhookURLLength:
		return HubLink{}, fmt.Errorf("%w: the address of OnyxHub is at most %d characters and a valid URL", ErrInvalid, maxWebhookURLLength)
	case address.Scheme != "http" && address.Scheme != "https", address.Host == "":
		return HubLink{}, fmt.Errorf("%w: the address of OnyxHub starts with http:// or https://", ErrInvalid)
	case address.User != nil || address.RawQuery != "" || address.Fragment != "":
		return HubLink{}, fmt.Errorf("%w: the address of OnyxHub carries no credentials, query or fragment: the key goes apart", ErrInvalid)
	case strings.TrimSpace(key) == "" || len(key) > maxHubKeyLength:
		return HubLink{}, fmt.Errorf("%w: OnyxHub needs its integration key, of at most %d characters", ErrInvalid, maxHubKeyLength)
	}
	address.Path = strings.TrimRight(address.Path, "/")

	return HubLink{URL: address.String(), Key: strings.TrimSpace(key)}, nil
}

// HubDownload is a download under way, as OnyxHub is told of it.
type HubDownload struct {
	GrabID    int64
	MediaID   int64
	MediaKind MediaKind
	TMDBID    int64
	Title     string
	// Season is the season the download is for; 0 for a film or a
	// download of no season in particular.
	Season  int
	Release string
	Status  GrabStatus
	// Progress goes from 0 to 1.
	Progress float64
	Size     int64
	Left     int64
	// Speed is in bytes per second; ETA is 0 when unknown.
	Speed   int64
	ETA     time.Duration
	Message string
}
