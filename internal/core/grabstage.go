package core

import "time"

// ImportFailure says why an import failed, as a value a client can say in
// its own words and act on (ADR 0054); empty when the last import did not
// fail.
type ImportFailure string

// Why an import fails.
const (
	// ImportMediaGone and ImportVersionGone: what the release was taken for
	// left the library.
	ImportMediaGone   ImportFailure = "media_gone"
	ImportVersionGone ImportFailure = "version_gone"
	// ImportNoRootFolder and ImportRootFolderGone: there is nowhere to put
	// the files.
	ImportNoRootFolder   ImportFailure = "no_root_folder"
	ImportRootFolderGone ImportFailure = "root_folder_gone"
	// ImportNoDownloadPath: the client did not say where the download is.
	ImportNoDownloadPath ImportFailure = "no_download_path"
	// ImportShareUnreachable: the remote share of the download cannot be
	// opened.
	ImportShareUnreachable ImportFailure = "share_unreachable"
	// ImportPathNotFound: nothing is where the client says the download is;
	// a path mapping is likely missing.
	ImportPathNotFound ImportFailure = "path_not_found"
	// ImportNoMatchingFile: no video of the download is a film or an
	// episode of the media.
	ImportNoMatchingFile ImportFailure = "no_matching_file"
	// ImportNoRoom: the volume of the root folder has no room for it.
	ImportNoRoom ImportFailure = "no_room"
	// ImportNotVerified: the file placed is not the one downloaded.
	ImportNotVerified ImportFailure = "not_verified"
	// ImportNotAnUpgrade: the version holds a file the profile does not
	// replace by any of the download (ADR 0057): the grab is unneeded, not
	// failed (ADR 0084).
	ImportNotAnUpgrade ImportFailure = "not_an_upgrade"
	// ImportError: anything else, unexpected.
	ImportError ImportFailure = "error"
)

// QueuedJob is a job waiting in the queue, as a listing of the queue reads
// it: what it works on, when it is due, and how its last tries went.
type QueuedJob struct {
	Key   string
	RunAt time.Time
	// Attempts counts the tries that stopped on an error; LastError is the
	// last of those errors.
	Attempts  int
	LastError string
}

// The statuses each tab of the activity lists its grabs by (ADR 0054): the
// queue holds what is not in the library yet and not given up, the ended
// grabs the rest.
var (
	activeStatuses  = []GrabStatus{GrabSent, GrabQueued, GrabDownloading, GrabPaused, GrabStalled}
	inQueueStatuses = []GrabStatus{GrabSent, GrabQueued, GrabDownloading, GrabPaused, GrabStalled, GrabCompleted, GrabImportFailed}
	endedStatuses   = []GrabStatus{GrabCompleted, GrabFailed, GrabMissing, GrabImported, GrabImportFailed, GrabUnneeded}
	settledStatuses = []GrabStatus{GrabFailed, GrabMissing, GrabImported, GrabUnneeded}
)

// GrabScope returns the statuses of the grabs the selection keeps, whatever
// its criteria ask for: those its tab lists, those still followed or those
// no longer followed; nil for any.
func (s ActivitySelection) GrabScope() []GrabStatus {
	switch {
	case s.Tab == ActivityQueue:
		return inQueueStatuses
	case s.Tab == ActivityEnded:
		return settledStatuses
	case s.Active:
		return activeStatuses
	case s.Ended:
		return endedStatuses
	default:
		return nil
	}
}
