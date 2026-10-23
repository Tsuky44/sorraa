//go:build !windows

package fileops

import (
	"fmt"

	"golang.org/x/sys/unix"
)

// FreeSpace returns the bytes free to sorraa and the bytes in total of the
// disk path is on.
func (Dirs) FreeSpace(path string) (free, total uint64, err error) {
	var stat unix.Statfs_t
	if err := unix.Statfs(path, &stat); err != nil {
		return 0, 0, fmt.Errorf("measure the disk of %s: %w", path, err)
	}
	size := uint64(stat.Bsize) //nolint:gosec // a block size is positive

	return stat.Bavail * size, stat.Blocks * size, nil
}
