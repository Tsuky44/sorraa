package app

import (
	"context"
	"errors"
	"fmt"
	"path"

	"github.com/Tsuky44/sorraa/internal/core"
)

// ArrivalReader is the port to how the files of a media came: what the
// history says of the latest import of each unit.
type ArrivalReader interface {
	// UnitArrivals tells, per unit, core.EventUpgraded when its latest
	// import replaced a file, core.EventImported when it filled an empty
	// place. A unit never imported is absent.
	UnitArrivals(ctx context.Context, mediaID int64) (map[int64]core.EventKind, error)
}

// FileDetail is a file a version of a media holds for one unit, with what
// is known of it (ADR 0044).
type FileDetail struct {
	File core.MediaFile
	// Name is what the name says: that of the release the file came
	// from, else that of the file (NameFromRelease false).
	Name            core.ReleaseInfo
	NameFromRelease bool
	// Formats are the custom formats the file matches with the profile of
	// its version as it is now, and CurrentFormatScore their sum; File
	// keeps the score worked out at its import.
	Formats            []core.FormatMatch
	CurrentFormatScore int
	// BelowCutoff tells a quality under the cutoff of the profile.
	BelowCutoff bool
	// Upgraded tells that the latest import of the unit replaced a file.
	Upgraded bool
}

// VersionTerms is the profile a version of a media follows; Profile is nil
// when it follows none.
type VersionTerms struct {
	VersionID int64
	Profile   *core.ProfileTerms
}

// MediaFileDetails is every file a media holds, in detail, with the terms
// of the profiles of its versions.
type MediaFileDetails struct {
	Files    []FileDetail
	Versions []VersionTerms
}

// FileDetails is the use case that tells what the files of a media are
// (UI-05, EF-34): what their names say, what the probe read, how the
// profile scores them now.
type FileDetails struct {
	media    MediaReader
	profiles ProfileReader
	formats  FormatLister
	arrivals ArrivalReader
}

// NewFileDetails wires the use case to its ports.
func NewFileDetails(media MediaReader, profiles ProfileReader, formats FormatLister, arrivals ArrivalReader) *FileDetails {
	return &FileDetails{media: media, profiles: profiles, formats: formats, arrivals: arrivals}
}

// Files returns the files the versions of a media hold, in detail. It
// returns core.ErrMediaNotFound for an unknown media.
func (d *FileDetails) Files(ctx context.Context, mediaID int64) (MediaFileDetails, error) {
	media, err := d.media.Media(ctx, mediaID)
	if err != nil {
		return MediaFileDetails{}, fmt.Errorf("files of media %d: %w", mediaID, err)
	}
	arrivals, err := d.arrivals.UnitArrivals(ctx, mediaID)
	if err != nil {
		return MediaFileDetails{}, fmt.Errorf("files of media %d: %w", mediaID, err)
	}

	details := MediaFileDetails{Files: make([]FileDetail, 0, len(media.Files)), Versions: make([]VersionTerms, 0, len(media.Versions))}
	targets := map[int64]core.Target{}
	var formats []core.CustomFormat
	for _, version := range media.Versions {
		terms := VersionTerms{VersionID: version.ID}
		if version.EffectiveQualityProfileID != 0 {
			profile, err := d.profiles.QualityProfile(ctx, version.EffectiveQualityProfileID)
			switch {
			case errors.Is(err, core.ErrQualityProfileNotFound):
			case err != nil:
				return MediaFileDetails{}, fmt.Errorf("files of media %d: %w", mediaID, err)
			default:
				if formats == nil {
					if formats, err = d.formats.CustomFormats(ctx); err != nil {
						return MediaFileDetails{}, fmt.Errorf("files of media %d: %w", mediaID, err)
					}
				}
				targets[version.ID] = core.Target{Profile: profile, Formats: formats, OriginalLanguage: media.OriginalLanguage}
				profileTerms := profile.Terms()
				terms.Profile = &profileTerms
			}
		}
		details.Versions = append(details.Versions, terms)
	}

	for _, file := range media.Files {
		detail := FileDetail{File: file, Formats: []core.FormatMatch{}, Upgraded: arrivals[file.UnitID] == core.EventUpgraded}
		detail.Name, detail.NameFromRelease = nameOf(file)
		if target, found := targets[file.VersionID]; found {
			decision := core.Decide(target, weighedAs(file, detail.Name))
			detail.Formats, detail.CurrentFormatScore = decision.Formats, decision.FormatScore
			detail.BelowCutoff = !target.Profile.CutoffMet(file.Quality)
		}
		details.Files = append(details.Files, detail)
	}

	return details, nil
}

// nameOf reads what the name of a held file says: that of the release it
// came from, which says the most, else that of the file itself.
func nameOf(file core.MediaFile) (core.ReleaseInfo, bool) {
	if file.ReleaseName != "" {
		return ReadReleaseName(file.ReleaseName), true
	}
	base := path.Base(file.Path)

	return ReadReleaseName(base[:len(base)-len(path.Ext(base))]), false
}

// weighedAs is the file as the engine weighs it: what its name says, with
// its size and the languages kept for it (read in the file when it was
// probed).
func weighedAs(file core.MediaFile, name core.ReleaseInfo) core.ReleaseInfo {
	info := name
	info.Size = file.Size
	if len(file.Languages) > 0 {
		info.Languages = file.Languages
	}
	if len(file.SubtitleLanguages) > 0 {
		info.SubtitleLanguages = file.SubtitleLanguages
	}

	return info
}
