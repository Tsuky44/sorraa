package core

import (
	"slices"
	"time"
)

// AskedAt returns when the unit a release was taken for was asked for: by
// the request named when it asked for that unit, else by the first that did.
// unitID is 0 for the whole media, named 0 for no request in particular. It
// is zero when nobody asked for the unit, and for an episode or a season that
// came out since: whoever asked was not waiting for it yet. A film counts
// from its request even when it came out later.
func AskedAt(media Media, unitID int64, requests []Request, named int64) time.Time {
	out := media.firstOut(unitID)
	var first time.Time
	for _, request := range requests {
		asked := unitID == 0 || slices.ContainsFunc(media.UnitsInSeasons(request.Seasons), func(unit Unit) bool { return unit.ID == unitID })
		if !asked || out.After(request.CreatedAt) {
			continue
		}
		if request.ID == named {
			return request.CreatedAt
		}
		if first.IsZero() || request.CreatedAt.Before(first) {
			first = request.CreatedAt
		}
	}

	return first
}

// firstOut returns when an episode came out, or the first dated episode of a
// season; zero for a film, for the whole media and when no date is known.
func (m Media) firstOut(unitID int64) time.Time {
	i := slices.IndexFunc(m.Units, func(unit Unit) bool { return unit.ID == unitID })
	if i < 0 {
		return time.Time{}
	}
	switch unit := m.Units[i]; unit.Kind {
	case UnitKindEpisode:
		return unit.ReleaseDate
	case UnitKindSeason:
		var first time.Time
		for _, episode := range m.Units {
			if episode.Kind != UnitKindEpisode || episode.SeasonNumber != unit.SeasonNumber || episode.ReleaseDate.IsZero() {
				continue
			}
			if first.IsZero() || episode.ReleaseDate.Before(first) {
				first = episode.ReleaseDate
			}
		}

		return first
	case UnitKindMovie:
	}

	return time.Time{}
}
