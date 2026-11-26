package api

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"slices"
	"strconv"

	"github.com/Tsuky44/sorraa/internal/api/apigen"
	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
)

// QualityProfiles is the port to the quality profile use cases.
type QualityProfiles interface {
	Qualities() []core.QualityDefinition
	List(ctx context.Context) ([]core.QualityProfile, error)
	Get(ctx context.Context, id int64) (core.QualityProfile, error)
	Add(ctx context.Context, draft app.QualityProfileDraft) (core.QualityProfile, error)
	Replace(ctx context.Context, id int64, draft app.QualityProfileDraft) (core.QualityProfile, error)
	Remove(ctx context.Context, id int64) error
}

func (s *server) ListQualities(context.Context, apigen.ListQualitiesRequestObject) (apigen.ListQualitiesResponseObject, error) {
	definitions := s.QualityProfiles.Qualities()

	response := apigen.ListQualities200JSONResponse{Items: make([]apigen.Quality, 0, len(definitions))}
	for _, definition := range definitions {
		quality := apigen.Quality{Id: string(definition.Quality), Name: definition.Name}
		if definition.Resolution != 0 {
			quality.Resolution = &definition.Resolution
		}
		response.Items = append(response.Items, quality)
	}

	return response, nil
}

func (s *server) ListQualityProfiles(ctx context.Context, _ apigen.ListQualityProfilesRequestObject) (apigen.ListQualityProfilesResponseObject, error) {
	profiles, err := s.QualityProfiles.List(ctx)
	if err != nil {
		return nil, err
	}

	response := apigen.ListQualityProfiles200JSONResponse{Items: make([]apigen.QualityProfile, 0, len(profiles))}
	for _, profile := range profiles {
		response.Items = append(response.Items, toQualityProfile(profile))
	}

	return response, nil
}

func (s *server) AddQualityProfile(ctx context.Context, request apigen.AddQualityProfileRequestObject) (apigen.AddQualityProfileResponseObject, error) {
	if request.Body == nil {
		return nil, fmt.Errorf("%w: no body", core.ErrInvalid)
	}

	profile, err := s.QualityProfiles.Add(ctx, toProfileDraft(*request.Body))
	if err != nil {
		return nil, err
	}
	location := BasePath + "/quality-profiles/" + strconv.FormatInt(profile.ID, 10)

	return apigen.AddQualityProfile201JSONResponse{
		Body:    toQualityProfile(profile),
		Headers: apigen.AddQualityProfile201ResponseHeaders{Location: &location},
	}, nil
}

func (s *server) GetQualityProfile(ctx context.Context, request apigen.GetQualityProfileRequestObject) (apigen.GetQualityProfileResponseObject, error) {
	profile, err := s.QualityProfiles.Get(ctx, request.QualityProfileId)
	if err != nil {
		return nil, err
	}

	return apigen.GetQualityProfile200JSONResponse(toQualityProfile(profile)), nil
}

func (s *server) ReplaceQualityProfile(ctx context.Context, request apigen.ReplaceQualityProfileRequestObject) (apigen.ReplaceQualityProfileResponseObject, error) {
	if request.Body == nil {
		return nil, fmt.Errorf("%w: no body", core.ErrInvalid)
	}

	profile, err := s.QualityProfiles.Replace(ctx, request.QualityProfileId, toProfileDraft(*request.Body))
	if err != nil {
		return nil, err
	}

	return apigen.ReplaceQualityProfile200JSONResponse(toQualityProfile(profile)), nil
}

func (s *server) RemoveQualityProfile(ctx context.Context, request apigen.RemoveQualityProfileRequestObject) (apigen.RemoveQualityProfileResponseObject, error) {
	if err := s.QualityProfiles.Remove(ctx, request.QualityProfileId); err != nil {
		return nil, err
	}

	return apigen.RemoveQualityProfile204Response{}, nil
}

func toProfileDraft(body apigen.QualityProfileDraft) app.QualityProfileDraft {
	draft := app.QualityProfileDraft{
		Name:            body.Name,
		Qualities:       make([]core.Quality, 0, len(body.Qualities)),
		UpgradesAllowed: true,
	}
	for _, quality := range body.Qualities {
		draft.Qualities = append(draft.Qualities, core.Quality(quality))
	}
	if body.Cutoff != nil {
		draft.Cutoff = core.Quality(*body.Cutoff)
	}
	if body.UpgradesAllowed != nil {
		draft.UpgradesAllowed = *body.UpgradesAllowed
	}
	if body.DefaultFor != nil {
		draft.DefaultFor = toKinds(*body.DefaultFor)
	}
	if body.Languages != nil {
		draft.Languages = *body.Languages
	}
	if body.SubtitleLanguages != nil {
		draft.SubtitleLanguages = *body.SubtitleLanguages
	}
	if body.LanguageRequired != nil {
		draft.LanguageRequired = *body.LanguageRequired
	}
	if body.FormatScores != nil {
		draft.FormatScores = make(map[int64]int, len(*body.FormatScores))
		for _, score := range *body.FormatScores {
			if score.Forbidden != nil && *score.Forbidden {
				draft.ForbiddenFormats = append(draft.ForbiddenFormats, score.FormatId)

				continue
			}
			draft.FormatScores[score.FormatId] = score.Score
		}
	}
	if body.FormatScoreCutoff != nil {
		draft.FormatScoreCutoff = *body.FormatScoreCutoff
	}
	if body.MinFormatScoreGain != nil {
		draft.MinFormatScoreGain = *body.MinFormatScoreGain
	}
	if body.MinFormatScore != nil {
		draft.MinFormatScore = *body.MinFormatScore
	}
	if body.Rules != nil {
		rules := toReleaseRules(*body.Rules)
		draft.Rules = &rules
	}
	if body.DelayHours != nil {
		draft.DelayHours = *body.DelayHours
	}

	return draft
}

