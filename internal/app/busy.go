package app

import (
	"slices"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
)

// busyUnitsOf lists the units of a media a download is under way or waits
// to be imported for, for one version or, for versionID 0, any: the unit
// each grab was taken for, and every other one its release holds, as the
// second episode of S01E01E02, or the season of a pack found by the search
// of one of its episodes. A unit 0 stands for the whole media.
func busyUnitsOf(media core.Media, grabs []core.Grab, versionID int64) []int64 {
	var busy []int64
	add := func(id int64) {
		if !slices.Contains(busy, id) {
			busy = append(busy, id)
		}
	}
	for _, grab := range grabs {
		if versionID != 0 && grab.VersionID != versionID || !grab.Status.Active() && !grab.Status.Importable() {
			continue
		}
		add(grab.UnitID)
		if grab.UnitID == 0 {
			continue
		}
		units := media.UnitsFor(ReadReleaseName(grab.ReleaseName))
		// A release read otherwise than it was taken says nothing more.
		if !holds(media, units, grab.UnitID) {
			continue
		}
		for _, unit := range units {
			add(unit.ID)
		}
	}

	return busy
}

// searchBusyUnitsOf is busyUnitsOf for a search at now: a stuck grab does
// not hold its unit, but StuckLimit of them do (ADR 0066).
func searchBusyUnitsOf(media core.Media, grabs []core.Grab, versionID int64, now time.Time) []int64 {
	return busyUnitsOf(media, core.Holding(grabs, now), versionID)
}

// holds tells whether the units a release is read as hold the unit it was
// taken for: that unit itself, or the season of that episode.
func holds(media core.Media, units []core.Unit, unitID int64) bool {
	return slices.ContainsFunc(units, func(unit core.Unit) bool {
		if unit.ID == unitID {
			return true
		}

		return unit.Kind == core.UnitKindSeason && slices.ContainsFunc(media.Units, func(taken core.Unit) bool {
			return taken.ID == unitID && taken.Kind == core.UnitKindEpisode && taken.SeasonNumber == unit.SeasonNumber
		})
	})
}
