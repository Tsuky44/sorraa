package app

import (
	"path"
	"strings"

	"github.com/Tsuky44/sorraa/internal/core"
)

// What a tidy finding says of the two files of a pair, and why one is kept
// (ADR 0052).

// readTidyFile reads what the name of a file found says of it, and its
// folders for what the name leaves out, as a folder import reads it; size is
// its size, which the size tiers of the custom formats count.
func readTidyFile(rel string, size int64) core.ReleaseInfo {
	base := path.Base(rel)
	info := ReadReleaseName(strings.TrimSuffix(base, path.Ext(base)))
	for dir := path.Dir(rel); dir != "." && dir != "/" && dir != ""; dir = path.Dir(dir) {
		folder := ReadReleaseName(path.Base(dir))
		if info.Quality() == core.QualityUnknown && folder.Quality() != core.QualityUnknown {
			info.Source, info.Resolution, info.Remux, info.Light = folder.Source, folder.Resolution, folder.Remux, folder.Light
		}
		if info.Resolution == 0 {
			info.Resolution = folder.Resolution
		}
		if len(info.Languages) == 0 {
			info.Languages = folder.Languages
		}
		if len(info.SubtitleLanguages) == 0 {
			info.SubtitleLanguages = folder.SubtitleLanguages
		}
	}
	info.Size = size
	info.Revision = max(info.Revision, 1)

	return info
}

// lowestSource reads a file whose name gives a resolution and no source as
// of the lowest source of that resolution, so that weighing it never makes
// it better than it is.
func lowestSource(info core.ReleaseInfo) core.ReleaseInfo {
	if info.Source == "" && info.Resolution > 0 {
		info.Source = core.SourceTV
	}

	return info
}

// resolutionOf returns the lines of a quality, or those the name of the file
// gives when the quality says none.
func resolutionOf(quality core.Quality, rel string) int {
	if _, lines, _ := quality.SourceAndResolution(); lines > 0 {
		return lines
	}

	return readTidyFile(rel, 0).Resolution
}

// about makes the finding about a title.
func (item *TidyItem) about(media core.Media) {
	item.MediaID, item.MediaKind, item.MediaTitle = media.ID, media.Kind, media.Title
}

// forUnit names the film or episode the finding is a copy of.
func (item *TidyItem) forUnit(media core.Media, unitID int64) {
	for _, unit := range media.Units {
		if unit.ID != unitID {
			continue
		}
		item.UnitID, item.UnitTitle = unit.ID, unit.Title
		if unit.Kind == core.UnitKindEpisode {
			item.SeasonNumber, item.EpisodeNumber = unit.SeasonNumber, unit.EpisodeNumber
		}

		return
	}
}

// found describes the file found from what its name says.
func (item *TidyItem) found(info core.ReleaseInfo) {
	item.CandidateQuality = info.Quality()
	item.CandidateResolution = info.Resolution
	item.CandidateLanguages = info.Languages
}

// keepLibraryFile makes a file the library holds the kept file of the pair.
func (item *TidyItem) keepLibraryFile(kept core.MediaFile, roots map[int64]core.RootFolder) {
	item.KeptRootFolderID = kept.RootFolderID
	item.KeptRootPath = roots[kept.RootFolderID].Path
	item.KeptPath, item.KeptSize, item.KeptQuality = kept.Path, kept.Size, kept.Quality
	item.KeptResolution = resolutionOf(kept.Quality, kept.Path)
	item.KeptLanguages = kept.Languages
	item.KeptMediaFileID, item.KeptFormatScore = kept.ID, kept.FormatScore
}

// keepFoundFile makes another file found the kept file of the pair.
func (item *TidyItem) keepFoundFile(root core.RootFolder, kept untrackedFile) {
	item.KeptRootFolderID, item.KeptRootPath = root.ID, root.Path
	item.KeptPath, item.KeptSize = kept.entry.Path, kept.entry.Size
	item.KeptQuality = kept.info.Quality()
	item.KeptResolution = kept.info.Resolution
	item.KeptLanguages = kept.info.Languages
	item.KeptBecause = TidyKeptLarger
}

// duplicateOf makes the finding a duplicate of a file the library holds,
// and weighs the file found against it with the decision engine and the
// profile of its version, as if an indexer offered it. This is advice: the
// library file stays the one kept.
func (idx *tidyIndex) duplicateOf(item *TidyItem, media core.Media, held core.MediaFile, info core.ReleaseInfo) {
	item.Category = TidyDuplicate
	item.about(media)
	item.forUnit(media, held.UnitID)
	item.found(info)
	item.keepLibraryFile(held, idx.roots)
	item.KeptBecause = TidyKeptLibraryFile
	if strings.EqualFold(path.Base(item.Path), path.Base(held.Path)) && item.Size == held.Size {
		item.KeptBecause = TidyKeptIdenticalCopy
	}

	profile, ok := idx.profileOf(media, held.VersionID)
	if !ok {
		return
	}
	target := core.Target{
		Profile: profile, Formats: idx.formats, OriginalLanguage: media.OriginalLanguage,
		Held: &core.HeldFile{
			Quality: held.Quality, Revision: held.Revision, Languages: held.Languages,
			SubtitleLanguages: held.SubtitleLanguages, FormatScore: held.FormatScore,
		},
	}
	decision := core.Decide(target, lowestSource(info))
	item.ProfileName = profile.Name
	item.CandidateFormatScore, item.CandidateScored = decision.FormatScore, true
	if item.KeptBecause == TidyKeptIdenticalCopy {
		return
	}
	item.FoundBetter = decision.Upgrade
	if !decision.Upgrade {
		item.FoundRejections = decision.Rejections
	}
}

// profileOf returns the quality profile that applies to a version of a
// media, if there is one.
func (idx *tidyIndex) profileOf(media core.Media, versionID int64) (core.QualityProfile, bool) {
	if len(idx.profiles) == 0 {
		return core.QualityProfile{}, false
	}
	for _, version := range media.WithProfiles(idx.profiles).Versions {
		if version.ID != versionID || version.EffectiveQualityProfileID == 0 {
			continue
		}
		for _, profile := range idx.profiles {
			if profile.ID == version.EffectiveQualityProfileID {
				return profile, true
			}
		}
	}

	return core.QualityProfile{}, false
}

// ownerOf returns the title whose folder holds a path of a root folder: a
// folder the library keeps files of, or the folder of a series.
func (idx *tidyIndex) ownerOf(rootID int64, rel string) (core.Media, bool) {
	top, _, _ := strings.Cut(rel, "/")
	if media, ok := idx.claimedSeries[rootID][top]; ok {
		return media, true
	}
	if ref, ok := idx.claimedMovieFolders[rootID][top]; ok {
		return ref.media, true
	}
	if strings.Contains(rel, "/") {
		return idx.matchSeriesForPath(rootID, rel)
	}

	return core.Media{}, false
}
