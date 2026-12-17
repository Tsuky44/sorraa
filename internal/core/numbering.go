package core

import (
	"cmp"
	"slices"
)

// EpisodeGroup is another order a series is numbered in (a metadata source
// calls it an episode group): release groups that number a series by its
// production order, its DVD order or as a single run follow one.
type EpisodeGroup struct {
	// ID is the identifier the metadata source gives the group.
	ID   string
	Name string
	// Entries maps each episode of the group to the aired episode it is.
	Entries []EpisodeMapping
}

// EpisodeMapping places one episode of an episode group in the aired order.
type EpisodeMapping struct {
	GroupSeason  int
	GroupEpisode int
	Season       int
	Episode      int
}

// Titles lists every name a media goes by: its title, its original title,
// the alternative titles of the metadata source and the aliases added by
// hand.
func (m Media) Titles() []string {
	titles := []string{m.Title, m.OriginalTitle}
	titles = append(titles, m.AlternativeTitles...)

	return append(titles, m.Aliases...)
}

// group returns the episode group the media is numbered by, if one is chosen
// and the media has it.
func (m Media) group() (EpisodeGroup, bool) {
	if m.EpisodeGroupID == "" {
		return EpisodeGroup{}, false
	}
	i := slices.IndexFunc(m.EpisodeGroups, func(g EpisodeGroup) bool { return g.ID == m.EpisodeGroupID })
	if i < 0 {
		return EpisodeGroup{}, false
	}

	return m.EpisodeGroups[i], true
}

// airedEpisode translates the numbers a release gives an episode, in the
// order the media is numbered by, into the aired ones. Without a chosen
// order, or for a season the order does not list (the specials), they are
// the same. It reports false for an episode the order leaves out of a
// season it lists.
func (m Media) airedEpisode(season, episode int) (int, int, bool) {
	group, ok := m.group()
	if !ok {
		return season, episode, true
	}
	listed := false
	for _, entry := range group.Entries {
		if entry.GroupSeason == season && entry.GroupEpisode == episode {
			return entry.Season, entry.Episode, true
		}
		listed = listed || entry.GroupSeason == season
	}

	return season, episode, !listed
}

// airedSeason translates a season of the chosen order into an aired one:
// the one all its episodes come from, when they are all of it. It reports
// false for a season that gathers episodes of several or holds only a part
// of one: a pack of it is no season of the media.
func (m Media) airedSeason(season int) (int, bool) {
	group, ok := m.group()
	if !ok {
		return season, true
	}
	aired, count, found := 0, 0, false
	for _, entry := range group.Entries {
		switch {
		case entry.GroupSeason != season:
			continue
		case !found:
			aired, found = entry.Season, true
		case aired != entry.Season:
			return 0, false
		}
		count++
	}
	if !found {
		return season, true
	}
	episodes := 0
	for _, unit := range m.Units {
		if unit.Kind == UnitKindEpisode && unit.SeasonNumber == aired {
			episodes++
		}
	}

	return aired, episodes == count
}

// ReleaseNumbers returns the season and episode a release names for a unit
// in the order the media is numbered by: the aired ones unless an episode
// group is chosen and lists the episode. Names, webhooks and notifications
// use them; a search names the episode of a joined season by SearchNumbers.
func (m Media) ReleaseNumbers(unit Unit) (season, episode int) {
	if season, episode, ok := m.GroupNumbers(unit); ok {
		return season, episode
	}

	return unit.SeasonNumber, unit.EpisodeNumber
}

// GroupNumbers returns the season and episode the chosen episode group
// gives an episode. It reports false without a chosen group and for an
// episode the group does not list.
func (m Media) GroupNumbers(unit Unit) (season, episode int, ok bool) {
	group, chosen := m.group()
	if !chosen {
		return 0, 0, false
	}
	for _, entry := range group.Entries {
		if entry.Season == unit.SeasonNumber && entry.Episode == unit.EpisodeNumber {
			return entry.GroupSeason, entry.GroupEpisode, true
		}
	}

	return 0, 0, false
}

// inOrder returns copies of episodes numbered as the media follows them:
// what their names are written with (ADR 0069).
func (m Media) inOrder(episodes []Unit) []Unit {
	numbered := make([]Unit, len(episodes))
	for i, episode := range episodes {
		numbered[i] = episode
		numbered[i].SeasonNumber, numbered[i].EpisodeNumber = m.ReleaseNumbers(episode)
	}

	return numbered
}

// OrderSeason returns the number a season of the aired order has in the
// order the media follows. It reports false when the chosen episode group
// spreads the episodes of the season over several of its own: no single
// season of the group is that season. Without a chosen group, or for a
// season the group does not list, it is the aired number.
func (m Media) OrderSeason(season Unit) (int, bool) {
	group, ok := m.group()
	if !ok {
		return season.SeasonNumber, true
	}
	number, found := 0, false
	for _, entry := range group.Entries {
		switch {
		case entry.Season != season.SeasonNumber:
			continue
		case !found:
			number, found = entry.GroupSeason, true
		case number != entry.GroupSeason:
			return 0, false
		}
	}
	if !found {
		return season.SeasonNumber, true
	}

	return number, true
}

// AbsoluteNumber returns the number of an episode counted from the first
// of the series, the way anime releases number them, and whether it has
// one. Specials (season 0) have none. The count follows the chosen episode
// group when there is one, the aired order otherwise.
func (m Media) AbsoluteNumber(unit Unit) (int, bool) {
	if unit.Kind != UnitKindEpisode || unit.SeasonNumber == 0 {
		return 0, false
	}
	table := m.absoluteTable()
	for number, episode := range table {
		if episode.ID == unit.ID {
			return number + 1, true
		}
	}

	return 0, false
}

// absoluteTable lists the regular episodes in the order they are counted
// in: the table that maps an absolute number to its episode.
func (m Media) absoluteTable() []Unit {
	var episodes []Unit
	for _, unit := range m.Units {
		if unit.Kind == UnitKindEpisode && unit.SeasonNumber != 0 {
			episodes = append(episodes, unit)
		}
	}
	slices.SortFunc(episodes, func(a, b Unit) int {
		aSeason, aEpisode := m.ReleaseNumbers(a)
		bSeason, bEpisode := m.ReleaseNumbers(b)

		return cmp.Or(cmp.Compare(aSeason, bSeason), cmp.Compare(aEpisode, bEpisode))
	})

	return episodes
}

// unitAbsolute returns the episode an absolute number names.
func (m Media) unitAbsolute(number int) (Unit, bool) {
	table := m.absoluteTable()
	if number < 1 || number > len(table) {
		return Unit{}, false
	}

	return table[number-1], true
}
