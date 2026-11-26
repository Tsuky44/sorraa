package core

import (
	"cmp"
	"fmt"
	"slices"
	"time"
)

// ChangeKind names what a refresh of the metadata found different.
type ChangeKind string

// The kinds of change a refresh detects.
const (
	// ChangeDetailsUpdated is a new title, original title, year, overview,
	// poster or series status of the media itself.
	ChangeDetailsUpdated ChangeKind = "details_updated"
	// ChangeUnitAdded is a season or an episode the library did not have.
	ChangeUnitAdded ChangeKind = "unit_added"
	// ChangeUnitRenamed is a unit whose title changed.
	ChangeUnitRenamed ChangeKind = "unit_renamed"
	// ChangeReleaseDateChanged is a unit whose release date moved, appeared
	// or disappeared.
	ChangeReleaseDateChanged ChangeKind = "release_date_changed"
)

// Change is one difference a refresh found between the library and the
// metadata source. The unit fields are empty for ChangeDetailsUpdated.
type Change struct {
	Kind          ChangeKind
	UnitKind      UnitKind
	SeasonNumber  int
	EpisodeNumber int
	// Title is the title of the unit after the refresh.
	Title string
	// OldReleaseDate and NewReleaseDate are the zero time when unknown.
	OldReleaseDate time.Time
	NewReleaseDate time.Time
}

// unitKey is what makes a unit the same one from a refresh to the next.
type unitKey struct {
	kind    UnitKind
	season  int
	episode int
}

func keyOf(unit Unit) unitKey {
	return unitKey{kind: unit.Kind, season: unit.SeasonNumber, episode: unit.EpisodeNumber}
}

// Refresh returns the media brought up to date with meta, what the source
// says of it now, and the changes that were found, in the order of the units.
//
// What the user decided survives: identifiers, monitoring and versions. A
// new episode is monitored like its season; a new season like at the first
// addition, unless the series has seasons and none is monitored: then
// nothing new is asked for. A unit the source no longer lists is kept,
// silently: it may hold files.
func (m Media) Refresh(meta TitleMetadata) (Media, []Change, error) {
	if meta.Kind != m.Kind || meta.TMDBID != m.TMDBID {
		return Media{}, nil, fmt.Errorf("%w: %s %d is not %s %d", ErrInvalid, meta.Kind, meta.TMDBID, m.Kind, m.TMDBID)
	}
	fresh, err := NewMedia(meta, m.AddedAt)
	if err != nil {
		return Media{}, nil, err
	}

	var changes []Change
	if m.Title != fresh.Title || m.OriginalTitle != fresh.OriginalTitle || m.Year != fresh.Year ||
		m.OriginalLanguage != fresh.OriginalLanguage || !slices.Equal(m.AlternativeTitles, fresh.AlternativeTitles) ||
		m.Overview != fresh.Overview || m.PosterPath != fresh.PosterPath || m.TVDBID != fresh.TVDBID || m.IMDBID != fresh.IMDBID ||
		m.SeriesStatus != fresh.SeriesStatus {
		changes = append(changes, Change{Kind: ChangeDetailsUpdated})
	}
	m.Title, m.OriginalTitle, m.Year = fresh.Title, fresh.OriginalTitle, fresh.Year
	m.OriginalLanguage, m.AlternativeTitles = fresh.OriginalLanguage, fresh.AlternativeTitles
	m.RuntimeMinutes = fresh.RuntimeMinutes
	m.Overview, m.PosterPath = fresh.Overview, fresh.PosterPath
	m.TVDBID, m.IMDBID = fresh.TVDBID, fresh.IMDBID
	m.SeriesStatus = fresh.SeriesStatus

	known := make(map[unitKey]Unit, len(m.Units))
	for _, unit := range m.Units {
		known[keyOf(unit)] = unit
	}

	// Whether a season that appears is monitored.
	seasons, followed := 0, 0
	for _, unit := range m.Units {
		if unit.Kind == UnitKindSeason && unit.SeasonNumber != 0 {
			seasons++
			if unit.Monitored {
				followed++
			}
		}
	}
	followNew := seasons == 0 || followed > 0

	units := make([]Unit, 0, max(len(m.Units), len(fresh.Units)))
	listed := make(map[unitKey]bool, len(fresh.Units))
	for _, unit := range fresh.Units {
		listed[keyOf(unit)] = true

		old, ok := known[keyOf(unit)]
		if !ok {
			if season, ok := known[unitKey{kind: UnitKindSeason, season: unit.SeasonNumber}]; ok && unit.Kind == UnitKindEpisode {
				unit.Monitored = season.Monitored
			} else if !followNew {
				unit.Monitored = false
			}
			units = append(units, unit)
			changes = append(changes, changeOf(ChangeUnitAdded, unit, time.Time{}))

			continue
		}

		unit.ID, unit.Monitored = old.ID, old.Monitored
		units = append(units, unit)
		if old.Title != unit.Title {
			changes = append(changes, changeOf(ChangeUnitRenamed, unit, time.Time{}))
		}
		if !old.ReleaseDate.Equal(unit.ReleaseDate) {
			changes = append(changes, changeOf(ChangeReleaseDateChanged, unit, old.ReleaseDate))
		}
	}
	for _, unit := range m.Units {
		if !listed[keyOf(unit)] {
			units = append(units, unit)
		}
	}
	// A season comes right before its episodes, kept units included.
	slices.SortStableFunc(units, func(a, b Unit) int {
		return cmp.Or(
			cmp.Compare(a.SeasonNumber, b.SeasonNumber),
			cmp.Compare(unitRank(a.Kind), unitRank(b.Kind)),
			cmp.Compare(a.EpisodeNumber, b.EpisodeNumber),
		)
	})
	m.Units = units

	return m, changes, nil
}

func changeOf(kind ChangeKind, unit Unit, oldReleaseDate time.Time) Change {
	change := Change{
		Kind:           kind,
		UnitKind:       unit.Kind,
		SeasonNumber:   unit.SeasonNumber,
		EpisodeNumber:  unit.EpisodeNumber,
		Title:          unit.Title,
		OldReleaseDate: oldReleaseDate,
	}
	if kind != ChangeUnitRenamed {
		change.NewReleaseDate = unit.ReleaseDate
	}

	return change
}

// unitRank orders the kinds of unit inside a season: the season first.
func unitRank(kind UnitKind) int {
	if kind == UnitKindEpisode {
		return 1
	}

	return 0
}
