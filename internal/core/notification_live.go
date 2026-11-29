package core

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

// A message that follows its download (ADR 0053): on a service that can
// change a message it was sent, a grab is one message that changes as its
// download moves, until the grab is over.

// The bounds of following a download.
const (
	// LiveFor is how long a message follows its download before it is left
	// as it is.
	LiveFor = 7 * 24 * time.Hour
	// LiveStep is how far a download moves before its message changes
	// again; LiveQuiet, how long after any other move.
	LiveStep  = 0.05
	LiveQuiet = time.Minute
	// progressCells is the width of the bar of a download.
	progressCells = 10
)

// DownloadStage is where a grab is on its way, as its message shows it.
type DownloadStage string

// The stages of a download.
const (
	StageTaken       DownloadStage = "taken"
	StageDownloading DownloadStage = "downloading"
	StageDownloaded  DownloadStage = "downloaded"
	StageImported    DownloadStage = "imported"
	StageFailed      DownloadStage = "failed"
	// StageImportFailed is a download whose import failed: the import can
	// be relaunched, so the message is not over (ADR 0057).
	StageImportFailed DownloadStage = "import_failed"
)

// Over reports a stage after which the message no longer changes.
func (s DownloadStage) Over() bool {
	return s == StageImported || s == StageFailed
}

// LiveMessage is a message a connection was sent for a grab, which changes
// as the download moves.
type LiveMessage struct {
	NotificationID int64
	GrabID         int64
	// EventID is the event that started the message: the grab, as it was
	// told.
	EventID int64
	// Ref is what the service knows the message by.
	Ref string
	// Stage and Progress are what the message last showed.
	Stage    DownloadStage
	Progress float64
	// Files counts the files of the grab imported so far, Upgraded tells
	// that one replaced a file held, File is where the last one went and
	// Reason why the grab failed, as the events folded into the message
	// said.
	Files    int
	Upgraded bool
	File     string
	Reason   string
	// Since is when the message was sent, UpdatedAt when it last changed.
	Since     time.Time
	UpdatedAt time.Time
}

// Fold adds an event of the grab to what the message knows: an import, an
// upgrade or a failure. It reports whether the event is one of the grab
// the message tells.
func (l *LiveMessage) Fold(event DeliveredEvent) bool {
	switch event.Kind {
	case EventImported, EventUpgraded:
		l.Files++
		l.Upgraded = l.Upgraded || event.Kind == EventUpgraded
		l.File = event.Message
	case EventDownloadFailed, EventImportFailed:
		l.Reason = event.Message
	default:
		return false
	}

	return true
}

// Due reports whether a message showing a stage and a progress is to be
// changed now: its stage changed, the download moved by LiveStep, or moved
// at all LiveQuiet after the last change.
func (l LiveMessage) Due(stage DownloadStage, progress float64, now time.Time) bool {
	moved := math.Abs(progress - l.Progress)
	switch {
	case stage != l.Stage:
		return true
	case moved >= LiveStep-1e-9:
		return true
	default:
		return moved > 0 && now.Sub(l.UpdatedAt) >= LiveQuiet
	}
}

// GrabProgress is how far the download of a grab is, as the download
// client last said (ADR 0050).
type GrabProgress struct {
	Status   GrabStatus
	Progress float64
	Size     int64
	Left     int64
	ETA      time.Duration
	// Reason says why the grab failed.
	Reason string
}

// GrabProgressOf is the state of a grab.
func GrabProgressOf(grab Grab) GrabProgress {
	return GrabProgress{
		Status: grab.Status, Progress: grab.Progress, Size: grab.Size, Left: grab.Left, ETA: grab.ETA, Reason: grab.Message,
	}
}

