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
	Simulate(ctx context.Context, request app.SimulationRequest) ([]app.SimulatedDecisions, error)
	Search(ctx context.Context, request app.ReleaseSearchRequest) (app.ReleaseSearch, error)
}

func (s *server) SearchReleases(ctx context.Context, request apigen.SearchReleasesRequestObject) (apigen.SearchReleasesResponseObject, error) {
	asked := app.ReleaseSearchRequest{MediaID: request.MediaId}
	if request.Body != nil && request.Body.UnitId != nil {
		asked.UnitID = *request.Body.UnitId
	}
	if request.Body != nil && request.Body.VersionId != nil {
		asked.VersionID = *request.Body.VersionId
	}

	search, err := s.Releases.Search(ctx, asked)
	if err != nil {
		return nil, err
	}

	response := apigen.SearchReleases200JSONResponse{
		Query:    toReleaseQuery(search.Query),
		Indexers: make([]apigen.IndexerAnswer, 0, len(search.Indexers)),
		Releases: make([]apigen.FoundRelease, 0, len(search.Releases)),
	}
	for _, answer := range search.Indexers {
		out := apigen.IndexerAnswer{Id: answer.Indexer.ID, Name: answer.Indexer.Name, Releases: len(answer.Releases)}
		if answer.Failure != "" {
			failure := apigen.IndexerFailure(answer.Failure)
			out.Failure, out.Detail = &failure, optional(answer.Detail)
		}
		if !answer.RetryAt.IsZero() {
			out.RetryAt = &answer.RetryAt
		}
		response.Indexers = append(response.Indexers, out)
	}
	for _, found := range search.Releases {
		response.Releases = append(response.Releases, toFoundRelease(found))
	}

	return response, nil
}

