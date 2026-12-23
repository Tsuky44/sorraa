package core

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Messages that follow a grab (ADR 0053, ADR 0062): on a service that can
// change a message it was sent, a grab is told by three messages, each of
// them new. The first follows its download, the second its import, the
// third says it is available.

// The bounds of following a download.
const (
	// LiveFor is how long a message follows its download before it is left
	// as it is.
	LiveFor = 7 * 24 * time.Hour
	// LiveStep is how far a download moves before its message changes
	// again; LiveQuiet, how long after any other move.
	LiveStep  = 0.05
	LiveQuiet = time.Minute
	// LiveAvailableFor is how long the message that says a grab is available
	// waits for the request it serves, to say it too.
	LiveAvailableFor = 10 * time.Minute
	// liveStuck is how long an import writes nothing before its message says
	// so.
	liveStuck = 30 * time.Second
	// progressCells is the width of the bar of a download.
	progressCells = 10
)

// LivePhase is which of the messages of a grab is the one followed.
type LivePhase string

// The messages of a grab, in their order.
const (
	LiveGrab      LivePhase = "grab"
	LiveImport    LivePhase = "import"
	LiveAvailable LivePhase = "available"
)

// DownloadStage is where a grab is on its way, as its message shows it.
type DownloadStage string

// The stages of a download.
const (
	StageTaken       DownloadStage = "taken"
	StageDownloading DownloadStage = "downloading"
	StageDownloaded  DownloadStage = "downloaded"
	// StageImporting is an import that places its files, in the message
	// that follows it.
	StageImporting DownloadStage = "importing"
	StageImported  DownloadStage = "imported"
	StageFailed    DownloadStage = "failed"
	// StageImportFailed is a download whose import failed: the import can
	// be relaunched, so the message is not over (ADR 0057).
	StageImportFailed DownloadStage = "import_failed"
	// StageUnneeded is a download that brings nothing better than what the
	// library holds (ADR 0084).
	StageUnneeded DownloadStage = "unneeded"
)

// Over reports a stage after which the message no longer changes.
func (s DownloadStage) Over() bool {
	return s == StageImported || s == StageFailed || s == StageUnneeded
}

// LiveMessage is a message a connection was sent for a grab, which changes
// as the download moves.
type LiveMessage struct {
	NotificationID int64
	GrabID         int64
	// Phase is which message of the grab it is.
	Phase LivePhase
	// EventID is the event that started the message: the grab, as it was
	// told, or the start of its import.
	EventID int64
	// RequestEventID is the event of a request served meanwhile, to say in
	// the message that tells the grab is available; 0 for none.
	RequestEventID int64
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
	// Since is when the grab came to its status, Downloaded when its download
	// was complete, zero when that is not known; Run says how far its import
	// is, nil when it does not run.
	Since      time.Time
	Downloaded time.Time
	Run        *ImportRun
}

// GrabProgressOf is the state of a grab; run says how far its import is, nil
// when it does not run.
func GrabProgressOf(grab Grab, run *ImportRun) GrabProgress {
	return GrabProgress{
		Status: grab.Status, Progress: grab.Progress, Size: grab.Size, Left: grab.Left, ETA: grab.ETA, Reason: grab.Message,
		Since: grab.StatusSince, Downloaded: grab.DownloadedAt, Run: run,
	}
}

// StageIn is where the grab is, as the message of a phase shows it: the one
// that follows the import tells it runs, the one of the grab that it waits.
func (s GrabProgress) StageIn(phase LivePhase) DownloadStage {
	if phase == LiveImport && s.Run != nil && s.Run.Begun() && s.Status.Importable() {
		return StageImporting
	}

	return s.Stage()
}

// ProgressIn is how far the grab is, from 0 to 1, as the message of a phase
// shows it: its download, or its import.
func (s GrabProgress) ProgressIn(phase LivePhase) float64 {
	if phase != LiveImport {
		return s.Progress
	}
	if s.Run == nil || s.Run.Bytes == 0 {
		return 0
	}

	return float64(s.Run.BytesDone) / float64(s.Run.Bytes)
}

