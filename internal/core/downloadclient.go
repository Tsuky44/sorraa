package core

import (
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"
)

// DownloadClientKind names the software of a download client.
type DownloadClientKind string

// The download clients sorraa speaks to (EF-21).
const (
	DownloadClientQBittorrent DownloadClientKind = "qbittorrent"
)

// The categories a download client files releases under when none is
// stated (EF-22): one per kind of media, so that films and series can be
// kept apart in the client.
const (
	DefaultMovieCategory  = "sorraa-movies"
	DefaultSeriesCategory = "sorraa-series"

	// DefaultDownloadClientPriority is the priority of a client that states
	// none; MaxDownloadClientPriority is the last one: 1 is used first.
	DefaultDownloadClientPriority = 1
	MaxDownloadClientPriority     = 50

	maxDownloadClientNameLength = 100
	maxCredentialLength         = 200
	maxCategoryLength           = 100
)

// DownloadClient is a program that downloads releases: sorraa hands it
// what it grabs (EF-21).
type DownloadClient struct {
	ID   int64
	Name string
	Kind DownloadClientKind
	// URL is the address of the client's web interface.
	URL      string
	Username string
	// Password is a secret (NF-05): sealed wherever it is kept, in clear
	// only in the value handed to the connector.
	Password string
	Enabled  bool
	// Priority orders the clients of one protocol: 1 is used first.
	Priority int
	// MovieCategory and SeriesCategory are what the client files the
	// releases of each kind of media under (EF-22).
	MovieCategory  string
	SeriesCategory string
}

// DownloadClientDraft is the settings of a download client as its
// administrator states them.
type DownloadClientDraft struct {
	Name     string
	Kind     DownloadClientKind
	URL      string
	Username string
	Password string
	Enabled  bool
	// Priority 0 means DefaultDownloadClientPriority.
	Priority int
	// An empty category means the default one of its kind of media.
	MovieCategory  string
	SeriesCategory string
}

// NewDownloadClient validates a draft. It returns an error wrapping
// ErrInvalid.
func NewDownloadClient(draft DownloadClientDraft) (DownloadClient, error) {
	name := strings.TrimSpace(draft.Name)
	if name == "" || len(name) > maxDownloadClientNameLength {
		return DownloadClient{}, fmt.Errorf("%w: a download client needs a name of at most %d characters", ErrInvalid, maxDownloadClientNameLength)
	}
	if draft.Kind != DownloadClientQBittorrent {
		return DownloadClient{}, fmt.Errorf("%w: unknown download client %q", ErrInvalid, draft.Kind)
	}
	address, err := serviceURL("a download client", draft.URL)
	if err != nil {
		return DownloadClient{}, err
	}
	username := strings.TrimSpace(draft.Username)
	if len(username) > maxCredentialLength || len(draft.Password) > maxCredentialLength {
		return DownloadClient{}, fmt.Errorf("%w: a user name and a password are at most %d characters long", ErrInvalid, maxCredentialLength)
	}

	priority := draft.Priority
	if priority == 0 {
		priority = DefaultDownloadClientPriority
	}
	if priority < 1 || priority > MaxDownloadClientPriority {
		return DownloadClient{}, fmt.Errorf("%w: priority %d is not between 1 and %d", ErrInvalid, priority, MaxDownloadClientPriority)
	}
	movies, err := category(draft.MovieCategory, DefaultMovieCategory)
	if err != nil {
		return DownloadClient{}, err
	}
	series, err := category(draft.SeriesCategory, DefaultSeriesCategory)
	if err != nil {
		return DownloadClient{}, err
	}

	return DownloadClient{
		Name:           name,
		Kind:           draft.Kind,
		URL:            address,
		Username:       username,
		Password:       draft.Password,
		Enabled:        draft.Enabled,
		Priority:       priority,
		MovieCategory:  movies,
		SeriesCategory: series,
	}, nil
}

