package fileops

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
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
