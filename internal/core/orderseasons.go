package core

import "slices"

// The seasons of a series are those of the order it follows (ADR 0070): the
// seasons of its episode group when one is chosen, the aired ones
// otherwise. Blue Box airs on TMDb as one season of 37 episodes, which the
// "Seasons" group splits into 25 and 12, as streaming platforms do. A
// request for its season 2 is for those 12 episodes, and so are its
// monitoring, its progress and the removal of that season. Units stay those
// of the aired order: a season of the group is the set of its episodes.

// SeasonOf returns the season a unit is in, in the order the media follows.
// A season of the aired order that the chosen group spreads over several of
// its own keeps its aired number: it is in none of them as a whole.
func (m Media) SeasonOf(unit Unit) int {
	switch unit.Kind {
	case UnitKindEpisode:
		season, _ := m.ReleaseNumbers(unit)

		return season
	case UnitKindSeason:
		if number, whole := m.OrderSeason(unit); whole {
			return number
		}
	case UnitKindMovie:
	}

	return unit.SeasonNumber
}

// Seasons returns the seasons of a series in the order it follows,
// ascending, specials included when it has them. A film has none.
func (m Media) Seasons() []int {
	var numbers []int
	for _, unit := range m.Units {
		number, ok := m.seasonNumber(unit)
		if ok && !slices.Contains(numbers, number) {
			numbers = append(numbers, number)
		}
	}
	slices.Sort(numbers)

	return numbers
}

// SeasonScope returns the units a season of the order is made of: its
// episodes, and each season of the aired order that lies wholly in it. It
// is what is monitored when the season is asked for, and what is unmonitored
// when it is taken out. It is empty for a season the series does not have.
// Without a chosen group it is the aired season and its episodes.
func (m Media) SeasonScope(number int) []int64 {
	var scope []int64
	for _, unit := range m.Units {
		if season, ok := m.seasonNumber(unit); ok && season == number {
			scope = append(scope, unit.ID)
		}
	}

	return scope
}

// SpreadSeason tells whether a unit is a season of the aired order that the
// chosen group spreads over several of its own: no season of the group is
// that season, and no release of a single season holds it.
func (m Media) SpreadSeason(unit Unit) bool {
	if unit.Kind != UnitKindSeason {
		return false
	}
	_, whole := m.OrderSeason(unit)

	return !whole
}

// UnitsInSeasons returns the units that serve some seasons of the order: the
// film of a movie, the episodes of those seasons, the seasons of the aired
// order that lie wholly in one of them, and the spread ones that hold one of
// their episodes. No season keeps every unit.
func (m Media) UnitsInSeasons(seasons []int) []Unit {
	if len(seasons) == 0 {
		return slices.Clone(m.Units)
	}
	var units []Unit
	for _, unit := range m.Units {
		if m.servesSeasons(unit, seasons) {
			units = append(units, unit)
		}
	}

	return units
}

func (m Media) servesSeasons(unit Unit, seasons []int) bool {
	switch {
	case unit.Kind == UnitKindMovie:
		return true
	case m.SpreadSeason(unit):
		return slices.ContainsFunc(m.Units, func(episode Unit) bool {
			return episode.Kind == UnitKindEpisode && episode.SeasonNumber == unit.SeasonNumber &&
				slices.Contains(seasons, m.SeasonOf(episode))
		})
	default:
		return slices.Contains(seasons, m.SeasonOf(unit))
	}
}

// seasonNumber returns the season of the order a unit is part of, and false
// for a film and for a spread season, which is part of none.
func (m Media) seasonNumber(unit Unit) (int, bool) {
	switch unit.Kind {
	case UnitKindEpisode:
		return m.SeasonOf(unit), true
	case UnitKindSeason:
		return m.OrderSeason(unit)
	case UnitKindMovie:
	}

	return 0, false
}
