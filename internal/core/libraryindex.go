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
}

// LibraryIndex finds the media of the library a release is for, by its
// title: what reading the feeds of the indexers needs (EF-10), where
// nothing says which media a release was looked for.
type LibraryIndex struct {
	// byTitle holds the media by what their titles reduce to; dated the
	// same with the year behind, as series are often named.
	byTitle map[string][]MediaTitle
	dated   map[string][]MediaTitle
}

// NewLibraryIndex indexes the titles of a library.
func NewLibraryIndex(titles []MediaTitle) LibraryIndex {
	index := LibraryIndex{byTitle: map[string][]MediaTitle{}, dated: map[string][]MediaTitle{}}
	for _, media := range titles {
		keys := []string{titleKey(media.Title)}
		for _, other := range append([]string{media.OriginalTitle}, media.AlternativeTitles...) {
			if key := titleKey(other); !slices.Contains(keys, key) {
				keys = append(keys, key)
			}
		}
		for _, key := range keys {
			index.byTitle[key] = append(index.byTitle[key], media)
			if media.Year != 0 {
				dated := key + strconv.Itoa(media.Year)
				index.dated[dated] = append(index.dated[dated], media)
			}
		}
	}

	return index
}

// Match returns the media a release is for: the one of its kind that goes
// by its title. A release that names seasons is for a series, any other for
// a film; the year tells two films of the same title apart. When several
// media could be meant and nothing tells which, none is returned: a wrong
// guess would download the wrong thing.
func (i LibraryIndex) Match(release ReleaseInfo) []MediaTitle {
	key := titleKey(release.Title)
	if key == "" {
		return nil
	}
	kind := MediaKindMovie
	if len(release.Seasons) > 0 || len(release.Absolute) > 0 {
		kind = MediaKindSeries
	}

	// A title written with its year names one media exactly.
	if exact := ofKind(i.dated[key], kind); len(exact) > 0 {
		return single(exact)
	}

	var matches []MediaTitle
	for _, media := range ofKind(i.byTitle[key], kind) {
		if kind == MediaKindMovie && release.Year != 0 && media.Year != 0 &&
			(release.Year < media.Year-yearTolerance || release.Year > media.Year+yearTolerance) {
			continue
		}
		matches = append(matches, media)
	}

	return single(matches)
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

// UnitFor returns the unit of the media a release is for: the film; the
// episode a release names, the first when it names several; the season
// when it names no episode. It reports false for a release that is for
// nothing the media has.
func (m Media) UnitFor(release ReleaseInfo) (Unit, bool) {
	if m.Kind == MediaKindMovie {
		for _, unit := range m.Units {
			if unit.Kind == UnitKindMovie && len(release.Seasons) == 0 {
				return unit, true
			}
		}

		return Unit{}, false
	}
	if len(release.Seasons) == 0 && len(release.Absolute) > 0 {
		return m.unitAbsolute(release.Absolute[0])
	}
	if len(release.Seasons) != 1 {
		return Unit{}, false
	}

	// A release numbers by the order of the media: the aired one unless an
	// episode group is chosen.
	season, episode := release.Seasons[0], 0
	if len(release.Episodes) > 0 {
		var listed bool
		if season, episode, listed = m.airedEpisode(season, release.Episodes[0]); !listed {
			return Unit{}, false
		}
	} else if aired, ok := m.airedSeason(season); ok {
		season = aired
	} else {
		return Unit{}, false
	}
	for _, unit := range m.Units {
		if unit.SeasonNumber != season {
			continue
		}
		if len(release.Episodes) == 0 && unit.Kind == UnitKindSeason {
			return unit, true
		}
		if len(release.Episodes) > 0 && unit.Kind == UnitKindEpisode && unit.EpisodeNumber == episode {
			return unit, true
		}
	}

	return Unit{}, false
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
