package app

import (
	"slices"

	"github.com/Tsuky44/sorraa/internal/core"
)

// busyUnitsOf lists the units of a media a download is under way or waits
// to be imported for, for one version or, for versionID 0, any: the unit
// each grab was taken for, and every other one its release holds, as the
// second episode of S01E01E02. A unit 0 stands for the whole media.
func busyUnitsOf(media core.Media, grabs []core.Grab, versionID int64) []int64 {
	var busy []int64
	for _, grab := range grabs {
		if versionID != 0 && grab.VersionID != versionID || !grab.Status.Active() && !grab.Status.Importable() {
			continue
		}
		busy = append(busy, grab.UnitID)
		if grab.UnitID == 0 {
			continue
		}
		units := media.UnitsFor(ReadReleaseName(grab.ReleaseName))
		// A release read otherwise than it was taken says nothing more.
		if !slices.ContainsFunc(units, func(unit core.Unit) bool { return unit.ID == grab.UnitID }) {
			continue
		}
		for _, unit := range units {
			if !slices.Contains(busy, unit.ID) {
				busy = append(busy, unit.ID)
			}
		}
	}

	return busy
}
