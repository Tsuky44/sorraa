package app

import (
	"context"
	"fmt"
	"path"
	"path/filepath"
	"slices"

	"github.com/Tsuky44/sorraa/internal/core"
)

// maxTrashFiles bounds a listing of the trash.
const maxTrashFiles = 1000

// TrashLibrary is the port to the library a file of the trash is put back
// into.
type TrashLibrary interface {
	// Media returns one media with its units, files and versions.
	Media(ctx context.Context, id int64) (core.Media, error)
	// DeleteMediaFile forgets a file of a media, not the file on disk.
	DeleteMediaFile(ctx context.Context, mediaID, fileID int64) error
	// MediaFilesAt counts the units that hold the file at a path of a root
	// folder.
	MediaFilesAt(ctx context.Context, rootFolderID int64, path string) (int, error)
}

// TrashMover is the port to moving a file in and out of the trash.
type TrashMover interface {
	// Trash moves a file of a root folder to its trash and returns where
	// it went, from the root folder.
	Trash(ctx context.Context, root, relative string) (string, error)
	// Restore moves a file of the trash to a path of its root folder; one
	// that holds a file is never overwritten.
	Restore(ctx context.Context, root, trashed, relative string) error
}

// WithRestore makes the trash able to put a file back into the library
// (ADR 0056).
func (t *Trash) WithRestore(library TrashLibrary, mover TrashMover, importer *FolderImporter) *Trash {
	t.library, t.mover, t.importer = library, mover, importer

	return t
}

// Files lists what the trash of every root folder holds, at most
// maxTrashFiles files.
func (t *Trash) Files(ctx context.Context) ([]core.TrashedFile, error) {
	folders, err := t.folders.RootFolders(ctx)
	if err != nil {
		return nil, fmt.Errorf("trash: %w", err)
	}
	var files []core.TrashedFile
	for _, folder := range folders {
		held, err := t.bin.TrashFiles(ctx, folder.Path)
		if err != nil {
			return nil, err
		}
		for _, file := range held {
			file.RootFolderID = folder.ID
			files = append(files, file)
		}
	}
	if len(files) > maxTrashFiles {
		files = files[:maxTrashFiles]
	}

	return files, nil
}

// TrashRestore asks for a file of the trash to be put back as the file of
// a media.
type TrashRestore struct {
	RootFolderID int64
	// Path is where the file is, from its root folder, as Files lists it.
	Path    string
	MediaID int64
}

// TrashRestored is a file put back.
type TrashRestored struct {
	MediaID int64
	// Path is where the file is now, from its root folder.
	Path    string
	Units   []core.Unit
	Quality core.Quality
	// Displaced is where the files it took the place of went, in the trash.
	Displaced []string
}

