package fileops

import (
	"errors"
	"fmt"
	"io/fs"
	"os"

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
