package app

import (
	"slices"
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

// missingEpisodesFor returns the episodes of a season a version wants and
// holds no file for, when the unit is a season: monitored and out at now. A
// season pack brings them (ADR 0072).
func missingEpisodesFor(media core.Media, unitID, versionID int64, now time.Time) []int {
	var season *core.Unit
	for i := range media.Units {
		if media.Units[i].ID == unitID && media.Units[i].Kind == core.UnitKindSeason {
			season = &media.Units[i]
		}
	}
	if season == nil {
		return nil
	}

	var missing []int
	for _, unit := range media.Units {
		if unit.Kind != core.UnitKindEpisode || unit.SeasonNumber != season.SeasonNumber || !unit.Monitored ||
			unit.ReleaseDate.IsZero() || unit.ReleaseDate.After(now) {
			continue
		}
		if _, found := media.FileOf(unit.ID, versionID); !found {
			missing = append(missing, unit.EpisodeNumber)
		}
	}

	return missing
}