// category checks the name of a category: a short label, which clients
// also use as a folder name.
func category(stated, fallback string) (string, error) {
	name := strings.TrimSpace(stated)
	if name == "" {
		return fallback, nil
	}
	if len(name) > maxCategoryLength {
		return "", fmt.Errorf("%w: a category is at most %d characters long", ErrInvalid, maxCategoryLength)
	}
	for _, r := range name {
		if unicode.IsControl(r) || strings.ContainsRune(`\/:*?"<>|`, r) {
			return "", fmt.Errorf("%w: a category holds no control character and none of \\ / : * ? \" < > |", ErrInvalid)
		}
	}

	return name, nil
}

// Protocol returns what the client downloads.
func (c DownloadClient) Protocol() DownloadProtocol {
	return DownloadTorrent
}

// CategoryFor returns the category the client files the releases of a kind
// of media under.
func (c DownloadClient) CategoryFor(kind MediaKind) string {
	if kind == MediaKindSeries {
		return c.SeriesCategory
	}

	return c.MovieCategory
}

// ReleaseFile is what a release is downloaded from: the content of a
// torrent file, or the magnet link its address led to.
type ReleaseFile struct {
	// Magnet is a magnet link; empty when Data holds a torrent file.
	Magnet string
	Data   []byte
}

// InfoHash returns the BitTorrent v1 info hash of the release.
func (f ReleaseFile) InfoHash() (string, error) {
	if f.Magnet != "" {
		return MagnetInfoHash(f.Magnet)
	}

	return TorrentInfoHash(f.Data)
}

// Download is a release handed to a download client.
type Download struct {
	// Name is the release name, for the client to show.
	Name     string
	File     ReleaseFile
	Category string
}

// DownloadClientFailure is why a download client could not be used.
type DownloadClientFailure string

// The failures of a download client, as exposed to clients of the API.
const (
	DownloadClientFailureUnreachable        DownloadClientFailure = "unreachable"
	DownloadClientFailureUnauthorized       DownloadClientFailure = "unauthorized"
	DownloadClientFailureRejected           DownloadClientFailure = "rejected"
	DownloadClientFailureInvalid            DownloadClientFailure = "invalid_response"
	DownloadClientFailurePasswordUnreadable DownloadClientFailure = "password_unreadable"
)

// DownloadClientFailureOf names the failure an error of a download client
// stands for, or "" when the error is not one.
func DownloadClientFailureOf(err error) DownloadClientFailure {
	switch {
	case errors.Is(err, ErrDownloadClientUnauthorized):
		return DownloadClientFailureUnauthorized
	case errors.Is(err, ErrDownloadClientUnreachable):
		return DownloadClientFailureUnreachable
	case errors.Is(err, ErrDownloadClientRejected):
		return DownloadClientFailureRejected
	case errors.Is(err, ErrDownloadClientInvalidResponse):
		return DownloadClientFailureInvalid
	case errors.Is(err, ErrDownloadClientPasswordUnreadable):
		return DownloadClientFailurePasswordUnreadable
	default:
		return ""
	}
}

// GrabStatus says where a grabbed release stands.
type GrabStatus string

// The statuses of a grab.
const (
	// GrabSent: the release was handed to the download client.
	GrabSent GrabStatus = "sent"
)

// Grab is a release that was taken: handed to a download client for a
// media, one of its units and one of its versions.
type Grab struct {
	ID      int64
	MediaID int64
	// UnitID is the film, the season or the episode the release was
	// searched for; 0 when it was the whole media.
	UnitID    int64
	VersionID int64
	// IndexerID and DownloadClientID name where the release came from and
	// went to; Indexer and DownloadClient keep their names, which outlive
	// them.
	IndexerID        int64
	Indexer          string
	DownloadClientID int64
	DownloadClient   string
	ReleaseName      string
	// GUID identifies the release at its indexer.
	GUID     string
	Protocol DownloadProtocol
	Size     int64
	// DownloadID is what the download client knows the release by: the
	// info hash of a torrent.
	DownloadID string
	Status     GrabStatus
	GrabbedAt  time.Time
}
