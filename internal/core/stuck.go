package core

import (
	"slices"
	"time"
)

// A download that does not move gives way to another release (ADR 0066).
const (
	// StuckAfter is how long a grab stays stalled, without a break, before
	// it is stuck: it stays followed, and imported should it complete, but
	// it no longer holds its unit, which is looked for again.
	StuckAfter = 24 * time.Hour
	// StuckLimit is how many grabs stuck for a unit hold it again: no
	// release is looked for past them until one moves or its user relaunches
	// the search.
	StuckLimit = 3
)

// Stuck tells whether the grab has been stalled for StuckAfter at now.
func (g Grab) Stuck(now time.Time) bool {
	return g.Status == GrabStalled && !g.StatusSince.IsZero() && now.Sub(g.StatusSince) >= StuckAfter
}

// BecameStuck tells whether the grab, as followed at now, became stuck since
// it was last heard of as before.
func (g Grab) BecameStuck(before Grab, now time.Time) bool {
	return before.Status == GrabStalled && g.Stuck(now) && (before.UpdatedAt.IsZero() || !before.Stuck(before.UpdatedAt))
}

// StuckFor counts the grabs of a version stuck at now for a unit, and tells
// whether one of the grabs of that unit was relaunched by its user.
func StuckFor(grabs []Grab, unitID, versionID int64, now time.Time) (int, bool) {
	count, relaunched := 0, false
	for _, grab := range grabs {
		if grab.UnitID != unitID || grab.VersionID != versionID {
			continue
		}
		if grab.Stuck(now) {
			count++
		}
		if !grab.RelaunchedAt.IsZero() {
			relaunched = true
		}
	}

	return count, relaunched
}

// Holding returns the grabs that still hold their unit against a search at
// now: all but those stuck, unless StuckLimit of them are for one unit and
// version and none of its grabs was relaunched.
func Holding(grabs []Grab, now time.Time) []Grab {
	return slices.DeleteFunc(slices.Clone(grabs), func(grab Grab) bool {
		if !grab.Stuck(now) {
			return false
		}
		count, relaunched := StuckFor(grabs, grab.UnitID, grab.VersionID, now)

		return relaunched || count < StuckLimit
	})
}