// toFoundRelease leaves out where the release is downloaded from: that
// address often holds the key of the indexer.
func toFoundRelease(found app.FoundRelease) apigen.FoundRelease {
	release := found.Release
	out := apigen.FoundRelease{
		Id:        found.ID,
		IndexerId: release.IndexerID,
		Indexer:   found.Indexer,
		Protocol:  apigen.DownloadProtocol(release.Protocol),
		Name:      release.Name,
		Size:      release.Size,
		InfoUrl:   optional(release.InfoURL),
		Release:   toReleaseInfo(found.Info),
		Decision:  toDecision(found.Decision),
	}
	if !release.PublishedAt.IsZero() {
		out.PublishedAt = &release.PublishedAt
	}
	if release.Protocol == core.DownloadTorrent {
		out.Seeders, out.Leechers = &release.Seeders, &release.Leechers
	}

	return out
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
		if request.Body.HeldSubtitleLanguages != nil {
			held.SubtitleLanguages = *request.Body.HeldSubtitleLanguages
		}
		if request.Body.HeldFormatScore != nil {
			held.FormatScore = *request.Body.HeldFormatScore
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
		Title:             release.Title,
		Seasons:           release.Seasons,
		Episodes:          release.Episodes,
		Quality:           string(release.Quality()),
		Remux:             release.Remux,
		Light:             release.Light,
		Hdr:               release.HDR,
		Languages:         release.Languages,
		SubtitleLanguages: release.SubtitleLanguages,
		Proper:            release.Proper,
		Repack:            release.Repack,
		Revision:          release.Revision,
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
	if len(release.UnknownWords) > 0 {
		out.UnknownWords = &release.UnknownWords
	}
	out.StreamingService = optional(release.StreamingService)
	if len(release.Flags) > 0 {
		flags := make([]apigen.IndexerFlag, 0, len(release.Flags))
		for _, flag := range release.Flags {
			flags = append(flags, apigen.IndexerFlag(flag))
		}
		out.Flags = &flags
	}
	out.FrenchVariant = optional(release.FrenchVariant)
	if release.BitDepth != 0 {
		out.BitDepth = &release.BitDepth
	}

	return out
}

func toDecision(decision core.Decision) apigen.Decision {
	out := apigen.Decision{
		Accepted:     decision.Accepted,
		Upgrade:      decision.Upgrade,
		Quality:      string(decision.Quality),
		QualityCount: decision.QualityCount,
		Revision:     decision.Revision,
		Formats:      make([]apigen.FormatMatch, 0, len(decision.Formats)),
		FormatScore:  decision.FormatScore,
		Rejections:   make([]apigen.Rejection, 0, len(decision.Rejections)),
	}
	for _, format := range decision.Formats {
		match := apigen.FormatMatch{Id: format.ID, Name: format.Name, Score: format.Score, Ladder: optional(format.Ladder)}
		if format.Forbidden {
			match.Forbidden = &format.Forbidden
		}
		out.Formats = append(out.Formats, match)
	}
	if decision.QualityRank != 0 {
		out.QualityRank = &decision.QualityRank
	}
	if decision.FileFormatScore != decision.FormatScore {
		out.FileFormatScore = &decision.FileFormatScore
	}
	if decision.Language != "" {
		language := apigen.LanguageMatch(decision.Language)
		out.Language = &language
		out.Multilingual = &decision.Multilingual
	}
	withRanking(&out, decision)
	for _, rejection := range decision.Rejections {
		out.Rejections = append(out.Rejections, rejectionOut(rejection))
	}

	if len(decision.Episodes) > 0 {
		episodes := make([]apigen.EpisodeVerdict, 0, len(decision.Episodes))
		for _, verdict := range decision.Episodes {
			entry := apigen.EpisodeVerdict{Episode: verdict.Episode, Change: apigen.EpisodeVerdictChange(verdict.Change), HeldQuality: string(verdict.Held)}
			if verdict.Reason != "" {
				reason := apigen.RejectionReason(verdict.Reason)
				entry.Reason = &reason
			}
			episodes = append(episodes, entry)
		}
		out.Episodes = &episodes
	}
	if len(decision.MissingEpisodes) > 0 {
		out.MissingEpisodes = &decision.MissingEpisodes
	}

	return out
}

// rejectionOut is a reason not to take a release, with the values that
// reason names.
func rejectionOut(rejection core.Rejection) apigen.Rejection {
	reason := apigen.Rejection{
		Reason:  apigen.RejectionReason(rejection.Reason),
		Quality: optional(string(rejection.Quality)),
		Cutoff:  optional(string(rejection.Cutoff)),
	}
	switch rejection.Reason {
	case core.RejectFormatForbidden:
		reason.Format = optional(rejection.Format)
	case core.RejectFormatScoreTooLow, core.RejectPackNotEnoughUpgrades,
		core.RejectFormatScoreCutoffReached, core.RejectFormatScoreGainTooLow:
		reason.Score, reason.Minimum = &rejection.Score, &rejection.Minimum
	case core.RejectSizeTooSmall, core.RejectSizeTooLarge, core.RejectUndersizedForQuality, core.RejectSeedersTooLow:
		reason.Actual, reason.Limit = &rejection.Actual, &rejection.Limit
	case core.RejectUpgradePaused:
		pause := apigen.UpgradePauseReason(rejection.Pause)
		reason.Until, reason.Pause = &rejection.Until, &pause
	}

	return reason
}

// withRanking adds what ranks a release within its quality (ADR 0034); what
// is not known is left out.
func withRanking(out *apigen.Decision, decision core.Decision) {
	if decision.AfterEpisodes {
		out.AfterEpisodes = &decision.AfterEpisodes
	}
	if decision.Health != core.HealthUnknown {
		health := apigen.SeedHealth(decision.Health)
		out.Health = &health
	}
	if decision.SizeFit != core.SizeUnknown {
		fit := apigen.SizeFit(decision.SizeFit)
		out.SizeFit, out.PerMinute, out.IdealPerMinute = &fit, &decision.PerMinute, &decision.IdealPerMinute
	}
	if decision.IndexerPriority != 0 {
		out.IndexerPriority = &decision.IndexerPriority
	}
	if decision.Protocol != "" {
		protocol := apigen.DownloadProtocol(decision.Protocol)
		out.Protocol, out.ProtocolPreferred = &protocol, &decision.ProtocolPreferred
	}
}

// optional returns nil for an empty text: the field is left out.
// optionalID is an identifier that may be unknown, which is 0.
func optionalID(id int64) *int64 {
	if id == 0 {
		return nil
	}

	return &id
}

func optional(text string) *string {
	if text == "" {
		return nil
	}

	return &text
}

func toReleaseQuery(query core.ReleaseQuery) apigen.ReleaseQuery {
	out := apigen.ReleaseQuery{Text: query.Text, Season: query.Season, Episode: query.Episode}
	out.ImdbId = optional(query.IMDBID)
	out.TmdbId, out.TvdbId = optionalID(query.TMDBID), optionalID(query.TVDBID)
	if len(query.OtherTexts) > 0 {
		out.OtherTexts = &query.OtherTexts
	}

	return out
}
