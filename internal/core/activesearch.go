package core

import (
	"slices"
	"time"
)

// FeedPageSize is how many releases a feed read asks an indexer for. A feed
// that answers with that many may have dropped releases older than its last.
const FeedPageSize = 100

// searchBackoff is how long a unit waits for its next search after each
// failed one; the last step repeats: once a day.
var searchBackoff = []time.Duration{time.Hour, 6 * time.Hour, 24 * time.Hour}

// ReleaseUnavailable is what is told of a search that found no release the
// profile accepts: whoever follows a request reads it to know why it waits.
const ReleaseUnavailable = "release non disponible au téléchargement"

// UnitSearch is what is remembered of the active searches made for a film or
// an episode (EF-10).
type UnitSearch struct {
	UnitID int64
	// Attempts counts the searches that found nothing to take.
	Attempts int
	LastAt   time.Time
	NextAt   time.Time
}

// Due reports whether the unit may be looked for again at now. A unit never
// looked for is due.
func (s UnitSearch) Due(now time.Time) bool {
	return !s.NextAt.After(now)
}

// Failed returns the memory of a unit after a search made at now that took
// nothing: one more attempt, and a longer wait.
func (s UnitSearch) Failed(now time.Time) UnitSearch {
	s.Attempts++
	s.LastAt = now
	s.NextAt = now.Add(searchBackoff[min(s.Attempts, len(searchBackoff))-1])

	return s
}

// ActiveTarget is a film, an episode or a season to look for by itself.
type ActiveTarget struct {
	UnitID int64
	// Season tells a season looked for as a whole, for a pack of it: some
	// of its episodes are missing (ADR 0072).
	Season bool
	// Upgrade tells that a file is held, below the cutoff of the profile or
	// not in the best language it wants.
	Upgrade bool
	// Attempts is how many searches already found nothing.
	Attempts int
	// LastAt is when the last of them ran; zero when none did.
	LastAt time.Time
}

// ActiveTargets returns the films and episodes of a media to look for now
// (EF-10): monitored, released, not under way, and either not held or held
// below the cutoff of a profile that allows upgrades, or in a language that
// is not the best the profile can have. A season that misses some of its
// episodes is also looked for as a whole, before them (seasonTarget). Those
// that were looked for and are not yet due again are left out. The ones
// looked for least recently come first.
//
// busy lists the units a download is under way for (0 for the whole media);
// a season in it holds its episodes busy.
func (m Media) ActiveTargets(versionID int64, profile QualityProfile, busy []int64, searches map[int64]UnitSearch, now time.Time) []ActiveTarget {
	if !m.Monitored || slices.Contains(busy, 0) {
		return nil
	}

	var targets []ActiveTarget
	for _, unit := range m.Units {
		if unit.Kind == UnitKindSeason {
			if target, wanted := m.seasonTarget(unit, versionID, busy, searches, now); wanted {
				targets = append(targets, target)
			}

			continue
		}
		if !unit.Monitored || m.busyUnit(unit, busy) {
			continue
		}
		if unit.ReleaseDate.IsZero() || unit.ReleaseDate.After(now) {
			continue
		}
		target := ActiveTarget{UnitID: unit.ID}
		if file, held := m.FileOf(unit.ID, versionID); held {
			// The cutoff is about the quality; the language, which comes
			// before it, can still be worth a replacement.
			if !profile.UpgradesAllowed ||
				profile.CutoffMet(file.Held().Quality) && !profile.LanguageUpgradable(file.Held(), m.OriginalLanguage) {
				continue
			}
			target.Upgrade = true
		}
		if search, known := searches[unit.ID]; known {
			if !search.Due(now) {
				continue
			}
			target.Attempts, target.LastAt = search.Attempts, search.LastAt
		}
		targets = append(targets, target)
	}
	slices.SortStableFunc(targets, func(a, b ActiveTarget) int { return a.LastAt.Compare(b.LastAt) })

	return targets
}

// minSeasonMissing is how many episodes of a season have to be missing for
// the season to be looked for as a whole.
const minSeasonMissing = 2

// seasonTarget returns a season to look for as a whole (ADR 0072): at least
// minSeasonMissing of its episodes monitored, out and not held, nothing under
// way for it or one of its episodes, and its own search due. A tracker
// answers the search of an episode with that episode alone: the pack of the
// season comes back only to the search of the season. The specials and a
// season the chosen order spreads over several are left to their episodes.
func (m Media) seasonTarget(season Unit, versionID int64, busy []int64, searches map[int64]UnitSearch, now time.Time) (ActiveTarget, bool) {
	if season.SeasonNumber == 0 || m.SpreadSeason(season) || m.Busy(season, busy) {
		return ActiveTarget{}, false
	}
	missing := 0
	for _, episode := range m.Units {
		if episode.Kind != UnitKindEpisode || episode.SeasonNumber != season.SeasonNumber || !episode.Monitored ||
			episode.ReleaseDate.IsZero() || episode.ReleaseDate.After(now) {
			continue
		}
		if _, held := m.FileOf(episode.ID, versionID); !held {
			missing++
		}
	}
	if missing < minSeasonMissing {
		return ActiveTarget{}, false
	}
	target := ActiveTarget{UnitID: season.ID, Season: true}
	if search, known := searches[season.ID]; known {
		if !search.Due(now) {
			return ActiveTarget{}, false
		}
		target.Attempts, target.LastAt = search.Attempts, search.LastAt
	}

	return target, true
}

// FeedGap tells whether the feed of an indexer dropped releases since it was
// last read (EF-10), and returns the cursor to keep. cursor is the date of
// the most recent release seen before, zero for a feed never read.
//
// A feed is a page of the latest releases. When it is full and even its
// oldest release is more recent than the cursor, the releases published in
// between were pushed out of it unseen. A feed that is not full, or one
// that is read for the first time, has no gap; neither has one whose
// releases carry no date.
func FeedGap(cursor time.Time, releases []Release, pageSize int) (gap bool, next time.Time) {
	next = cursor
	var oldest time.Time
	dated := 0
	for _, release := range releases {
		if release.PublishedAt.IsZero() {
			continue
		}
		dated++
		if release.PublishedAt.After(next) {
			next = release.PublishedAt
		}
		if oldest.IsZero() || release.PublishedAt.Before(oldest) {
			oldest = release.PublishedAt
		}
	}

	gap = !cursor.IsZero() && len(releases) >= pageSize && dated == len(releases) && oldest.After(cursor)

	return gap, next
}
