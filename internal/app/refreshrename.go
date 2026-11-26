package app

import (
	"context"
	"log/slog"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
)

// FileRenamer is the port to what renaming a file of the library needs.
type FileRenamer interface {
	// Rename never overwrites: a destination that holds a file is an error.
	Rename(ctx context.Context, root, from, to string) error
}

// RenameStore is the port to where the files of the library are recorded.
type RenameStore interface {
	RootFolder(ctx context.Context, id int64) (core.RootFolder, error)
	// MoveMediaFiles records the new path of the file of a root folder, for
	// every unit that holds it.
	MoveMediaFiles(ctx context.Context, rootFolderID int64, from, to string) error
}

// renaming gives their title to the files placed while the source had none
// (EF-31).
type renaming struct {
	store RenameStore
	files FileRenamer
	// events, when set, is told of the files renamed.
	events EventRecorder
	now    func() time.Time
	logger *slog.Logger
}

// WithRenaming makes a refresh rename the files that were placed under
// "Episode 4" once the source gives the episode its title. With events, the
// rename is written in the history of the media (ADR 0043).
func (r *Refresher) WithRenaming(store RenameStore, files FileRenamer, events EventRecorder) *Refresher {
	r.renaming = &renaming{store: store, files: files, events: events, now: r.now, logger: r.logger}

	return r
}

// run renames what the changes of a refresh call for. Nothing here fails the
// refresh: a file that cannot be renamed keeps its name and the reason is
// logged.
func (n *renaming) run(ctx context.Context, before, after core.Media, changes []core.Change) {
	renamed := false
	for _, change := range changes {
		renamed = renamed || change.Kind == core.ChangeUnitRenamed
	}
	if !renamed || before.Kind != core.MediaKindSeries {
		return
	}

	unitsBefore := make(map[int64]core.Unit, len(before.Units))
	for _, unit := range before.Units {
		unitsBefore[unit.ID] = unit
	}
	unitsAfter := make(map[int64]core.Unit, len(after.Units))
	for _, unit := range after.Units {
		unitsAfter[unit.ID] = unit
	}

	type location struct {
		root int64
		path string
	}
	done := map[location]bool{}
	var renamedTo []string
	for _, file := range before.Files {
		at := location{file.RootFolderID, file.Path}
		if done[at] {
			continue
		}
		done[at] = true

		var was, now []core.Unit
		for _, held := range before.Files {
			if held.RootFolderID != at.root || held.Path != at.path {
				continue
			}
			was = append(was, unitsBefore[held.UnitID])
			now = append(now, unitsAfter[held.UnitID])
		}
		target, changed := core.RenamedEpisodePath(file.Path, was, now)
		if !changed {
			continue
		}
		if n.rename(ctx, before.ID, at.root, at.path, target) {
			renamedTo = append(renamedTo, target)
		}
	}
	if len(renamedTo) > 0 && n.events != nil {
		event := core.Event{MediaID: before.ID, Kind: core.EventRenamed, Message: renamedMessage(renamedTo), At: n.now().UTC()}
		if err := n.events.RecordEvent(context.WithoutCancel(ctx), event); err != nil {
			n.logger.WarnContext(ctx, "rename not recorded in the history", "media_id", before.ID, "error", err)
		}
	}
}

// rename reports whether the file was renamed.
func (n *renaming) rename(ctx context.Context, mediaID, rootID int64, from, to string) bool {
	root, err := n.store.RootFolder(ctx, rootID)
	if err != nil {
		n.logger.WarnContext(ctx, "file not renamed", "media_id", mediaID, "path", from, "error", err)

		return false
	}
	if err := n.files.Rename(ctx, root.Path, from, to); err != nil {
		n.logger.WarnContext(ctx, "file not renamed", "media_id", mediaID, "path", from, "error", err)

		return false
	}
	if err := n.store.MoveMediaFiles(ctx, rootID, from, to); err != nil {
		n.logger.WarnContext(ctx, "renamed file not recorded", "media_id", mediaID, "path", to, "error", err)

		return false
	}
	n.logger.InfoContext(ctx, "file renamed with the title of its episode", "media_id", mediaID, "from", from, "to", to)

	return true
}
