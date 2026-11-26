//go:build windows

package fileops

import (
	"fmt"

	"golang.org/x/sys/windows"

	"github.com/Tsuky44/sorraa/internal/core"
)

// systemPlaces lists the drives that answer, and the home.
func systemPlaces() ([]core.ServerPlace, error) {
	drives, err := windows.GetLogicalDrives()
	if err != nil {
		return nil, fmt.Errorf("list drives: %w", err)
	}

	var candidates []core.ServerPlace
	for letter := range 26 {
		if drives&(1<<letter) != 0 {
			candidates = append(candidates, core.ServerPlace{Path: string(rune('A'+letter)) + `:\`, Kind: core.PlaceDrive})
		}
	}

	return gatherPlaces(append(candidates, home()...)), nil
}
