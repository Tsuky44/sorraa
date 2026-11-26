package api

import (
	"context"
	"fmt"
	"strconv"

	"github.com/Tsuky44/sorraa/internal/api/apigen"
	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
)

// FormatLadders is the port to the format ladder use cases.
type FormatLadders interface {
	List(ctx context.Context) ([]app.LadderWithTiers, error)
	Add(ctx context.Context, draft app.FormatLadderDraft) (app.LadderWithTiers, error)
	Replace(ctx context.Context, id int64, draft app.FormatLadderDraft) (app.LadderWithTiers, error)
	Remove(ctx context.Context, id int64) error
}

// FormatImporter is the port to the reading of custom formats exported by
// another tool.
type FormatImporter interface {
	PreviewFormats(text string) (app.FormatImportPreview, error)
}

// Presets is the port to the quality profiles shipped with sorraa.
type Presets interface {
	List() []app.Preset
	Apply(ctx context.Context, id, name string, defaultFor []core.MediaKind) (core.QualityProfile, []app.PresetOutcome, error)
}

func (s *server) ListFormatLadders(ctx context.Context, _ apigen.ListFormatLaddersRequestObject) (apigen.ListFormatLaddersResponseObject, error) {
	ladders, err := s.FormatLadders.List(ctx)
	if err != nil {
		return nil, err
	}

	response := apigen.ListFormatLadders200JSONResponse{Items: make([]apigen.FormatLadder, 0, len(ladders))}
	for _, ladder := range ladders {
		response.Items = append(response.Items, toFormatLadder(ladder))
	}

	return response, nil
}

func (s *server) AddFormatLadder(ctx context.Context, request apigen.AddFormatLadderRequestObject) (apigen.AddFormatLadderResponseObject, error) {
	if request.Body == nil {
		return nil, fmt.Errorf("%w: no body", core.ErrInvalid)
	}

	ladder, err := s.FormatLadders.Add(ctx, toLadderDraft(*request.Body))
	if err != nil {
		return nil, err
	}
	location := BasePath + "/format-ladders/" + strconv.FormatInt(ladder.Ladder.ID, 10)

	return apigen.AddFormatLadder201JSONResponse{
		Body:    toFormatLadder(ladder),
		Headers: apigen.AddFormatLadder201ResponseHeaders{Location: &location},
	}, nil
}

func (s *server) ReplaceFormatLadder(ctx context.Context, request apigen.ReplaceFormatLadderRequestObject) (apigen.ReplaceFormatLadderResponseObject, error) {
	if request.Body == nil {
		return nil, fmt.Errorf("%w: no body", core.ErrInvalid)
	}

	ladder, err := s.FormatLadders.Replace(ctx, request.FormatLadderId, toLadderDraft(*request.Body))
	if err != nil {
		return nil, err
	}

	return apigen.ReplaceFormatLadder200JSONResponse(toFormatLadder(ladder)), nil
}

func (s *server) RemoveFormatLadder(ctx context.Context, request apigen.RemoveFormatLadderRequestObject) (apigen.RemoveFormatLadderResponseObject, error) {
	if err := s.FormatLadders.Remove(ctx, request.FormatLadderId); err != nil {
		return nil, err
	}

	return apigen.RemoveFormatLadder204Response{}, nil
}

func (s *server) PreviewCustomFormatImport(
	_ context.Context, request apigen.PreviewCustomFormatImportRequestObject,
) (apigen.PreviewCustomFormatImportResponseObject, error) {
	if request.Body == nil {
		return nil, fmt.Errorf("%w: no body", core.ErrInvalid)
	}

	preview, err := s.FormatImporter.PreviewFormats(request.Body.Text)
	if err != nil {
		return nil, err
	}

	response := apigen.PreviewCustomFormatImport200JSONResponse{
		Formats:  make([]apigen.CustomFormatDraft, 0, len(preview.Formats)),
		Ladders:  make([]apigen.FormatLadderDraft, 0, len(preview.Ladders)),
		Warnings: make([]apigen.FormatImportWarning, 0, len(preview.Warnings)),
	}
	for _, format := range preview.Formats {
		response.Formats = append(response.Formats, apigen.CustomFormatDraft{
			Name: format.Name, Conditions: fromConditions(format.Conditions), InFilename: &format.InFilename,
		})
	}
	for _, ladder := range preview.Ladders {
		draft := apigen.FormatLadderDraft{
			Name: ladder.Name, PerEpisode: &ladder.PerEpisode, Tiers: make([]apigen.FormatLadderTierDraft, 0, len(ladder.Tiers)),
		}
		for _, tier := range ladder.Tiers {
			draft.Tiers = append(draft.Tiers, apigen.FormatLadderTierDraft{
				Name: tier.Name, Conditions: fromConditions(tier.Conditions), InFilename: &tier.InFilename,
			})
		}
		response.Ladders = append(response.Ladders, draft)
	}
	for _, warning := range preview.Warnings {
		response.Warnings = append(response.Warnings, apigen.FormatImportWarning{
			Format: warning.Format, Code: apigen.FormatImportWarningCode(warning.Code), Detail: warning.Detail,
		})
	}

	return response, nil
}

