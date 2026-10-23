//go:build windows

package fileops

import (
	"fmt"

	"golang.org/x/sys/windows"
)

// FreeSpace returns the bytes free to sorraa and the bytes in total of the
// disk path is on.
func (Dirs) FreeSpace(path string) (free, total uint64, err error) {
	address, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, 0, fmt.Errorf("measure the disk of %s: %w", path, err)
	}
	var available, size, totalFree uint64
	if err := windows.GetDiskFreeSpaceEx(address, &available, &size, &totalFree); err != nil {
		return 0, 0, fmt.Errorf("measure the disk of %s: %w", path, err)
	}

	return available, size, nil
}