// Stage is where the grab is: taken until its download moves, downloading,
// downloaded while it waits to be imported, then imported or failed.
func (s GrabProgress) Stage() DownloadStage {
	switch s.Status {
	case GrabImported:
		return StageImported
	case GrabImportFailed:
		return StageImportFailed
	case GrabUnneeded:
		return StageUnneeded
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

// LiveNotification is the message of a grab followed, at the state it is in:
// the message of the event that started it (the grab, or its import), its
// headline and tone those of its stage, the bar of its progress while it
// downloads or is imported, and what its imports or its failure said once it
// is over.
func LiveNotification(started DeliveredEvent, live LiveMessage, state GrabProgress, language string) NotificationMessage {
	message := NotificationOf(started, language)
	message.LiveKey = "grab-" + strconv.FormatInt(started.GrabID, 10)
	if live.Phase == LiveImport {
		// An import relaunched after a failure is another message.
		message.LiveKey = "import-" + strconv.FormatInt(started.ID, 10)
	}
	w := messageWords[message.Language]

	switch state.StageIn(live.Phase) {
	case StageTaken:
	case StageImporting:
		run := *state.Run
		if run.BytesDone > 0 {
			message.Headline = fmt.Sprintf(w[wordImporting], fmt.Sprintf(w["percent"], percentOf(state.ProgressIn(LiveImport))))
		}
		message.Progress = importLine(w, message.Language, run)
		if run.Files > 1 {
			message.Fields = append(message.Fields, MessageField{
				Name: w["file"], Value: fmt.Sprintf(w["file.of"], min(run.FilesDone+1, run.Files), run.Files),
			})
		}
	case StageDownloading, StageDownloaded:
		// Orange, the colour of the imports (ADR 0053), and said as what it
		// is: a download, then the wait for its import (ADR 0055).
		message.Tone = ToneImport
		message.Headline = fmt.Sprintf(w[wordDownloading], fmt.Sprintf(w["percent"], percentOf(downloaded(state))))
		if state.Stage() == StageDownloaded {
			message.Headline = w[wordWaitingImport]
			message.Fields = withDownloadTime(message.Fields, w, started, state)
		}
		message.Progress = progressLine(w, message.Language, state)
	case StageImported:
		message.Tone, message.Headline = ToneImport, w[string(EventImported)]
		if live.Upgraded {
			message.Tone, message.Headline = ToneUpgrade, w[string(EventUpgraded)]
			if live.Phase == LiveImport {
				message.Headline = w[string(EventImported)]
			}
		}
		switch {
		case live.Files > 1:
			message.Fields = append(message.Fields, MessageField{Name: w["files"], Value: fmt.Sprintf(w["files.imported"], live.Files)})
		case live.File != "":
			message.Fields = append(message.Fields, MessageField{Name: w["file"], Value: fileName(live.File)})
		}
		if took := state.Since.Sub(started.At); live.Phase == LiveImport && !state.Since.IsZero() && took >= 0 {
			message.Fields = append(message.Fields, MessageField{Name: w["took"], Value: formatTook(took)})
		}
	case StageFailed, StageImportFailed, StageUnneeded:
		message.Tone, message.Headline = ToneFailure, w[string(EventDownloadFailed)]
		switch state.Status {
		case GrabImportFailed:
			message.Headline = w[string(EventImportFailed)]
		case GrabUnneeded:
			message.Tone, message.Headline = ToneImport, w[wordUnneeded]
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
	parts := []string{progressBar(progress)}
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

// DownloadedNotification is what the message of a grab is left at once its
// import has a message of its own: a download over, and the time it took.
func DownloadedNotification(grabbed DeliveredEvent, state GrabProgress, language string) NotificationMessage {
	message := NotificationOf(grabbed, language)
	message.LiveKey = "grab-" + strconv.FormatInt(grabbed.GrabID, 10)
	w := messageWords[message.Language]
	state.Status = GrabCompleted
	message.Tone, message.Headline = ToneImport, w["downloaded.title"]
	message.Progress = progressLine(w, message.Language, state)
	message.Fields = withDownloadTime(message.Fields, w, grabbed, state)

	return message
}

// withDownloadTime adds to the fields of a grab how long its download took,
// from the moment it was taken, after the client it went to; nothing when
// its end is not known.
func withDownloadTime(fields []MessageField, w map[string]string, grabbed DeliveredEvent, state GrabProgress) []MessageField {
	took := state.Downloaded.Sub(grabbed.At)
	if state.Downloaded.IsZero() || took < 0 {
		return fields
	}
	at := len(fields)
	if client := slices.IndexFunc(fields, func(f MessageField) bool { return f.Name == w["client"] }); client >= 0 {
		at = client + 1
	}

	return slices.Insert(slices.Clone(fields), at, MessageField{Name: w["took"], Value: formatTook(took)})
}

// AvailableNotification is the message that says a grab imported can be
// watched: what it is, who asked for it when a request is served by it, and
// how long it took. started is the event its import began with, request that
// of the request, nil for none; since is when it was asked for, or when its
// release was taken, zero when neither is known.
func AvailableNotification(
	started DeliveredEvent, live LiveMessage, request *DeliveredEvent, since, at time.Time, language string,
) NotificationMessage {
	message := NotificationOf(started, language)
	w := messageWords[message.Language]
	message.LiveKey = "available-" + strconv.FormatInt(started.ID, 10)
	message.At, message.Tone, message.Headline, message.Release = at, ToneAvailable, w[wordAvailable], ""
	message.Body = w["available.new"]
	if live.Upgraded {
		message.Body = w["available.upgraded"]
	}
	if request != nil {
		words := messageWriter{language: message.Language, w: w, event: *request}
		message.Body = words.byRequester(wordAvailableBy, wordAvailableAnon)
	}
	message.Fields = nil
	if started.Quality != "" {
		message.Fields = append(message.Fields, MessageField{Name: w["quality"], Value: qualityName(started.Quality, started.MediaKind)})
	}
	if live.Files > 1 {
		message.Fields = append(message.Fields, MessageField{Name: w["files"], Value: strconv.Itoa(live.Files)})
	}
	if took := at.Sub(since); !since.IsZero() && took > 0 {
		message.Fields = append(message.Fields, MessageField{Name: w["available.took"], Value: formatTook(took)})
	}

	return message
}

// importLine draws how far an import is: a bar, the size written out of the
// whole, how fast, and the time left or why it does not move.
func importLine(w map[string]string, language string, run ImportRun) string {
	share := 0.0
	if run.Bytes > 0 {
		share = float64(run.BytesDone) / float64(run.Bytes)
	}
	parts := []string{progressBar(share), FormatSize(language, run.BytesDone) + " / " + FormatSize(language, run.Bytes)}
	switch {
	case run.Step == ImportFlushing:
		parts = append(parts, w["import.flushing"])
	case run.Step == ImportFinishing:
		parts = append(parts, w["import.finishing"])
	case run.Idle >= liveStuck:
		parts = append(parts, fmt.Sprintf(w["import.idle"], formatTook(run.Idle)))
	default:
		if run.Speed > 0 {
			parts = append(parts, fmt.Sprintf(w["speed"], FormatSize(language, run.Speed)))
		}
		if run.ETA > 0 {
			parts = append(parts, fmt.Sprintf(w["progress.left"], formatDuration(w, run.ETA)))
		}
	}

	return strings.Join(parts, " · ")
}

// progressBar draws a share, from 0 to 1.
func progressBar(share float64) string {
	full := int(math.Round(math.Max(0, math.Min(1, share)) * progressCells))

	return strings.Repeat("█", full) + strings.Repeat("░", progressCells-full)
}

// formatTook writes how long something took: 8 s, 4 min 12 s, 1 h 05 min.
func formatTook(took time.Duration) string {
	switch {
	case took < time.Minute:
		return fmt.Sprintf("%d s", int(took/time.Second))
	case took < time.Hour:
		return fmt.Sprintf("%d min %02d s", int(took/time.Minute), int(took%time.Minute/time.Second))
	default:
		return fmt.Sprintf("%d h %02d min", int(took/time.Hour), int(took%time.Hour/time.Minute))
	}
}