func (s *server) ListQualityProfilePresets(
	context.Context, apigen.ListQualityProfilePresetsRequestObject,
) (apigen.ListQualityProfilePresetsResponseObject, error) {
	presets := s.Presets.List()

	response := apigen.ListQualityProfilePresets200JSONResponse{Items: make([]apigen.QualityProfilePreset, 0, len(presets))}
	for _, preset := range presets {
		out := apigen.QualityProfilePreset{
			Id: preset.ID, Name: preset.Name, Description: preset.Description,
			Qualities: make([]string, 0, len(preset.Qualities)), Cutoff: string(preset.Cutoff),
			Languages: append([]string{}, preset.Languages...), LanguageRequired: preset.LanguageRequired,
			MinFormatScore: preset.MinFormatScore, FormatScoreCutoff: preset.FormatScoreCutoff, MinFormatScoreGain: max(preset.MinFormatScoreGain, 1),
			DefaultFor: make([]apigen.MediaKind, 0, len(preset.DefaultFor)),
			Ladders:    make([]apigen.PresetLadder, 0, len(preset.Ladders)),
			Formats:    fromPresetFormats(preset.Formats),
		}
		for _, quality := range preset.Qualities {
			out.Qualities = append(out.Qualities, string(quality))
		}
		for _, kind := range preset.DefaultFor {
			out.DefaultFor = append(out.DefaultFor, apigen.MediaKind(kind))
		}
		for _, ladder := range preset.Ladders {
			out.Ladders = append(out.Ladders, apigen.PresetLadder{
				Name: ladder.Name, PerEpisode: ladder.PerEpisode, Tiers: fromPresetFormats(ladder.Tiers),
			})
		}
		response.Items = append(response.Items, out)
	}

	return response, nil
}

func (s *server) ApplyQualityProfilePreset(
	ctx context.Context, request apigen.ApplyQualityProfilePresetRequestObject,
) (apigen.ApplyQualityProfilePresetResponseObject, error) {
	var name string
	var defaultFor []core.MediaKind
	if request.Body != nil {
		if request.Body.Name != nil {
			name = *request.Body.Name
		}
		if request.Body.DefaultFor != nil {
			defaultFor = toKinds(*request.Body.DefaultFor)
		}
	}

	profile, outcomes, err := s.Presets.Apply(ctx, request.PresetId, name, defaultFor)
	if err != nil {
		return nil, err
	}

	response := apigen.ApplyQualityProfilePreset201JSONResponse{
		Profile: toQualityProfile(profile), Outcomes: make([]apigen.PresetOutcome, 0, len(outcomes)),
	}
	for _, outcome := range outcomes {
		response.Outcomes = append(response.Outcomes, apigen.PresetOutcome{
			Name: outcome.Name, Outcome: apigen.PresetOutcomeOutcome(outcome.Outcome), As: optional(outcome.As),
		})
	}

	return response, nil
}