// Stage is where the grab is: taken until its download moves, downloading,
// downloaded while it waits to be imported, then imported or failed.
func (s GrabProgress) Stage() DownloadStage {
	switch s.Status {
	case GrabImported:
		return StageImported
	case GrabImportFailed:
		return StageImportFailed
	case GrabFailed, GrabMissing:
		return StageFailed
	case GrabCompleted:
		return StageDownloaded
	case GrabDownloading:
		return StageDownloading
	default:
		if s.Progress > 0 {
			return StageDownloading
		}

		return StageTaken
	}
}

// LiveNotification is the message of a grab followed, at the state its
// download is in: the message of the grab (grabbed), its headline and tone
// those of its stage, the bar of its progress while it downloads, and what
// its imports or its failure said once it is over.
func LiveNotification(grabbed DeliveredEvent, live LiveMessage, state GrabProgress, language string) NotificationMessage {
	message := NotificationOf(grabbed, language)
	message.LiveKey = "grab-" + strconv.FormatInt(grabbed.GrabID, 10)
	w := messageWords[message.Language]

	switch state.Stage() {
	case StageTaken:
	case StageDownloading, StageDownloaded:
		// Orange, the colour of the imports (ADR 0053), and said as what it
		// is: a download, then the wait for its import (ADR 0055).
		message.Tone = ToneImport
		message.Headline = fmt.Sprintf(w[wordDownloading], fmt.Sprintf(w["percent"], percentOf(downloaded(state))))
		if state.Stage() == StageDownloaded {
			message.Headline = w[wordWaitingImport]
		}
		message.Progress = progressLine(w, message.Language, state)
	case StageImported:
		message.Tone, message.Headline = ToneImport, w[string(EventImported)]
		if live.Upgraded {
			message.Tone, message.Headline = ToneUpgrade, w[string(EventUpgraded)]
		}
		switch {
		case live.Files > 1:
			message.Fields = append(message.Fields, MessageField{Name: w["files"], Value: fmt.Sprintf(w["files.imported"], live.Files)})
		case live.File != "":
			message.Fields = append(message.Fields, MessageField{Name: w["file"], Value: fileName(live.File)})
		}
	case StageFailed, StageImportFailed:
		message.Tone, message.Headline = ToneFailure, w[string(EventDownloadFailed)]
		if state.Status == GrabImportFailed {
			message.Headline = w[string(EventImportFailed)]
		}
		reason := live.Reason
		if reason == "" {
			reason = state.Reason
		}
		if reason != "" {
			message.Fields = append([]MessageField{{Name: w["reason"], Value: failureReasonIn(message.Language, reason)}}, message.Fields...)
		}
	}

	return message
}

// downloaded is the progress a state shows: whole once downloaded.
func downloaded(state GrabProgress) float64 {
	if state.Stage() == StageDownloaded {
		return 1
	}

	return state.Progress
}

// progressLine draws how far a download is: a bar, the size done out of the
// whole, and the time left or why it does not move.
func progressLine(w map[string]string, language string, state GrabProgress) string {
	progress := downloaded(state)
	full := int(math.Round(math.Max(0, math.Min(1, progress)) * progressCells))
	parts := []string{strings.Repeat("█", full) + strings.Repeat("░", progressCells-full)}
	if state.Size > 0 {
		done := state.Size - state.Left
		if state.Stage() == StageDownloaded || done > state.Size || done < 0 {
			done = state.Size
		}
		parts = append(parts, FormatSize(language, done)+" / "+FormatSize(language, state.Size))
	}
	switch {
	case state.Stage() == StageDownloaded:
		parts = append(parts, w[wordDownloaded])
	case state.Status == GrabStalled:
		parts = append(parts, w["progress.stalled"])
	case state.Status == GrabPaused:
		parts = append(parts, w["progress.paused"])
	case state.Status == GrabQueued:
		parts = append(parts, w["progress.queued"])
	case state.ETA > 0:
		parts = append(parts, fmt.Sprintf(w["progress.left"], formatDuration(w, state.ETA)))
	}

	return strings.Join(parts, " · ")
}
