package core

import "time"

// EventKind names what happened to a media.
type EventKind string

// The kinds of event of the history of a media (EF-41).
const (
	// EventSearched: an automatic search ran and found nothing to take;
	// Message says what it was for.
	EventSearched EventKind = "searched"
	// EventGrabbed: a release was handed to a download client.
	EventGrabbed EventKind = "grabbed"
	// EventImported: a downloaded file was brought into the library;
	// Message is where.
	EventImported EventKind = "imported"
	// EventUpgraded: a downloaded file replaced the one the version held,
	// which went to the trash; Message is where the new one is.
	EventUpgraded EventKind = "upgraded"
	// EventImportStarted: an import begins to place files (ADR 0062). It is
	// what starts the message that follows the import: no webhook is sent
	// it, no person chooses it or reads it in the history.
	EventImportStarted EventKind = "import_started"
	// EventDownloadFailed: a download failed or was given up on; its
	// release is on the blocklist. Message says why.
	EventDownloadFailed EventKind = "download_failed"
	// EventDownloadStuck: StuckLimit downloads are stuck for a unit, and no
	// release is looked for past them until its user relaunches the search
	// (ADR 0066). Message is how many.
	EventDownloadStuck EventKind = "download_stuck"
	// EventImportFailed: a completed download could not be brought into
	// the library. Message says why.
	EventImportFailed EventKind = "import_failed"
	// EventRequestChanged: a request is served further or less than it was
	// when its companion was last told, without a grab or an import to say
	// so (a file removed, a rescan, a season that came out). Message says
	// the new state.
	EventRequestChanged EventKind = "request_changed"
	// EventRequested: a request was made for the media (ADR 0053). Like
	// EventRequestChanged it is for the webhooks and the notifications, not
	// for the history a person reads; Message says which request.
	EventRequested EventKind = "requested"
	// EventRenamed: files of a media were renamed. Message is the new path
	// when one file was, "<n> files" when several (ADR 0043).
	EventRenamed EventKind = "renamed"
	// EventDeleted: a media or a season was taken out of the library.
	// Message is DeletedWithFiles or DeletedFilesKept. The event of a media
	// removed whole outlives it: it carries no MediaID but Removed.
	EventDeleted EventKind = "deleted"
	// EventLibraryRenamed: a rename of the library ended, done or stopped
	// (ADR 0075). It is about no media: LibraryRename says what it came to.
	// It is for the person told renamed events, in one message, not for the
	// history a person reads nor for the webhooks.
	EventLibraryRenamed EventKind = "library_renamed"
	// EventLibraryTidied: a removal of tidy findings run in the background
	// ended, done or stopped (ADR 0076). Like EventLibraryRenamed it is
	// about no media, LibraryTidy says what it came to, and it is for a
	// person only.
	EventLibraryTidied EventKind = "library_tidied"
	// EventExistingImported: an import of existing folders ended, the
	// folders imported one after the other from the screen that lists
	// them (ADR 0078). Like EventLibraryRenamed it is about no media,
	// ExistingImport says what it came to, and it is for a person only.
	EventExistingImported EventKind = "existing_imported"
)

// What the message of an EventDeleted says of the files.
const (
	DeletedWithFiles = "files deleted"
	DeletedFilesKept = "files kept"
)

// RemovedMedia is what a media was, kept by the event of its removal, which
// outlives the media and its history (ADR 0043).
type RemovedMedia struct {
	ID     int64
	Kind   MediaKind
	Title  string
	Year   int
	TMDBID int64
	TVDBID int64
	IMDBID string
}

// Event is one line of the history of a media: what was searched, grabbed,
// imported, upgraded, and what went wrong.
type Event struct {
	ID      int64
	MediaID int64
	// MediaTitle is the title of the media, for whoever lists events.
	MediaTitle string
	// UnitID is the film, season or episode the event is about; 0 for
	// the whole media.
	UnitID int64
	Kind   EventKind
	// ReleaseName, Quality, Indexer and DownloadClient say what release
	// the event is about, when it is about one.
	ReleaseName    string
	Quality        Quality
	Indexer        string
	DownloadClient string
	// Message says what happened: a path, a reason.
	Message string
	At      time.Time
	// RequestID is the request the event is about, for the events that are
	// about one; 0 otherwise.
	RequestID int64
	// GrabID and Size are the grab the event is about and the size of its
	// release, for the events a grab writes (ADR 0053); 0 otherwise, and for
	// the events written before.
	GrabID int64
	Size   int64

	// What the event keeps of what happened (ADR 0039), nil when it keeps
	// nothing: the choice of a grab, the file an import replaced, what a
	// failure led to.
	Choice      *Choice
	Replacement *Replacement
	Failure     *FailureOutcome

	// Removed is what the media was, for the removal of a whole media;
	// nil otherwise.
	Removed *RemovedMedia

	// Renames are the files a renamed event moved (ADR 0069); none for
	// every other kind of event, and for the renamed events written before.
	Renames []RenamedFile
	// Bulk tells an event written by a run over the library, a rename
	// (ADR 0075), a removal of tidy findings (ADR 0076) or an import of
	// existing folders (ADR 0078), which a person is told of by the summary
	// of that run.
	Bulk bool
	// LibraryRename is what a rename of the library came to, for an
	// EventLibraryRenamed.
	LibraryRename *LibraryRenameSummary
	// LibraryTidy is what a removal of tidy findings came to, for an
	// EventLibraryTidied.
	LibraryTidy *LibraryTidySummary
	// ExistingImport is what an import of existing folders came to, for an
	// EventExistingImported.
	ExistingImport *ExistingImportSummary
}

// RenamedFile is one file of a media that a renaming moved: where it was and
// where it is, relative to its root folder, and the first unit it holds (0
// when it holds none the media still has).
type RenamedFile struct {
	UnitID int64
	From   string
	To     string
}

// Event returns the line of history a grab stands for, of the kind and
// with the message given.
func (g Grab) Event(kind EventKind, message string, at time.Time) Event {
	return Event{
		MediaID:        g.MediaID,
		UnitID:         g.UnitID,
		Kind:           kind,
		ReleaseName:    g.ReleaseName,
		Indexer:        g.Indexer,
		DownloadClient: g.DownloadClient,
		GrabID:         g.ID,
		Size:           g.Size,
		Message:        message,
		Choice:         eventChoice(kind, g.Choice),
		At:             at,
	}
}

// eventChoice is the choice an event of a grab keeps: that of the grab, for
// the event that tells it was taken.
func eventChoice(kind EventKind, choice *Choice) *Choice {
	if kind != EventGrabbed {
		return nil
	}

	return choice
}
