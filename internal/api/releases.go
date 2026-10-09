package api

import (
	"context"
	"fmt"

	"github.com/Tsuky44/sorraa/internal/api/apigen"
	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
)

// Releases is the port to the release use cases.
type Releases interface {
	Evaluate(ctx context.Context, request app.EvaluationRequest) (app.ReleaseEvaluation, error)
}

func (s *server) EvaluateRelease(ctx context.Context, request apigen.EvaluateReleaseRequestObject) (apigen.EvaluateReleaseResponseObject, error) {
	if request.Body == nil {
		return nil, fmt.Errorf("%w: no body", core.ErrInvalid)
	}

	var held *core.HeldFile
	if request.Body.HeldQuality != nil {
		held = &core.HeldFile{Quality: core.Quality(*request.Body.HeldQuality)}
		if request.Body.HeldRevision != nil {
			held.Revision = *request.Body.HeldRevision
		}
		if request.Body.HeldLanguages != nil {
			held.Languages = *request.Body.HeldLanguages
		}
	}

	evaluated := app.EvaluationRequest{Name: request.Body.Name, ProfileID: request.Body.QualityProfileId, Held: held}
	if request.Body.OriginalLanguage != nil {
		evaluated.OriginalLanguage = *request.Body.OriginalLanguage
	}

	evaluation, err := s.Releases.Evaluate(ctx, evaluated)
	if err != nil {
		return nil, err
	}

	return apigen.EvaluateRelease200JSONResponse{
		Release:  toReleaseInfo(evaluation.Release),
		Decision: toDecision(evaluation.Decision),
	}, nil
}

func toReleaseInfo(release core.ReleaseInfo) apigen.ReleaseInfo {
	out := apigen.ReleaseInfo{
		Title:     release.Title,
		Seasons:   release.Seasons,
		Episodes:  release.Episodes,
		Quality:   string(release.Quality()),
		Remux:     release.Remux,
		Hdr:       release.HDR,
		Languages: release.Languages,
		Proper:    release.Proper,
		Repack:    release.Repack,
		Revision:  release.Revision,
	}
	if out.Seasons == nil {
		out.Seasons = []int{}
	}
	if out.Episodes == nil {
		out.Episodes = []int{}
	}
	if release.Year != 0 {
		out.Year = &release.Year
	}
	if release.Resolution != 0 {
		out.Resolution = &release.Resolution
	}
	out.Source = optional(string(release.Source))
	out.VideoCodec = optional(release.VideoCodec)
	out.AudioCodec = optional(release.AudioCodec)
	out.AudioChannels = optional(release.AudioChannels)
	out.Edition = optional(release.Edition)
	out.Group = optional(release.Group)

	return out
}

func toDecision(decision core.Decision) apigen.Decision {
	out := apigen.Decision{
		Accepted:     decision.Accepted,
		Upgrade:      decision.Upgrade,
		Quality:      string(decision.Quality),
		QualityCount: decision.QualityCount,
		Revision:     decision.Revision,
		Rejections:   make([]apigen.Rejection, 0, len(decision.Rejections)),
	}
	if decision.QualityRank != 0 {
		out.QualityRank = &decision.QualityRank
	}
	if decision.Language != "" {
		language := apigen.LanguageMatch(decision.Language)
		out.Language = &language
	}
	for _, rejection := range decision.Rejections {
		out.Rejections = append(out.Rejections, apigen.Rejection{
			Reason:  apigen.RejectionReason(rejection.Reason),
			Quality: optional(string(rejection.Quality)),
			Cutoff:  optional(string(rejection.Cutoff)),
		})
	}

	return out
}

// optional returns nil for an empty text: the field is left out.
func optional(text string) *string {
	if text == "" {
		return nil
	}

	return &text
}
