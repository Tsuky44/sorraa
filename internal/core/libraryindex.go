package core

import (
	"slices"
	"strconv"
)

// MediaTitle is what is needed of a media to recognise the releases that
// are for it.
type MediaTitle struct {
	ID            int64
	Kind          MediaKind
	Title         string
	OriginalTitle string
	// AlternativeTitles are the other names the title goes by.
	AlternativeTitles []string
	// Year is the release year, or 0 when unknown.
	Year int
	// IMDBID, TMDBID and TVDBID are its numbers, when known.
	IMDBID string
	TMDBID int64
	TVDBID int64
}

// LibraryIndex finds the media of the library a release is for, by its
// title: what reading the feeds of the indexers needs (EF-10), where
// nothing says which media a release was looked for.
type LibraryIndex struct {
	// exact holds the media by what their titles reduce to; bare the same
	// without the article that opens a title, the last resort.
	exact, bare titleTable
	// titles are all of them, for those an indexer names by a number.
	titles []MediaTitle
}

// titleTable holds media by a key of their titles; dated the same with the
// year behind, as series are often named.
type titleTable struct {
	byTitle map[string][]MediaTitle
	dated   map[string][]MediaTitle
}

// NewLibraryIndex indexes the titles of a library.
func NewLibraryIndex(titles []MediaTitle) LibraryIndex {
	return LibraryIndex{exact: newTitleTable(titles, titleKey), bare: newTitleTable(titles, bareKey), titles: titles}
}

func newTitleTable(titles []MediaTitle, key func(string) string) titleTable {
	table := titleTable{byTitle: map[string][]MediaTitle{}, dated: map[string][]MediaTitle{}}
	for _, media := range titles {
		keys := []string{key(media.Title)}
		for _, other := range append([]string{media.OriginalTitle}, media.AlternativeTitles...) {
			if k := key(other); !slices.Contains(keys, k) {
				keys = append(keys, k)
			}
		}
		for _, k := range keys {
			table.byTitle[k] = append(table.byTitle[k], media)
			if media.Year != 0 {
				dated := k + strconv.Itoa(media.Year)
				table.dated[dated] = append(table.dated[dated], media)
			}
		}
	}

	return table
}

// Match returns the media a release is for: the one of its kind that goes
// by its title. A release that names seasons is for a series, any other for
// a film; the year tells two films of the same title apart. When several
// media could be meant and nothing tells which, none is returned: a wrong
// guess would download the wrong thing. A title is first read as written,
// then, when that names no media at all, without its article: only a single
// media of the library may go by what is left.
func (i LibraryIndex) Match(release ReleaseInfo) []MediaTitle {
	kind := MediaKindMovie
	if len(release.Seasons) > 0 || len(release.Absolute) > 0 {
		kind = MediaKindSeries
	}
	// A number the indexer states names the media before its title does.
	var numbered []MediaTitle
	for _, media := range i.titles {
		if media.Kind == kind && sameIDs(media.IMDBID, media.TMDBID, media.TVDBID, release.IMDBID, release.TMDBID, release.TVDBID) {
			numbered = append(numbered, media)
		}
	}
	if len(numbered) > 0 {
		return single(numbered)
	}
	matches, named := i.exact.match(titleKey(release.Title), kind, release.Year)
	if named {
		return single(matches)
	}
	matches, _ = i.bare.match(bareKey(release.Title), kind, release.Year)

	return single(matches)
}

// match returns the media of a kind a key names, and whether any media of
// that kind goes by the key at all, whatever its year.
func (t titleTable) match(key string, kind MediaKind, year int) ([]MediaTitle, bool) {
	if key == "" {
		return nil, false
	}
	// A title written with its year names one media exactly.
	if exact := ofKind(t.dated[key], kind); len(exact) > 0 {
		return exact, true
	}

	candidates := ofKind(t.byTitle[key], kind)
	var matches []MediaTitle
	for _, media := range candidates {
		// A release that gives another year is for another film, or another
		// series of the same title.
		if year != 0 && media.Year != 0 && (year < media.Year-yearTolerance || year > media.Year+yearTolerance) {
			continue
		}
		matches = append(matches, media)
	}

	return matches, len(candidates) > 0
}

