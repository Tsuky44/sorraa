package core

import "slices"

// FolderEntry is something a folder holds: a folder, or a file.
type FolderEntry struct {
	Name string
	Dir  bool
}

// DiskEntry is a file or directory found inside a root folder, with its
// slash-separated path relative to the root folder.
type DiskEntry struct {
	Path string
	Size int64
	Dir  bool
}

// SkipHeld is the reason a file of a folder is not taken in: the version
// already holds another file of that film or of those episodes.
const SkipHeld SkipReason = "already_held"

// SkipNotAnUpgrade is the reason a file of a download is not imported: the
// version holds a file the profile does not replace by it (ADR 0057).
const SkipNotAnUpgrade SkipReason = "not_an_upgrade"

// ImportMonitoring is what is done by itself, from then on, for a media
// brought in from a folder the library already had (EF-32).
type ImportMonitoring string

// The ways a media brought in from a folder is monitored.
const (
	// ImportMonitorNone leaves the media alone: nothing is looked for,
	// nothing is replaced.
	ImportMonitorNone ImportMonitoring = "none"
	// ImportMonitorExisting has what the folder holds replaced by better,
	// and nothing else taken.
	ImportMonitorExisting ImportMonitoring = "existing"
	// ImportMonitorAll has what is missing looked for as well.
	ImportMonitorAll ImportMonitoring = "all"
)

// Valid reports whether m is a known way to monitor an imported media.
func (m ImportMonitoring) Valid() bool {
	return m == ImportMonitorNone || m == ImportMonitorExisting || m == ImportMonitorAll
}

// MonitoredAs returns the media monitored the way mode says. held lists the
// films and episodes a file was found of, told by their numbers.
func (m Media) MonitoredAs(mode ImportMonitoring, held []Unit) Media {
	m.Monitored = mode != ImportMonitorNone
	if mode != ImportMonitorExisting {
		return m
	}

	found := make(map[unitKey]bool, len(held))
	for _, unit := range held {
		found[keyOf(unit)] = true
	}
	// A monitored season would take the episodes to come: none is.
	units := slices.Clone(m.Units)
	for i, unit := range units {
		units[i].Monitored = unit.Kind != UnitKindSeason && found[keyOf(unit)]
	}
	m.Units = units

	return m
}

// RankTitles orders what a metadata source found for the name of a folder,
// the title the folder most likely is first: those that go by the title
// read in the name and were released the year it gives, then those that go
// by the title, then the rest, each in the order of the source. year is 0
// when the name gives none.
//
// exact tells whether the first one can be taken without a look: it goes
// by the title, and either its year is the one of the name or the name
// gives none and no other title found goes by it.
func RankTitles(found []TitleMetadata, title string, year int) (ranked []TitleMetadata, exact bool) {
	wanted := Wanted{Titles: []string{title}}
	rank := func(candidate TitleMetadata) int {
		switch named := wanted.named(candidate.Title) || wanted.named(candidate.OriginalTitle); {
		case named && year != 0 && nearYear(candidate, year):
			return 0
		case named:
			return 1
		default:
			return 2
		}
	}

	ranked = slices.Clone(found)
	if ranked == nil {
		ranked = []TitleMetadata{}
	}
	slices.SortStableFunc(ranked, func(a, b TitleMetadata) int { return rank(a) - rank(b) })
	if len(ranked) == 0 {
		return ranked, false
	}

	switch rank(ranked[0]) {
	case 0:
		// The closest year first among those the tolerance lets through.
		slices.SortStableFunc(ranked, func(a, b TitleMetadata) int {
			if rank(a) != 0 || rank(b) != 0 {
				return 0
			}

			return yearGap(a, year) - yearGap(b, year)
		})

		return ranked, true
	case 1:
		return ranked, year == 0 && (len(ranked) == 1 || rank(ranked[1]) != 1)
	default:
		return ranked, false
	}
}

func nearYear(title TitleMetadata, year int) bool {
	return !title.ReleaseDate.IsZero() && yearGap(title, year) <= yearTolerance
}

func yearGap(title TitleMetadata, year int) int {
	gap := title.ReleaseDate.Year() - year
	if gap < 0 {
		return -gap
	}

	return gap
}
