package app

import (
	"context"
	"strconv"

	"github.com/Tsuky44/sorraa/internal/core"
)

// EventRecorder is the port to the history (EF-41), for the use cases that
// only add to it.
type EventRecorder interface {
	RecordEvent(ctx context.Context, event core.Event) error
}

// renamedMessage is the message of a rename of the files of a media (ADR
// 0039): the new path of the one file renamed, or how many were.
func renamedMessage(paths []string) string {
	if len(paths) == 1 {
		return paths[0]
	}

	return strconv.Itoa(len(paths)) + " files"
}
