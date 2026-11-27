package fileops

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/Tsuky44/sorraa/internal/core"
)

// Dirs answers questions about directories on the local file system.
type Dirs struct{}

// IsDir tells whether path is an existing directory. A path that does not
// exist is not an error: it is simply not a directory.
func (Dirs) IsDir(path string) (bool, error) {
	info, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("look at %s: %w", path, err)
	}

	return info.IsDir(), nil
}

// Entries returns what the folder at path holds, by name. It returns an
// error wrapping fs.ErrNotExist when the folder is not there.
func (Dirs) Entries(path string) ([]core.FolderEntry, error) {
	listed, err := os.ReadDir(path)
	if err != nil {
		return nil, fmt.Errorf("read folder %s: %w", path, err)
	}

	entries := make([]core.FolderEntry, 0, len(listed))
	for _, entry := range listed {
		entries = append(entries, core.FolderEntry{Name: entry.Name(), Dir: entry.IsDir()})
	}

	return entries, nil
}

// Exists tells whether a file or a folder is at path. A path that is not
// there is not an error.
func (Dirs) Exists(path string) (bool, error) {
	_, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("look at %s: %w", path, err)
	}

	return true, nil
}

// VideoFiles returns the video files under root, by their path from root
// with slashes, at most limit of them, and whether there were more. The
// trash and the folders whose name starts with a dot are not looked into.
func (Dirs) VideoFiles(root string, limit int) ([]string, bool, error) {
	var files []string
	truncated := false
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			if path == root {
				return err
			}
			// A folder that cannot be read hides its files, not the others.
			return nil
		}
		if entry.IsDir() {
			if path != root && (strings.HasPrefix(entry.Name(), ".") || entry.Name() == TrashFolder) {
				return filepath.SkipDir
			}

			return nil
		}
		if !core.IsVideoFile(entry.Name()) {
			return nil
		}
		if len(files) == limit {
			truncated = true

			return filepath.SkipAll
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return nil //nolint:nilerr // a path that cannot be made relative is not one of the root
		}
		files = append(files, filepath.ToSlash(relative))

		return nil
	})
	if err != nil {
		return nil, false, fmt.Errorf("list videos of %s: %w", root, err)
	}

	return files, truncated, nil
}

// Videos returns every library video file under root (ignoring hidden files,
// the trash, system directories, extra/bonus folders and sample excerpts), by
// path relative to root with slashes. It returns an error wrapping
// fs.ErrNotExist when root does not exist.
func (Dirs) Videos(root string) ([]core.DownloadedFile, error) {
	info, err := os.Stat(root)
	if err != nil {
		return nil, fmt.Errorf("list videos of %s: %w", root, err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("list videos of %s: %w", root, fs.ErrInvalid)
	}

	var files []core.DownloadedFile
	err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			if path == root {
				return err
			}
			// A folder that cannot be read hides its files, not the others.
			return nil
		}
		if entry.IsDir() {
			if path != root && (strings.HasPrefix(entry.Name(), ".") || entry.Name() == TrashFolder ||
				core.IsIgnoredDir(entry.Name()) || core.IsExtraDir(entry.Name())) {
				return filepath.SkipDir
			}

			return nil
		}
		if strings.HasPrefix(entry.Name(), ".") || !core.IsVideoFile(entry.Name()) {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return nil //nolint:nilerr // an entry whose metadata cannot be read is skipped
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return nil //nolint:nilerr // a path that cannot be made relative is not one of the root
		}
		rel := filepath.ToSlash(relative)
		if core.IsSampleFile(rel, info.Size()) {
			return nil
		}
		files = append(files, core.DownloadedFile{Path: rel, Source: path, Size: info.Size()})

		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("list videos of %s: %w", root, err)
	}

	return files, nil
}

// ScanTop returns what root holds directly that a library scan looks
// into: its files and folders, leaving out those whose name starts with a
// dot, the trash and the folders of the system (ADR 0051). Files come
// without their size: asking it is one call to the system per file, which a
// slow share pays dearly.
func (Dirs) ScanTop(root string) ([]core.DiskEntry, error) {
	listed, err := os.ReadDir(root)
	if err != nil {
		return nil, fmt.Errorf("scan root %s: %w", root, err)
	}
	entries := make([]core.DiskEntry, 0, len(listed))
	for _, entry := range listed {
		if skippedByScan(entry) {
			continue
		}
		entries = append(entries, core.DiskEntry{Path: entry.Name(), Dir: entry.IsDir()})
	}

	return entries, nil
}

// ScanFolder returns the folder rel of root, then every file and folder
// under it, with slash-separated paths from root, leaving out what ScanTop
// leaves out. The size of a file is read only when sized says so of its
// path; the others have a size of 0.
func (Dirs) ScanFolder(root, rel string, sized func(rel string) bool) ([]core.DiskEntry, error) {
	start := filepath.Join(root, filepath.FromSlash(rel))
	var entries []core.DiskEntry
	err := filepath.WalkDir(start, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			if path == start {
				return err
			}
			// A folder that cannot be read hides its files, not the others.
			return nil
		}
		if path != start && skippedByScan(entry) {
			if entry.IsDir() {
				return filepath.SkipDir
			}

			return nil
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return nil //nolint:nilerr // unreachable relative path is skipped
		}
		found := core.DiskEntry{Path: filepath.ToSlash(relative), Dir: entry.IsDir()}
		if !found.Dir && sized(found.Path) {
			info, err := entry.Info()
			if err != nil {
				return nil //nolint:nilerr // unreadable entry metadata is skipped
			}
			found.Size = info.Size()
		}
		entries = append(entries, found)

		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("scan folder %s: %w", start, err)
	}

	return entries, nil
}

// FileSize returns the size of the file at path.
func (Dirs) FileSize(path string) (int64, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return 0, fmt.Errorf("size of %s: %w", path, err)
	}

	return info.Size(), nil
}

// skippedByScan tells the entries a library scan does not look at.
func skippedByScan(entry fs.DirEntry) bool {
	name := entry.Name()
	if strings.HasPrefix(name, ".") {
		return true
	}

	return entry.IsDir() && (name == TrashFolder || core.IsIgnoredDir(name))
}
