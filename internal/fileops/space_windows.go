//go:build windows

package fileops

import (
	"errors"
	"path/filepath"
	"syscall"

	"golang.org/x/sys/windows"
)

func freeBytes(path string) (int64, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, err
	}
	var available, total, free uint64
	if err := windows.GetDiskFreeSpaceEx(name, &available, &total, &free); err != nil {
		return 0, err
	}

	return int64(available), nil //nolint:gosec // a volume does not hold 8 EiB
}

// volumeOf returns the root of the volume path is on, mount points
// included.
func volumeOf(path string) (string, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	name, err := windows.UTF16PtrFromString(absolute)
	if err != nil {
		return "", err
	}
	buffer := make([]uint16, windows.MAX_PATH+1)
	if err := windows.GetVolumePathName(name, &buffer[0], uint32(len(buffer))); err != nil { //nolint:gosec // small
		return "", err
	}

	return windows.UTF16ToString(buffer), nil
}

func sameVolume(a, b string) (bool, error) {
	volumeA, err := volumeOf(a)
	if err != nil {
		return false, err
	}
	volumeB, err := volumeOf(b)
	if err != nil {
		return false, err
	}

	return volumeA == volumeB, nil
}

// isNoSpace tells an error of a disk that has no room left.
func isNoSpace(err error) bool {
	return errors.Is(err, windows.ERROR_DISK_FULL) || errors.Is(err, windows.ERROR_HANDLE_DISK_FULL) || errors.Is(err, syscall.ENOSPC)
}