func ofKind(titles []MediaTitle, kind MediaKind) []MediaTitle {
	var kept []MediaTitle
	for _, media := range titles {
		if media.Kind == kind {
			kept = append(kept, media)
		}
	}

	return kept
}

// single returns the matches when they are one media, none otherwise.
func single(matches []MediaTitle) []MediaTitle {
	for _, media := range matches {
		if media.ID != matches[0].ID {
			return nil
		}
	}
	if len(matches) == 0 {
		return nil
	}

	return matches[:1]
}

// UnitFor returns the first unit of UnitsFor, and false when there is none.
func (m Media) UnitFor(release ReleaseInfo) (Unit, bool) {
	units := m.UnitsFor(release)
	if len(units) == 0 {
		return Unit{}, false
	}

	return units[0], true
}

// UnitsFor returns the units of the media a release is for: the film; each
// episode a release names that the media has; the season when it names no
// episode. It returns none for a release that is for nothing the media has.
func (m Media) UnitsFor(release ReleaseInfo) []Unit {
	if m.Kind == MediaKindMovie {
		for _, unit := range m.Units {
			if unit.Kind == UnitKindMovie && len(release.Seasons) == 0 {
				return []Unit{unit}
			}
		}

		return nil
	}
	if len(release.Seasons) == 0 && len(release.Absolute) > 0 {
		var units []Unit
		for _, number := range release.Absolute {
			if unit, ok := m.unitAbsolute(number); ok {
				units = append(units, unit)
			}
		}

		return units
	}
	if len(release.Seasons) != 1 {
		return nil
	}

	// A release numbers by the order of the media: the aired one unless an
	// episode group is chosen.
	if len(release.Episodes) == 0 {
		season, ok := m.airedSeason(release.Seasons[0])
		if !ok {
			return nil
		}
		for _, unit := range m.Units {
			if unit.Kind == UnitKindSeason && unit.SeasonNumber == season {
				return []Unit{unit}
			}
		}

		return nil
	}
	// A release episode of a joined season is a run of them (ADR 0080).
	var units []Unit
	for _, number := range release.Episodes {
		for _, ordered := range m.releaseEpisodes(release.Seasons[0], number) {
			season, episode, listed := m.airedEpisode(release.Seasons[0], ordered)
			if !listed {
				continue
			}
			for _, unit := range m.Units {
				if unit.Kind == UnitKindEpisode && unit.SeasonNumber == season && unit.EpisodeNumber == episode {
					units = append(units, unit)
				}
			}
		}
	}

	return units
}

// Busy tells whether a download is already under way for a unit, given the
// units downloads are under way for (0 for the whole media): the unit
// itself, the season of an episode, or an episode of a season.
func (m Media) Busy(unit Unit, busy []int64) bool {
	for _, id := range busy {
		if id == 0 || id == unit.ID {
			return true
		}
		for _, other := range m.Units {
			if other.ID != id || other.SeasonNumber != unit.SeasonNumber {
				continue
			}
			if unit.Kind == UnitKindEpisode && other.Kind == UnitKindSeason || unit.Kind == UnitKindSeason && other.Kind == UnitKindEpisode {
				return true
			}
		}
	}

	return false
}

// HoldsSeason tells whether a version holds a file of any episode of a
// season.
func (m Media) HoldsSeason(seasonNumber int, versionID int64) bool {
	for _, unit := range m.Units {
		if unit.Kind != UnitKindEpisode || unit.SeasonNumber != seasonNumber {
			continue
		}
		if _, held := m.FileOf(unit.ID, versionID); held {
			return true
		}
	}

	return false
}
