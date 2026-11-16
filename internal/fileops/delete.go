package fileops

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/Tsuky44/sorraa/internal/core"
)

// Delete removes for good the file at the relative path of root, then each
// folder above it, root excluded, that no longer holds a video: the artwork,
// .nfo and subtitles left beside it go with it. A file that is not there is
// nothing to delete. Removing a title is meant to free room, which the trash
// did not (ADR 0031). Unlike the other operations it is not journaled: an
// unlink is whole or not done, there is nothing for Recover to settle.
func (f *Files) Delete(ctx context.Context, root, relative string) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("delete %s: %w", relative, err)
	}
	source, err := within(root, relative)
	if err != nil {
		return err
	}
	if err := os.Remove(source); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("delete %s: %w", relative, err)
	}

	root = filepath.Clean(root)
	for dir := filepath.Dir(source); strings.HasPrefix(dir, root+string(filepath.Separator)); dir = filepath.Dir(dir) {
		if holdsVideo(dir) {
			return nil
		}
		if err := os.RemoveAll(dir); err != nil {
			return fmt.Errorf("delete %s: remove its folder: %w", relative, err)
		}
	}

	return nil
}

// holdsVideo tells whether a video is left under dir. A folder that cannot
// be read counts as holding one: in doubt, nothing goes.
func holdsVideo(dir string) bool {
	found := false
	err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) && path == dir {
				return filepath.SkipAll
			}
			found = true

			return filepath.SkipAll
		}
		if !entry.IsDir() && core.IsVideoFile(entry.Name()) {
			found = true

			return filepath.SkipAll
		}

		return nil
	})

	return found || (err != nil && !errors.Is(err, fs.ErrNotExist))
}
