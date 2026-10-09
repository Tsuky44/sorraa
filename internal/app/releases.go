package app

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/Tsuky44/sorraa/internal/core"
	"github.com/Tsuky44/sorraa/internal/parser"
)

// MaxReleaseNameLength is the longest release name read, in characters.
const MaxReleaseNameLength = 500

// ProfileReader is the port to one quality profile.
type ProfileReader interface {
	// QualityProfile returns core.ErrQualityProfileNotFound for an unknown
	// profile.
	QualityProfile(ctx context.Context, id int64) (core.QualityProfile, error)
}

// ReleaseEvaluation is what a release name says and what the engine decides
// of it under one quality profile.
type ReleaseEvaluation struct {
	Release  core.ReleaseInfo
	Decision core.Decision
}

// Releases is the use cases around releases: reading their names and
// deciding which to take.
type Releases struct {
	profiles ProfileReader
}

// NewReleases wires the release use cases to their port.
func NewReleases(profiles ProfileReader) *Releases {
	return &Releases{profiles: profiles}
}

// EvaluationRequest is a release name to weigh against a quality profile.
type EvaluationRequest struct {
	Name      string
	ProfileID int64
	// Held is what the version already holds, or nil.
	Held *core.HeldFile
	// OriginalLanguage is the ISO 639-1 code of the language the title was
	// made in, or empty when unknown.
	OriginalLanguage string
}

// Evaluate reads a release name and decides whether a version using the
// given quality profile would take it. Nothing is searched, grabbed or
// stored: it shows how a choice is made.
func (r *Releases) Evaluate(ctx context.Context, request EvaluationRequest) (ReleaseEvaluation, error) {
	name, profileID, held := strings.TrimSpace(request.Name), request.ProfileID, request.Held
	original := strings.ToLower(strings.TrimSpace(request.OriginalLanguage))
	if length := utf8.RuneCountInString(name); length == 0 || length > MaxReleaseNameLength {
		return ReleaseEvaluation{}, fmt.Errorf("%w: a release name is 1 to %d characters long", core.ErrInvalid, MaxReleaseNameLength)
	}
	if held != nil {
		if !held.Quality.Valid() {
			return ReleaseEvaluation{}, fmt.Errorf("%w: unknown held quality %q", core.ErrInvalid, held.Quality)
		}
		held.Revision = max(held.Revision, 1)
	}
	profile, err := r.profiles.QualityProfile(ctx, profileID)
	if err != nil {
		return ReleaseEvaluation{}, fmt.Errorf("evaluate release: quality profile %d: %w", profileID, err)
	}

	release := ReadReleaseName(name)

	return ReleaseEvaluation{Release: release, Decision: core.Decide(profile, release, held, original)}, nil
}

// ReadReleaseName reads what the name of a release says, in the terms of the
// domain.
func ReadReleaseName(name string) core.ReleaseInfo {
	parsed := parser.Parse(name)

	hdr := make([]string, 0, len(parsed.HDR))
	for _, format := range parsed.HDR {
		hdr = append(hdr, string(format))
	}
	languages := parsed.Languages
	if languages == nil {
		languages = []string{}
	}

	return core.ReleaseInfo{
		Title:         parsed.Title,
		Year:          parsed.Year,
		Seasons:       parsed.Seasons,
		Episodes:      parsed.Episodes,
		Source:        core.Source(parsed.Source),
		Remux:         parsed.Remux,
		Resolution:    parsed.Resolution,
		VideoCodec:    string(parsed.VideoCodec),
		AudioCodec:    string(parsed.AudioCodec),
		AudioChannels: parsed.AudioChannels,
		HDR:           hdr,
		Languages:     languages,
		Edition:       parsed.Edition,
		Group:         parsed.Group,
		Proper:        parsed.Proper,
		Repack:        parsed.Repack,
		Revision:      parsed.Revision,
	}
}
