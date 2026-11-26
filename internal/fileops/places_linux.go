//go:build linux

package fileops

import (
	"os"

	"github.com/Tsuky44/sorraa/internal/core"
)

// systemPlaces lists the top of the tree, the mount points of the
// process that may hold media, the folders that commonly do, and the home.
func systemPlaces() ([]core.ServerPlace, error) {
	candidates := []core.ServerPlace{{Path: "/", Kind: core.PlaceRoot}}
	if table, err := os.Open("/proc/self/mountinfo"); err == nil {
		points, err := parseMountInfo(table)
		_ = table.Close()
		if err != nil {
			return nil, err
		}
		for _, point := range points {
			candidates = append(candidates, core.ServerPlace{Path: point, Kind: core.PlaceMount})
		}
	}
	for _, folder := range mediaFolders {
		candidates = append(candidates, core.ServerPlace{Path: folder, Kind: core.PlaceMedia})
	}

	return gatherPlaces(append(candidates, home()...)), nil
}
