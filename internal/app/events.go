package app

import (
	"context"
	"strconv"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
)

// EventRecorder is the port to the history (EF-41), for the use cases that
// only add to it.
type EventRecorder interface {
	RecordEvent(ctx context.Context, event core.Event) error
}

// renamedEvent is the line of history of a renaming of the files of a media:
// one per media and pass (ADR 0043), which keeps every file it moved (ADR
// 0069).
func renamedEvent(mediaID int64, files []core.RenamedFile, at time.Time) core.Event {
	paths := make([]string, 0, len(files))
	for _, file := range files {
		paths = append(paths, file.To)
	}

	return core.Event{MediaID: mediaID, Kind: core.EventRenamed, Message: renamedMessage(paths), Renames: files, At: at.UTC()}
}

// renamedMessage is the message of a rename of the files of a media (ADR
// 0039): the new path of the one file renamed, or how many were.
func renamedMessage(paths []string) string {
	if len(paths) == 1 {
		return paths[0]
	}

	return strconv.Itoa(len(paths)) + " files"
}
