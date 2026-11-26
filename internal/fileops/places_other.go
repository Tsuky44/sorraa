//go:build !linux && !windows

package fileops

import (
	"os"
	"path/filepath"

	"github.com/Tsuky44/sorraa/internal/core"
)

// systemPlaces lists the top of the tree, the volumes (/Volumes on macOS),
// the folders that commonly hold media, and the home.
func systemPlaces() ([]core.ServerPlace, error) {
	candidates := []core.ServerPlace{{Path: "/", Kind: core.PlaceRoot}}
	if volumes, err := os.ReadDir("/Volumes"); err == nil {
		for _, volume := range volumes {
			candidates = append(candidates, core.ServerPlace{Path: filepath.Join("/Volumes", volume.Name()), Kind: core.PlaceMount})
		}
	}
	for _, folder := range mediaFolders {
		candidates = append(candidates, core.ServerPlace{Path: folder, Kind: core.PlaceMedia})
	}

	return gatherPlaces(append(candidates, home()...)), nil
}
