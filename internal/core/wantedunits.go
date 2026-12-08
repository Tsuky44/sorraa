package core

import (
	"slices"
	"time"
)

// SearchTarget is something to look for by itself: a film, an episode, or
// a whole season.
type SearchTarget struct {
	UnitID int64
	// Season tells a whole season: a release that holds all of it is
	// preferred to its episodes one by one.
	Season bool
}

// busyUnit tells whether a download is under way for a unit: for the unit
// itself, or, for an episode, for its whole season (a season pack).
func (m Media) busyUnit(unit Unit, busy []int64) bool {
	if slices.Contains(busy, unit.ID) {
		return true
	}
	if unit.Kind != UnitKindEpisode || unit.SeasonNumber == 0 {
		return false
	}

	return slices.ContainsFunc(m.Units, func(season Unit) bool {
		return season.Kind == UnitKindSeason && season.SeasonNumber == unit.SeasonNumber && slices.Contains(busy, season.ID)
	})
}

// SeasonEpisodes returns the episodes of a season to look for one by one,
// as SearchTargets would: the ones that are monitored, released, not held
// by the version and not busy. It is what a search falls back on when no
// release holds the whole season.
func (m Media) SeasonEpisodes(season int, versionID int64, busy []int64, now time.Time) []SearchTarget {
	var targets []SearchTarget
	for _, unit := range m.Units {
		if unit.Kind != UnitKindEpisode || unit.SeasonNumber != season || !unit.Monitored ||
			unit.ReleaseDate.IsZero() || unit.ReleaseDate.After(now) || m.busyUnit(unit, busy) {
			continue
		}
		if _, held := m.FileOf(unit.ID, versionID); !held {
			targets = append(targets, SearchTarget{UnitID: unit.ID})
		}
	}

	return targets
}

// SearchTargets returns what to look for so that a version of the media
// comes to hold what it is missing (EF-10): the units that are monitored,
// released and not held, at most limit of them.
//
// busy lists the units a download is already under way for (0 for a
// download of the whole media): they are left alone. A season none of
// whose released episodes is held is one target; otherwise each missing
// episode is its own. Specials are always looked for one by one.
func (m Media) SearchTargets(versionID int64, busy []int64, now time.Time, limit int) []SearchTarget {
	if !m.Monitored || slices.Contains(busy, 0) {
		return nil
	}
	released := func(unit Unit) bool {
		return !unit.ReleaseDate.IsZero() && !unit.ReleaseDate.After(now)
	}
	wanted := func(unit Unit) bool {
		if !unit.Monitored || !released(unit) || m.busyUnit(unit, busy) {
			return false
		}
		_, held := m.FileOf(unit.ID, versionID)

		return !held
	}

	var targets []SearchTarget
	for _, unit := range m.Units {
		switch unit.Kind {
		case UnitKindMovie:
			if wanted(unit) {
				targets = append(targets, SearchTarget{UnitID: unit.ID})
			}
		case UnitKindSeason:
			if slices.Contains(busy, unit.ID) {
				continue
			}
			var missing []Unit
			out := 0
			for _, episode := range m.Units {
				if episode.Kind != UnitKindEpisode || episode.SeasonNumber != unit.SeasonNumber || !released(episode) {
					continue
				}
				out++
				if wanted(episode) {
					missing = append(missing, episode)
				}
			}
			// A season the chosen group spreads over several of its own has
			// no pack of its own: its episodes are looked for one by one.
			if unit.SeasonNumber != 0 && !m.SpreadSeason(unit) && len(missing) >= 2 && len(missing) == out {
				targets = append(targets, SearchTarget{UnitID: unit.ID, Season: true})

				continue
			}
			for _, episode := range missing {
				targets = append(targets, SearchTarget{UnitID: episode.ID})
			}
		case UnitKindEpisode:
			// Looked at with its season.
		}
	}

	if len(targets) > limit {
		targets = targets[:limit]
	}

	return targets
}
