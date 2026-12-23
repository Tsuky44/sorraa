package app

import (
	"slices"
	"strings"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
)

// withOffer completes what a name says of a release with what the indexer
// says of it.
func withOffer(info core.ReleaseInfo, release core.Release) core.ReleaseInfo {
	info.Size = release.Size
	info.IMDBID, info.TMDBID, info.TVDBID = release.IMDBID, release.TMDBID, release.TVDBID
	info.Indexer, info.IndexerPriority = release.IndexerName, release.IndexerPriority
	info.Protocol, info.InfoHash, info.GUID = release.Protocol, release.InfoHash, release.GUID
	info.Flags = release.Flags
	if release.Protocol == core.DownloadTorrent {
		info.Seeders, info.SeedersKnown = release.Seeders, true
	}

	return info
}

// contentMinutes returns the length of the content a release holds, from
// the runtime of the media, or 0 when it is not known.
func contentMinutes(media core.Media, info core.ReleaseInfo) int {
	if media.RuntimeMinutes <= 0 {
		return 0
	}
	if media.Kind == core.MediaKindMovie {
		return media.RuntimeMinutes
	}
	if len(info.Episodes) > 0 {
		return len(info.Episodes) * media.RuntimeMinutes
	}

	episodes := 0
	for _, unit := range media.Units {
		if unit.Kind == core.UnitKindEpisode && slices.Contains(info.Seasons, unit.SeasonNumber) {
			episodes++
		}
	}

	return episodes * media.RuntimeMinutes
}

// packEpisodes returns how many episodes a season pack holds, going by the
// seasons its name gives; 0 for anything else, or when the library does not
// know those seasons. A ladder that counts per episode divides by it.
func packEpisodes(media core.Media, info core.ReleaseInfo) int {
	if media.Kind == core.MediaKindMovie || len(info.Episodes) > 0 || len(info.Seasons) == 0 {
		return 0
	}

	episodes := 0
	for _, unit := range media.Units {
		if unit.Kind == core.UnitKindEpisode && slices.Contains(info.Seasons, unit.SeasonNumber) {
			episodes++
		}
	}

	return episodes
}

// heldEpisodesFor returns the episodes of a season a version holds, when
// the unit is a season: what a season pack is weighed against.
func heldEpisodesFor(media core.Media, unitID, versionID int64) []core.HeldEpisode {
	var season *core.Unit
	for i := range media.Units {
		if media.Units[i].ID == unitID && media.Units[i].Kind == core.UnitKindSeason {
			season = &media.Units[i]
		}
	}
	if season == nil {
		return nil
	}

	var held []core.HeldEpisode
	for _, unit := range media.Units {
		if unit.Kind != core.UnitKindEpisode || unit.SeasonNumber != season.SeasonNumber {
			continue
		}
		if file, found := media.FileOf(unit.ID, versionID); found {
			held = append(held, core.HeldEpisode{Episode: unit.EpisodeNumber, File: file.Held()})
		}
	}

	return held
}

// When an episode missing no longer makes a season pack worth taking (ADR
// 0085): packsWithout packs of the season were tried without bringing it,
// each taken packSettled after it came out or later.
const (
	packsWithout = 2
	packSettled  = 14 * 24 * time.Hour
)

// missingEpisodesFor returns the episodes of a season a version wants and
// holds no file for, when the unit is a season: monitored and out at now. A
// season pack brings them (ADR 0072), but for those the packs tried show no
// pack holds (ADR 0085).
func missingEpisodesFor(media core.Media, grabs []core.Grab, unitID, versionID int64, now time.Time) []int {
	var season *core.Unit
	for i := range media.Units {
		if media.Units[i].ID == unitID && media.Units[i].Kind == core.UnitKindSeason {
			season = &media.Units[i]
		}
	}
	if season == nil {
		return nil
	}

	tried := packsTried(media, grabs, *season, versionID)
	var missing []int
	for _, unit := range media.Units {
		if unit.Kind != core.UnitKindEpisode || unit.SeasonNumber != season.SeasonNumber || !unit.Monitored ||
			unit.ReleaseDate.IsZero() || unit.ReleaseDate.After(now) {
			continue
		}
		if _, found := media.FileOf(unit.ID, versionID); found {
			continue
		}
		without := 0
		for _, taken := range tried {
			if !taken.Before(unit.ReleaseDate.Add(packSettled)) {
				without++
			}
		}
		if without < packsWithout {
			missing = append(missing, unit.EpisodeNumber)
		}
	}

	return missing
}

// packsTried returns when each pack of a season whose import ended was last
// taken for a version, by its name: imported, or with nothing better than
// what the version holds.
func packsTried(media core.Media, grabs []core.Grab, season core.Unit, versionID int64) map[string]time.Time {
	tried := map[string]time.Time{}
	for _, grab := range grabs {
		if grab.VersionID != versionID || grab.Status != core.GrabImported && grab.Status != core.GrabUnneeded {
			continue
		}
		units := media.UnitsFor(ReadReleaseName(grab.ReleaseName))
		if !slices.ContainsFunc(units, func(unit core.Unit) bool { return unit.ID == season.ID }) {
			continue
		}
		name := strings.ToLower(strings.TrimSpace(grab.ReleaseName))
		if grab.GrabbedAt.After(tried[name]) {
			tried[name] = grab.GrabbedAt
		}
	}

	return tried
}
