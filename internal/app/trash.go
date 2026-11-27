package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
)

// JobEmptyTrash empties, each day at midnight, the trash of every root
// folder: the files an upgrade replaced only stay there for the day
// (EF-33, ADR 0031).
const JobEmptyTrash = "trash.empty"

// TrashFolders is the port to the root folders whose trash is emptied.
type TrashFolders interface {
	RootFolders(ctx context.Context) ([]core.RootFolder, error)
}

// TrashBin is the port to the trash of a root folder.
type TrashBin interface {
	TrashContents(ctx context.Context, root string) (core.TrashContents, error)
	EmptyTrash(ctx context.Context, root string, keepFrom time.Time) (core.TrashContents, error)
	// TrashFiles lists the files the trash of a root folder holds, their
	// path from the root folder.
	TrashFiles(ctx context.Context, root string) ([]core.TrashedFile, error)
}

// Trash is the use cases of the trash of the root folders: what it holds,
// emptying it on demand, and at midnight.
type Trash struct {
	folders TrashFolders
	bin     TrashBin
	now     func() time.Time
	logger  *slog.Logger

	// What putting a file back needs (ADR 0056); nil until WithRestore.
	library  TrashLibrary
	mover    TrashMover
	importer *FolderImporter
}

// NewTrash wires the trash use cases to their ports.
func NewTrash(folders TrashFolders, bin TrashBin, now func() time.Time, logger *slog.Logger) *Trash {
	return &Trash{folders: folders, bin: bin, now: now, logger: logger}
}

// Contents returns what the trash of every root folder holds.
func (t *Trash) Contents(ctx context.Context) (core.TrashContents, error) {
	var total core.TrashContents
	err := t.eachRoot(ctx, func(root string) error {
		contents, err := t.bin.TrashContents(ctx, root)
		total = total.Add(contents)

		return err
	})

	return total, err
}

// Empty deletes for good everything the trash holds, the day under way
// included: a person asked for it. It returns what was freed.
func (t *Trash) Empty(ctx context.Context) (core.TrashContents, error) {
	freed, err := t.empty(ctx, t.now().AddDate(0, 0, 1))
	t.logger.InfoContext(ctx, "trash emptied on demand", "files", freed.Files, "bytes", freed.Bytes)

	return freed, err
}

// EmptyJob is the handler of JobEmptyTrash: every day before the one under
// way goes.
func (t *Trash) EmptyJob(ctx context.Context, _ string) error {
	freed, err := t.empty(ctx, t.now())
	if freed.Files > 0 {
		t.logger.InfoContext(ctx, "trash emptied", "files", freed.Files, "bytes", freed.Bytes)
	}

	return err
}

func (t *Trash) empty(ctx context.Context, keepFrom time.Time) (core.TrashContents, error) {
	var total core.TrashContents
	err := t.eachRoot(ctx, func(root string) error {
		freed, err := t.bin.EmptyTrash(ctx, root, keepFrom)
		total = total.Add(freed)

		return err
	})

	return total, err
}

// eachRoot calls do for each root folder. One that fails does not keep the
// others from being done; the error says which failed.
func (t *Trash) eachRoot(ctx context.Context, do func(root string) error) error {
	folders, err := t.folders.RootFolders(ctx)
	if err != nil {
		return fmt.Errorf("trash: %w", err)
	}
	var failed []error
	for _, folder := range folders {
		if err := do(folder.Path); err != nil {
			failed = append(failed, err)
		}
	}

	return errors.Join(failed...)
}
