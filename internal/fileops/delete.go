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

// ErrFolderHoldsVideo reports that a folder cannot be removed because a video
// file still sits inside it.
var ErrFolderHoldsVideo = errors.New("folder still holds a video")

// DeleteDir removes a directory under root that contains no video files, along
// with any empty parent folders left behind (root excluded).
func (f *Files) DeleteDir(ctx context.Context, root, relative string) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("delete dir %s: %w", relative, err)
	}
	cleanRel := strings.Trim(relative, "/")
	if cleanRel == "" || cleanRel == "." {
		return fmt.Errorf("delete dir %s: %w", relative, ErrOutsideRoot)
	}
	target, err := within(root, cleanRel)
	if err != nil {
		return err
	}
	info, err := os.Stat(target)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("delete dir %s: %w", relative, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("delete dir %s: not a directory", relative)
	}
	if holdsVideo(target) {
		return fmt.Errorf("delete dir %s: %w", relative, ErrFolderHoldsVideo)
	}
	if err := os.RemoveAll(target); err != nil {
		return fmt.Errorf("delete dir %s: %w", relative, err)
	}

	return removeEmptyParents(root, filepath.Dir(target))
}

// PruneEmptyDirs removes empty directories above the given relative file path,
// stopping at the first non-empty directory or the root folder itself.
func (f *Files) PruneEmptyDirs(ctx context.Context, root, relativeFile string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	target, err := within(root, relativeFile)
	if err != nil {
		return err
	}

	return removeEmptyParents(root, filepath.Dir(target))
}

func removeEmptyParents(root, startDir string) error {
	cleanRoot := filepath.Clean(root)
	for dir := startDir; strings.HasPrefix(dir, cleanRoot+string(filepath.Separator)); dir = filepath.Dir(dir) {
		err := os.Remove(dir)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			// Directory is not empty (or cannot be removed): stop walking up.
			return nil //nolint:nilerr // non-empty parent directories are intentionally kept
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
