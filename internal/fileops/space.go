package fileops

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/Tsuky44/sorraa/internal/core"
)

// existing returns path or, when it is not there yet, its nearest ancestor
// that is: the folder a volume is asked about before the file's own folder
// is created.
func existing(path string) (string, error) {
	for {
		if _, err := os.Stat(path); err == nil {
			return path, nil
		} else if !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}
		parent := filepath.Dir(path)
		if parent == path {
			return "", fs.ErrNotExist
		}
		path = parent
	}
}

// Free returns the bytes available to sorraa on the volume path is on. The
// path need not exist: its nearest existing folder is asked.
func (f *Files) Free(path string) (int64, error) {
	where, err := existing(path)
	if err != nil {
		return 0, fmt.Errorf("free space at %s: %w", path, err)
	}
	ask := freeBytes
	if f.probe != nil {
		ask = f.probe
	}
	free, err := ask(where)
	if err != nil {
		return 0, fmt.Errorf("free space at %s: %w", path, err)
	}

	return free, nil
}

// SameVolume tells whether two paths are on the same volume, which is where
// a hard link or a move costs no room. A path that is not there yet is
// taken as its nearest existing folder.
func (f *Files) SameVolume(a, b string) (bool, error) {
	whereA, err := existing(a)
	if err != nil {
		return false, fmt.Errorf("volume of %s: %w", a, err)
	}
	whereB, err := existing(b)
	if err != nil {
		return false, fmt.Errorf("volume of %s: %w", b, err)
	}
	same, err := sameVolume(whereA, whereB)
	if err != nil {
		return false, fmt.Errorf("compare volumes of %s and %s: %w", a, b, err)
	}

	return same, nil
}

// room checks that a file of the given size fits on the volume of the
// folder it is about to be written in. A volume that cannot be asked is
// taken to have the room: the copy itself will fail if it has not.
func (f *Files) room(folder string, size int64) error {
	free, err := f.Free(folder)
	if err != nil {
		return nil //nolint:nilerr // see above
	}
	if free < size {
		return fmt.Errorf("%w: %d bytes needed in %s, %d free", core.ErrNotEnoughSpace, size, folder, free)
	}

	return nil
}

// WithSpaceProbe makes the file operations ask probe, not the operating
// system, how many bytes a volume has free.
func (f *Files) WithSpaceProbe(probe func(path string) (int64, error)) *Files {
	f.probe = probe

	return f
}