// Restore puts a file of the trash back as the file the first version of a
// media holds: beside the file held for its units, which goes to the trash
// in its turn unless another unit still holds it (ADR 0056). The name of
// the file tells its units, its quality and its languages.
//
// It returns core.ErrRootFolderNotFound, core.ErrTrashedFileNotFound,
// core.ErrMediaNotFound, or an error wrapping core.ErrInvalid for a file
// that is no film or episode of the media, or whose place is taken.
func (t *Trash) Restore(ctx context.Context, request TrashRestore) (TrashRestored, error) {
	if t.library == nil || t.mover == nil || t.importer == nil {
		return TrashRestored{}, fmt.Errorf("restore %q: the trash cannot put files back", request.Path)
	}
	root, err := t.rootOf(ctx, request.RootFolderID)
	if err != nil {
		return TrashRestored{}, fmt.Errorf("restore %q: %w", request.Path, err)
	}
	held, err := t.bin.TrashFiles(ctx, root.Path)
	if err != nil {
		return TrashRestored{}, fmt.Errorf("restore %q: %w", request.Path, err)
	}
	if !slices.ContainsFunc(held, func(file core.TrashedFile) bool { return file.Path == request.Path }) {
		return TrashRestored{}, fmt.Errorf("restore %q: %w", request.Path, core.ErrTrashedFileNotFound)
	}
	media, err := t.library.Media(ctx, request.MediaID)
	if err != nil {
		return TrashRestored{}, fmt.Errorf("restore %q: %w", request.Path, err)
	}
	if len(media.Versions) == 0 {
		return TrashRestored{}, fmt.Errorf("restore %q: %w: %s has no version", request.Path, core.ErrInvalid, media.Title)
	}
	version := media.Versions[0]
	named, match, err := t.importer.read(media, filepath.Join(root.Path, filepath.FromSlash(request.Path)))
	if err != nil {
		return TrashRestored{}, fmt.Errorf("restore %q: %w", request.Path, err)
	}

	// The file goes beside the one held for its units, or in the folder of
	// the media when none is.
	var displaced []core.MediaFile
	for _, unit := range match.Units {
		if file, found := media.FileOf(unit.ID, version.ID); found {
			displaced = append(displaced, file)
		}
	}
	destination := path.Base(request.Path)
	switch folder := folderOf(media, root.ID); {
	case len(displaced) > 0 && displaced[0].RootFolderID == root.ID:
		destination = path.Join(path.Dir(displaced[0].Path), destination)
	case folder != "":
		destination = folder + "/" + destination
	}
	taken, err := t.library.MediaFilesAt(ctx, root.ID, destination)
	if err != nil {
		return TrashRestored{}, fmt.Errorf("restore %q: %w", request.Path, err)
	}
	inTheWay := slices.ContainsFunc(displaced, func(file core.MediaFile) bool {
		return file.RootFolderID == root.ID && file.Path == destination
	})
	if taken > 0 && !inTheWay {
		return TrashRestored{}, fmt.Errorf("restore %q: %w: %q is the file of another unit", request.Path, core.ErrInvalid, destination)
	}

	restored := TrashRestored{MediaID: media.ID, Path: destination}
	for _, file := range displaced {
		if err := t.library.DeleteMediaFile(ctx, media.ID, file.ID); err != nil {
			return TrashRestored{}, fmt.Errorf("restore %q: %w", request.Path, err)
		}
	}
	// A file held for several of the units goes once.
	type place struct {
		rootID int64
		path   string
	}
	gone := map[place]bool{}
	for _, file := range displaced {
		at := place{file.RootFolderID, file.Path}
		if gone[at] {
			continue
		}
		gone[at] = true
		folder, err := t.rootOf(ctx, file.RootFolderID)
		if err != nil {
			// Its root folder is gone: there is nothing of it to move.
			continue
		}
		left, err := t.library.MediaFilesAt(ctx, file.RootFolderID, file.Path)
		if err != nil {
			return TrashRestored{}, fmt.Errorf("restore %q: %w", request.Path, err)
		}
		if left > 0 {
			// Another unit still holds it.
			continue
		}
		trashed, err := t.mover.Trash(ctx, folder.Path, file.Path)
		if err != nil {
			return TrashRestored{}, fmt.Errorf("restore %q: %w", request.Path, err)
		}
		if trashed != "" {
			restored.Displaced = append(restored.Displaced, trashed)
		}
	}
	if err := t.mover.Restore(ctx, root.Path, request.Path, destination); err != nil {
		return TrashRestored{}, fmt.Errorf("restore %q: %w", request.Path, err)
	}
	registered, err := t.importer.hold(ctx, media.ID, root, named, match, destination)
	if err != nil {
		return TrashRestored{}, fmt.Errorf("restore %q: the file is back at %q but not registered: %w", request.Path, destination, err)
	}
	restored.Units, restored.Quality = registered.Units, registered.Quality
	t.logger.InfoContext(ctx, "file put back from the trash", "media_id", media.ID, "path", destination, "displaced", len(restored.Displaced))

	return restored, nil
}

// rootOf returns a root folder, or core.ErrRootFolderNotFound.
func (t *Trash) rootOf(ctx context.Context, id int64) (core.RootFolder, error) {
	folders, err := t.folders.RootFolders(ctx)
	if err != nil {
		return core.RootFolder{}, err
	}
	for _, folder := range folders {
		if folder.ID == id {
			return folder, nil
		}
	}

	return core.RootFolder{}, core.ErrRootFolderNotFound
}
