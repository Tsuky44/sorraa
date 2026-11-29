//go:build !windows

package fileops

import (
	"errors"
	"fmt"
	"os"
	"syscall"
)

func freeBytes(path string) (int64, error) {
	var stat syscall.Statfs_t
	if err := syscall.Statfs(path, &stat); err != nil {
		return 0, err
	}

	return int64(stat.Bavail) * int64(stat.Bsize), nil //nolint:gosec,unconvert // field types differ by platform
}

func sameVolume(a, b string) (bool, error) {
	device := func(path string) (any, error) {
		info, err := os.Stat(path)
		if err != nil {
			return nil, err
		}
		stat, ok := info.Sys().(*syscall.Stat_t)
		if !ok {
			return nil, fmt.Errorf("no device for %s", path)
		}

		return stat.Dev, nil
	}
	deviceA, err := device(a)
	if err != nil {
		return false, err
	}
	deviceB, err := device(b)
	if err != nil {
		return false, err
	}

	return deviceA == deviceB, nil
}

// isNoSpace tells an error of a disk that has no room left.
func isNoSpace(err error) bool {
	return errors.Is(err, syscall.ENOSPC)
}