func toQualityProfile(profile core.QualityProfile) apigen.QualityProfile {
	out := apigen.QualityProfile{
		Id:              profile.ID,
		Name:            profile.Name,
		Qualities:       make([]string, 0, len(profile.Qualities)),
		Cutoff:          string(profile.Cutoff),
		UpgradesAllowed: profile.UpgradesAllowed,
		Languages:       profile.Languages,

		SubtitleLanguages: profile.SubtitleLanguages,

		LanguageRequired:   profile.LanguageRequired,
		FormatScores:       make([]apigen.FormatScore, 0, len(profile.FormatScores)),
		MinFormatScore:     profile.MinFormatScore,
		FormatScoreCutoff:  profile.FormatScoreCutoff,
		MinFormatScoreGain: max(profile.MinFormatScoreGain, 1),
		Rules:              fromReleaseRules(profile.Rules),
		DelayHours:         profile.DelayHours,
		DefaultFor:         make([]apigen.MediaKind, 0, len(profile.DefaultFor)),
	}
	for _, quality := range profile.Qualities {
		out.Qualities = append(out.Qualities, string(quality))
	}
	for _, kind := range profile.DefaultFor {
		out.DefaultFor = append(out.DefaultFor, apigen.MediaKind(kind))
	}
	// By format, for an answer that does not change from a call to the next.
	for _, formatID := range slices.Sorted(maps.Keys(profile.FormatScores)) {
		out.FormatScores = append(out.FormatScores, apigen.FormatScore{FormatId: formatID, Score: profile.FormatScores[formatID]})
	}
	forbidden := true
	for _, formatID := range profile.ForbiddenFormats {
		out.FormatScores = append(out.FormatScores, apigen.FormatScore{FormatId: formatID, Forbidden: &forbidden})
	}
	slices.SortFunc(out.FormatScores, func(a, b apigen.FormatScore) int { return cmp.Compare(a.FormatId, b.FormatId) })

	return out
}

func toReleaseRules(body apigen.ReleaseRules) core.ReleaseRules {
	rules := core.ReleaseRules{
		SizeLimits:             make([]core.SizeLimit, 0, len(body.SizeLimits)),
		MinSeeders:             body.MinSeeders,
		RejectUndersized:       body.RejectUndersized,
		PackUpgradeMinEpisodes: body.PackUpgradeMinEpisodes,
		UpgradePauseHours:      body.UpgradePauseHours,
		PackForEpisode:         core.DefaultReleaseRules().PackForEpisode,
	}
	if body.PreferredProtocol != nil {
		rules.PreferredProtocol = core.DownloadProtocol(*body.PreferredProtocol)
	}
	if body.PackForEpisode != nil {
		rules.PackForEpisode = core.PackForEpisode(*body.PackForEpisode)
	}
	for _, limit := range body.SizeLimits {
		size := core.SizeLimit{Quality: core.Quality(limit.Quality), MinPerMinute: limit.MinPerMinute, MaxPerMinute: limit.MaxPerMinute}
		if limit.PreferredPerMinute != nil {
			size.PreferredPerMinute = *limit.PreferredPerMinute
		}
		rules.SizeLimits = append(rules.SizeLimits, size)
	}

	return rules
}

func fromReleaseRules(rules core.ReleaseRules) apigen.ReleaseRules {
	out := apigen.ReleaseRules{
		SizeLimits:             make([]apigen.SizeLimit, 0, len(rules.SizeLimits)),
		MinSeeders:             rules.MinSeeders,
		RejectUndersized:       rules.RejectUndersized,
		PackUpgradeMinEpisodes: rules.PackUpgradeMinEpisodes,
		UpgradePauseHours:      rules.UpgradePauseHours,
	}
	if rules.PreferredProtocol != "" {
		protocol := apigen.DownloadProtocol(rules.PreferredProtocol)
		out.PreferredProtocol = &protocol
	}
	pack := apigen.PackForEpisodeRule(rules.PackForEpisode)
	out.PackForEpisode = &pack
	for _, limit := range rules.SizeLimits {
		size := apigen.SizeLimit{Quality: string(limit.Quality), MinPerMinute: limit.MinPerMinute, MaxPerMinute: limit.MaxPerMinute}
		if limit.PreferredPerMinute > 0 {
			size.PreferredPerMinute = &limit.PreferredPerMinute
		}
		out.SizeLimits = append(out.SizeLimits, size)
	}

	return out
}