func (s *server) SimulateQualityProfiles(
	ctx context.Context, request apigen.SimulateQualityProfilesRequestObject,
) (apigen.SimulateQualityProfilesResponseObject, error) {
	if request.Body == nil {
		return nil, fmt.Errorf("%w: no body", core.ErrInvalid)
	}

	asked := app.SimulationRequest{
		Profiles: make([]app.QualityProfileDraft, 0, len(request.Body.Profiles)),
		Releases: make([]app.SimulatedRelease, 0, len(request.Body.Releases)),
	}
	for _, profile := range request.Body.Profiles {
		asked.Profiles = append(asked.Profiles, toProfileDraft(profile))
	}
	for _, release := range request.Body.Releases {
		simulated := app.SimulatedRelease{Name: release.Name}
		if release.Size != nil {
			simulated.Size = *release.Size
		}
		if release.PackEpisodes != nil {
			simulated.PackEpisodes = *release.PackEpisodes
		}
		if release.Flags != nil {
			for _, flag := range *release.Flags {
				simulated.Flags = append(simulated.Flags, string(flag))
			}
		}
		asked.Releases = append(asked.Releases, simulated)
	}
	if request.Body.HeldQuality != nil {
		asked.Held = &core.HeldFile{Quality: core.Quality(*request.Body.HeldQuality)}
		if request.Body.HeldFormatScore != nil {
			asked.Held.FormatScore = *request.Body.HeldFormatScore
		}
		if request.Body.HeldLanguages != nil {
			asked.Held.Languages = *request.Body.HeldLanguages
		}
	}
	if request.Body.OriginalLanguage != nil {
		asked.OriginalLanguage = *request.Body.OriginalLanguage
	}
	if request.Body.MultiLanguages != nil {
		asked.MultiLanguages = *request.Body.MultiLanguages
	}

	simulated, err := s.Releases.Simulate(ctx, asked)
	if err != nil {
		return nil, err
	}

	response := apigen.SimulateQualityProfiles200JSONResponse{Items: make([]apigen.SimulatedDecisions, 0, len(simulated))}
	for _, entry := range simulated {
		out := apigen.SimulatedDecisions{Release: toReleaseInfo(entry.Release), Decisions: make([]apigen.Decision, 0, len(entry.Decisions))}
		for _, decision := range entry.Decisions {
			out.Decisions = append(out.Decisions, toDecision(decision))
		}
		response.Items = append(response.Items, out)
	}

	return response, nil
}

func toLadderDraft(body apigen.FormatLadderDraft) app.FormatLadderDraft {
	draft := app.FormatLadderDraft{
		Name: body.Name, PerEpisode: body.PerEpisode != nil && *body.PerEpisode,
		Tiers: make([]app.FormatLadderTierDraft, 0, len(body.Tiers)),
	}
	for _, tier := range body.Tiers {
		entry := app.FormatLadderTierDraft{CustomFormatDraft: app.CustomFormatDraft{
			Name: tier.Name, Conditions: toConditions(tier.Conditions), InFilename: tier.InFilename != nil && *tier.InFilename,
		}}
		if tier.Id != nil {
			entry.ID = *tier.Id
		}
		draft.Tiers = append(draft.Tiers, entry)
	}

	return draft
}

func toFormatLadder(ladder app.LadderWithTiers) apigen.FormatLadder {
	out := apigen.FormatLadder{
		Id: ladder.Ladder.ID, Name: ladder.Ladder.Name, PerEpisode: ladder.Ladder.PerEpisode,
		Tiers: make([]apigen.CustomFormat, 0, len(ladder.Tiers)),
	}
	for _, tier := range ladder.Tiers {
		out.Tiers = append(out.Tiers, toCustomFormat(tier))
	}

	return out
}

// fromConditions writes conditions for the API; `required` is left out when
// it is not set.
func fromConditions(conditions []core.Condition) []apigen.Condition {
	out := make([]apigen.Condition, 0, len(conditions))
	for _, condition := range conditions {
		written := apigen.Condition{Kind: apigen.ConditionKind(condition.Kind), Value: condition.Value, Negate: &condition.Negate}
		if condition.Required {
			written.Required = &condition.Required
		}
		out = append(out, written)
	}

	return out
}

func fromPresetFormats(formats []app.PresetFormat) []apigen.PresetFormat {
	out := make([]apigen.PresetFormat, 0, len(formats))
	for _, format := range formats {
		conditions := make([]core.Condition, 0, len(format.Conditions))
		for _, condition := range format.Conditions {
			conditions = append(conditions, core.Condition{
				Kind: condition.Kind, Value: condition.Value, Negate: condition.Negate, Required: condition.Required,
			})
		}
		out = append(out, apigen.PresetFormat{
			Name: format.Name, Conditions: fromConditions(conditions), InFilename: format.InFilename,
			Score: format.Score, Forbidden: format.Forbidden,
		})
	}

	return out
}
