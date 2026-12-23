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

	// DefaultMaxActiveDownloads is the limit of downloads under way of a
	// client that states none, MaxActiveDownloadsLimit the highest one it can
	// state; 0 is no limit (ADR 0055).
	DefaultMaxActiveDownloads = 50
	MaxActiveDownloadsLimit   = 10000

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
	// MaxActiveDownloads bounds the downloads under way (sent, queued in the
	// client, downloading) past which sorraa hands it nothing by itself; 0
	// for no limit (ADR 0055).
	MaxActiveDownloads int
}

// DownloadLoad is how many downloads a client has under way against its
// limit (ADR 0055).
type DownloadLoad struct {
	ClientID int64
	Client   string
	// UnderWay counts the downloads sent, queued in the client or
	// downloading; Limit is 0 for none.
	UnderWay, Limit int
}

// Full reports a client that is handed nothing more by itself.
func (l DownloadLoad) Full() bool {
	return l.Limit > 0 && l.UnderWay >= l.Limit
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
	// MaxActiveDownloads nil means DefaultMaxActiveDownloads.
	MaxActiveDownloads *int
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
	limit := DefaultMaxActiveDownloads
	if draft.MaxActiveDownloads != nil {
		limit = *draft.MaxActiveDownloads
	}
	if limit < 0 || limit > MaxActiveDownloadsLimit {
		return DownloadClient{}, fmt.Errorf("%w: a limit of downloads under way is between 0 (none) and %d", ErrInvalid, MaxActiveDownloadsLimit)
	}

	return DownloadClient{
		Name:               name,
		Kind:               draft.Kind,
		URL:                address,
		Username:           username,
		Password:           draft.Password,
		Enabled:            draft.Enabled,
		Priority:           priority,
		MovieCategory:      movies,
		SeriesCategory:     series,
		MaxActiveDownloads: limit,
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

// The statuses of a grab. The first five are followed in the download
// client; the next three are where a download ends; the last two say what
// became of a completed download.
const (
	// GrabSent: the release was handed to the download client, which has
	// not been heard about it yet.
	GrabSent GrabStatus = "sent"
	// GrabQueued: the client has it and waits before downloading it.
	GrabQueued GrabStatus = "queued"
	// GrabDownloading: the client is downloading it.
	GrabDownloading GrabStatus = "downloading"
	// GrabPaused: the download was paused in the client.
	GrabPaused GrabStatus = "paused"
	// GrabStalled: the download is under way but nothing arrives.
	GrabStalled GrabStatus = "stalled"
	// GrabCompleted: the client has downloaded all of it.
	GrabCompleted GrabStatus = "completed"
	// GrabFailed: the client reports an error on it.
	GrabFailed GrabStatus = "failed"
	// GrabMissing: the client no longer knows it, or is gone itself.
	GrabMissing GrabStatus = "missing"
	// GrabImported: what the client downloaded is in the library.
	GrabImported GrabStatus = "imported"
	// GrabImportFailed: the download is complete but could not be brought
	// into the library; the message says why, and it can be tried again.
	GrabImportFailed GrabStatus = "import_failed"
	// GrabUnneeded: the download is complete and brings nothing better than
	// what the version holds. Nothing is wrong and nothing waits for it: it
	// is over, unless its import is asked for again (ADR 0084).
	GrabUnneeded GrabStatus = "unneeded"
)

// Importable tells whether what the grab downloaded can be brought into
// the library: the download is complete, or an earlier import failed or
// brought nothing.
func (s GrabStatus) Importable() bool {
	return s == GrabCompleted || s == GrabImportFailed || s == GrabUnneeded
}

// Pending tells whether what the grab downloads is still expected in the
// library: it is under way, waits for its import, or its import failed.
func (s GrabStatus) Pending() bool {
	return s.Active() || s == GrabCompleted || s == GrabImportFailed
}

// Active tells whether the grab is still followed in its download client.
func (s GrabStatus) Active() bool {
	switch s {
	case GrabSent, GrabQueued, GrabDownloading, GrabPaused, GrabStalled:
		return true
	default:
		return false
	}
}

// DownloadState is what a download client says of one download.
type DownloadState struct {
	// ID is what the client knows the download by: see Grab.DownloadID.
	ID string
	// Status is one of the statuses a client can report: never GrabSent
	// nor GrabMissing.
	Status GrabStatus
	// Progress goes from 0 to 1.
	Progress float64
	// Left is the bytes still to download; Speed the bytes per second.
	Left  int64
	Speed int64
	// ETA is how long the client thinks is left; 0 when it cannot say.
	ETA time.Duration
	// Path is where the client put the download, as the client sees it.
	Path string
	// Ratio and SeedTime say how far a torrent has seeded; zero for a
	// download that does not seed.
	Ratio    float64
	SeedTime time.Duration
	// Message explains a failure.
	Message string
	// Detail is what the client is doing when the status does not tell;
	// Swarm what it says of the sources; LastActivity when data last moved,
	// zero when it never did or the client does not say (ADR 0054).
	Detail       ClientDetail
	Swarm        Swarm
	LastActivity time.Time
}

// ClientDetail is what a download client is doing with a download when its
// status does not tell (ADR 0054); empty for nothing worth saying.
type ClientDetail string

// The details a client gives.
const (
	// ClientMetadata: the client looks for what the torrent holds.
	ClientMetadata ClientDetail = "metadata"
	// ClientChecking: the client checks what it has of the download on disk.
	ClientChecking ClientDetail = "checking"
	// ClientAllocating: the client makes room for the download on disk.
	ClientAllocating ClientDetail = "allocating"
	// ClientMoving: the client moves the download to another folder.
	ClientMoving ClientDetail = "moving"
	// ClientError: the client stopped the download on an error of its own,
	// a disk that is full or a folder it cannot write to most often. The
	// release is not at fault: the download waits to be resumed (ADR 0058).
	ClientError ClientDetail = "error"
)

// Swarm is what a download client says of the sources of a download: why a
// download that does not move does not (ADR 0054).
type Swarm struct {
	// Known is false when the client says nothing of it.
	Known bool
	// Seeds are the sources the client is connected to, SwarmSeeds those
	// the trackers count, Peers the other downloaders connected; -1 for
	// what the client does not count.
	Seeds, SwarmSeeds, Peers int
	// Availability is how much of the download the peers connected hold
	// between them: under 1, part of it is with none of them; -1 when
	// unknown.
	Availability float64
}

// missingGrace is how long a grab the client does not list yet is still
// taken to be on its way.
const missingGrace = 2 * time.Minute

// Followed returns the grab as the client reports it at now. known is
// false when the client does not list it: the grab then goes missing, once
// it is old enough for the client to have listed it.
func (g Grab) Followed(state DownloadState, known bool, now time.Time) Grab {
	if !known {
		if now.Sub(g.GrabbedAt) < missingGrace {
			return g
		}
		g.Status = GrabMissing
		g.Message = ReasonNotListed.Say()
		g.Speed, g.ETA, g.ClientDetail = 0, 0, ""
		g.UpdatedAt = now

		return g
	}

	g.Status = state.Status
	g.Progress = min(max(state.Progress, 0), 1)
	g.Left = max(state.Left, 0)
	g.Speed = max(state.Speed, 0)
	g.ETA = max(state.ETA, 0)
	g.DownloadPath = state.Path
	g.Message = state.Message
	g.ClientDetail, g.Swarm, g.LastActivity = state.Detail, state.Swarm, state.LastActivity
	if !g.Status.Active() {
		g.Speed, g.ETA, g.ClientDetail = 0, 0, ""
	}
	g.UpdatedAt = now

	return g
}

// How often a download client is asked about a grab under way (ADR 0050):
// a download that moves is followed closely, one that waits, stalls or is
// paused is only looked at now and then, so that a queue of hundreds asks
// the client for the few that move.
const (
	// FollowMoving is the pace of a grab sent or downloading.
	FollowMoving = 10 * time.Second
	// FollowIdle is the pace of a grab queued, stalled or paused.
	FollowIdle = 2 * time.Minute
)

// FollowDue tells whether the download client is to be asked about the grab
// at now: it never was, or it was last heard of longer ago than the pace of
// its status.
func (g Grab) FollowDue(now time.Time) bool {
	return !now.Before(g.FollowAt())
}

// FollowAt is when the download client is next to be asked about the grab,
// at the pace of its status: when it was last heard of plus that pace, or
// when it was taken for a grab never heard of, which is due at once.
func (g Grab) FollowAt() time.Time {
	if g.UpdatedAt.IsZero() {
		return g.GrabbedAt
	}
	pace := FollowMoving
	switch g.Status {
	case GrabQueued, GrabStalled, GrabPaused:
		pace = FollowIdle
	}

	return g.UpdatedAt.Add(pace)
}

// Grab is a release that was taken: handed to a download client for a
// media, one of its units and one of its versions.
type Grab struct {
	ID      int64
	MediaID int64
	// MediaTitle is the title of the media, for whoever lists grabs.
	MediaTitle string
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

	// What the download client last said of the grab (EF-23): Progress
	// from 0 to 1, Left in bytes, Speed in bytes per second, ETA 0 when
	// unknown, DownloadPath as the client sees it, Message for a failure.
	Progress     float64
	Left         int64
	Speed        int64
	ETA          time.Duration
	DownloadPath string
	Message      string
	// UpdatedAt is when the client was last heard about the grab; zero
	// when it never was.
	UpdatedAt time.Time
	// StatusSince is since when the grab is in its status, as the store
	// keeps it; zero when that is not known (ADR 0054).
	StatusSince time.Time
	// DownloadedAt is when its download was complete, as the store keeps
	// it; zero when that is not known (ADR 0064).
	DownloadedAt time.Time
	// RequestedAt is when what it brings was asked for, by a request nothing
	// had served when it was taken, and ImportStartedAt when its import began
	// to place files, as the store keeps it; zero when that is not known
	// (ADR 0086).
	RequestedAt     time.Time
	ImportStartedAt time.Time
	// ClientDetail, Swarm and LastActivity are what the client last said
	// of what it does, of the sources and of when data last moved.
	ClientDetail ClientDetail
	Swarm        Swarm
	LastActivity time.Time
	// RelaunchedAt is when its user asked for another release while it is
	// stuck, which lifts StuckLimit off its unit (ADR 0066); zero when they
	// never did.
	RelaunchedAt time.Time
	// Import says how far the import of the download has come; zero until
	// one began. ImportFailure says why the last one failed.
	Import        ImportProgress
	ImportFailure ImportFailure
	// Choice is why the release was taken (ADR 0039); nil for a grab made
	// before it was kept.
	Choice *Choice
}

// ImportProgress is how far the import of a grab has come: what was placed
// in the library and what is left to place.
type ImportProgress struct {
	// Files and Bytes are what the import places; FilesDone and BytesDone,
	// what is placed already.
	Files, FilesDone int
	Bytes, BytesDone int64
	// Current is the name of the file being placed; empty between two files
	// and once the import ended.
	Current string
}

// Begun tells that an import started on the grab.
func (p ImportProgress) Begun() bool { return p.Files > 0 }

// BlockedRelease is a release that is not to be taken again for a media:
// it failed once (EF-15).
type BlockedRelease struct {
	ID      int64
	MediaID int64
	// MediaTitle is the title of the media, for whoever lists the
	// blocklist.
	MediaTitle  string
	ReleaseName string
	// Indexer is the name of the indexer the release came from.
	Indexer string
	// DownloadID is what the download client knew the release by.
	DownloadID string
	// InfoHash and GUID identify the release whatever its name (ADR 0035):
	// the info hash of a torrent, in lower case, and the identifier the
	// indexer gave it. Both are empty for a release blocked before they
	// were kept.
	InfoHash string
	GUID     string
	// Reason says why the release was blocked.
	Reason    string
	BlockedAt time.Time
}

// Blocked returns what puts the release of a failed grab on the blocklist
// of its media.
func (g Grab) Blocked(now time.Time) BlockedRelease {
	return BlockedRelease{
		MediaID:     g.MediaID,
		ReleaseName: g.ReleaseName,
		Indexer:     g.Indexer,
		DownloadID:  g.DownloadID,
		InfoHash:    infoHashOf(g),
		GUID:        g.GUID,
		Reason:      g.Message,
		BlockedAt:   now,
	}
}

// infoHashOf returns the info hash of the torrent of a grab, which the
// download client knows it by, or nothing for another protocol.
func infoHashOf(g Grab) string {
	if g.Protocol != DownloadTorrent {
		return ""
	}

	return strings.ToLower(strings.TrimSpace(g.DownloadID))
}

// Blocks reports whether a release is the one blocked.
func (b BlockedRelease) Blocks(release ReleaseInfo) bool {
	return ReleaseIdentity{Name: b.ReleaseName, Indexer: b.Indexer, InfoHash: b.InfoHash, GUID: b.GUID}.Is(release)
}

// ReleaseIdentity is what a release is recognised by when it is offered
// again (ADR 0035). Whatever is empty tells nothing.
type ReleaseIdentity struct {
	Name string
	// Indexer is the name of the indexer that gave the release its GUID.
	Indexer  string
	InfoHash string
	GUID     string
}

// Is reports whether a release is the one identified: the same name,
// whatever its case, the same info hash, or the same GUID at the same
// indexer.
func (i ReleaseIdentity) Is(release ReleaseInfo) bool {
	if name := strings.TrimSpace(release.Name); name != "" && strings.EqualFold(strings.TrimSpace(i.Name), name) {
		return true
	}
	if i.InfoHash != "" && strings.EqualFold(i.InfoHash, strings.TrimSpace(release.InfoHash)) {
		return true
	}

	return i.GUID != "" && i.GUID == release.GUID && strings.EqualFold(i.Indexer, release.Indexer)
}

// TriedReleases returns the releases whose files an import already weighed
// for a version (ADR 0082): those it brought into the library, and those it
// left out because the file held is better. Each is told once.
func TriedReleases(grabs []Grab, versionID int64) []ReleaseIdentity {
	var tried []ReleaseIdentity
	seen := map[ReleaseIdentity]bool{}
	for _, grab := range grabs {
		if grab.VersionID != versionID || grab.Status != GrabImported && grab.Status != GrabUnneeded {
			continue
		}
		identity := ReleaseIdentity{Name: grab.ReleaseName, Indexer: grab.Indexer, InfoHash: infoHashOf(grab), GUID: grab.GUID}
		if !seen[identity] {
			seen[identity] = true
			tried = append(tried, identity)
		}
	}

	return tried
}
