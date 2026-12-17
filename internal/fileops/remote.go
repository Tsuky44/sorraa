package fileops

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"

	"github.com/Tsuky44/sorraa/internal/core"
)

// ErrNoRemoteShares reports a file operation on a remote share while
// sorraa was wired without any.
var ErrNoRemoteShares = errors.New("remote shares are not available")

// ShareOpener is the port to the connections of remote shares (ADR 0019).
type ShareOpener interface {
	// Open connects to the share; the caller closes the connection.
	Open(ctx context.Context, id int64) (core.RemoteFS, error)
}

// WithShares lets the file operations reach remote shares through opener.
func (f *Files) WithShares(opener ShareOpener) *Files {
	f.shares = opener

	return f
}

// OpenShare connects to a remote share. The caller closes the connection
// when the import it serves ends.
func (f *Files) OpenShare(ctx context.Context, id int64) (core.RemoteFS, error) {
	if f.shares == nil {
		return nil, ErrNoRemoteShares
	}

	return f.shares.Open(ctx, id)
}

// ListRemote returns the files at path on a remote share: the file itself,
// or every file under the folder. It returns an error wrapping
// fs.ErrNotExist when nothing is there.
func (f *Files) ListRemote(ctx context.Context, remote core.RemoteFS, shareID int64, folder string) ([]core.DownloadedFile, error) {
	entries, err := remote.List(ctx, folder)
	if err != nil {
		return nil, fmt.Errorf("list files: %w", err)
	}
	if len(entries) > maxEntries {
		return nil, fmt.Errorf("list files: more than %d files", maxEntries)
	}

	files := make([]core.DownloadedFile, 0, len(entries))
	for _, entry := range entries {
		file := core.DownloadedFile{Path: path.Base(folder), Source: folder, Size: entry.Size, RemoteShareID: shareID}
		if entry.Path != "" {
			file.Path, file.Source = entry.Path, path.Join(folder, entry.Path)
		}
		files = append(files, file)
	}

	return files, nil
}

// PlaceFromRemote brings a file of a remote share into root, at the
// relative path given with slashes. A hard link cannot cross machines: the
// file is copied whole, and with the mode "move" removed from the share
// once the copy is there. A file that is already there with the same size
// is done; another is never overwritten: ErrDestinationExists. watch is told
// how far the copy has come; it may be nil.
func (f *Files) PlaceFromRemote(
	ctx context.Context, remote core.RemoteFS, mode core.ImportMode, source string, size int64, root, relative string,
	watch core.CopyWatch,
) (core.FileOperationKind, error) {
	destination, err := within(root, relative)
	if err != nil {
		return "", err
	}
	there, err := os.Stat(destination)
	switch {
	case err == nil && !there.IsDir() && there.Size() == size:
		return core.FileOperationCopy, nil
	case err == nil:
		return "", ErrDestinationExists
	case !errors.Is(err, fs.ErrNotExist):
		return "", fmt.Errorf("look at the destination: %w", err)
	}

	operation := core.FileOperation{Kind: core.FileOperationCopy, Source: "remote:" + source, Destination: destination}
	err = f.journaled(ctx, operation, func() error {
		if err := os.MkdirAll(filepath.Dir(destination), 0o755); err != nil { //nolint:gosec // media servers read the library under other users
			return fmt.Errorf("create folder: %w", err)
		}
		if err := f.room(filepath.Dir(destination), size); err != nil {
			return err
		}
		in, err := remote.Open(ctx, source)
		if err != nil {
			return fmt.Errorf("open source: %w", err)
		}
		// Some hosts serve one transfer at a time: the source is closed
		// before the share is asked anything else.
		written := writeWhole(ctx, in, size, destination, watch)
		closed := in.Close()
		if written != nil {
			return written
		}
		if closed != nil {
			_ = os.Remove(destination)

			return fmt.Errorf("finish reading source: %w", closed)
		}
		if mode == core.ImportMove {
			if err := remote.Remove(ctx, source); err != nil {
				return fmt.Errorf("remove the original from the share: %w", err)
			}
		}

		return nil
	})
	if err != nil {
		return "", fmt.Errorf("place %s: %w", relative, err)
	}

	return core.FileOperationCopy, nil
}
