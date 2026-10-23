package api

import (
	"context"
	"fmt"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/Tsuky44/sorraa/internal/api/apigen"
	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
)

// UnitDecisions is the port to the answer to "why is it not here?".
type UnitDecisions interface {
	Why(ctx context.Context, mediaID, unitID int64) (app.Why, error)
}

// WantedUnits is the port to the lists of what the library is short of.
type WantedUnits interface {
	Missing(ctx context.Context, query app.WantedQuery) (app.WantedPage, error)
	CutoffUnmet(ctx context.Context, query app.WantedQuery) (app.WantedPage, error)
}

// SystemHealth is the port to the health of the installation.
type SystemHealth interface {
	Current(ctx context.Context) (core.Health, error)
	Check(ctx context.Context) (core.Health, error)
}

func (s *server) GetUnitDecision(ctx context.Context, request apigen.GetUnitDecisionRequestObject) (apigen.GetUnitDecisionResponseObject, error) {
	why, err := s.Decisions.Why(ctx, request.MediaId, request.UnitId)
	if err != nil {
		return nil, err
	}

	out := apigen.UnitWhy{
		MediaId:            why.MediaID,
		UnitId:             why.UnitID,
		Monitored:          why.Monitored,
		Status:             apigen.UnitStatus(why.Status),
		DecisionFromSeason: why.FromSeason,
	}
	if why.Decision != nil {
		conclusion := toConclusion(*why.Decision)
		out.Decision = &conclusion
	}
	if why.Attempts > 0 {
		out.Attempts = &why.Attempts
	}
	if !why.NextAttempt.IsZero() {
		out.NextAttempt = &why.NextAttempt
	}

	return apigen.GetUnitDecision200JSONResponse(out), nil
}

func toConclusion(decision core.UnitDecision) apigen.SearchConclusion {
	out := apigen.SearchConclusion{
		SearchedAt: decision.SearchedAt,
		Outcome:    apigen.SearchOutcome(decision.Outcome),
		Releases:   decision.Releases,
	}
	if decision.Candidate != nil {
		out.Candidate = &struct {
			Decision    apigen.Decision `json:"decision"`
			Indexer     *string         `json:"indexer,omitempty"`
			ReleaseName string          `json:"releaseName"`
		}{
			Decision:    toDecision(decision.Candidate.Decision),
			Indexer:     optional(decision.Candidate.Indexer),
			ReleaseName: decision.Candidate.ReleaseName,
		}
	}

	return out
}

func (s *server) ListMissing(ctx context.Context, request apigen.ListMissingRequestObject) (apigen.ListMissingResponseObject, error) {
	query, err := wantedQuery(request.Params.Kind, request.Params.MediaId, request.Params.QualityProfileId,
		request.Params.From, request.Params.To, request.Params.Cursor, request.Params.Limit)
	if err != nil {
		return nil, err
	}
	page, err := s.Wanted.Missing(ctx, query)
	if err != nil {
		return nil, err
	}

	return apigen.ListMissing200JSONResponse(toWantedPage(page)), nil
}

func (s *server) ListCutoffUnmet(ctx context.Context, request apigen.ListCutoffUnmetRequestObject) (apigen.ListCutoffUnmetResponseObject, error) {
	query, err := wantedQuery(request.Params.Kind, request.Params.MediaId, request.Params.QualityProfileId,
		request.Params.From, request.Params.To, request.Params.Cursor, request.Params.Limit)
	if err != nil {
		return nil, err
	}
	page, err := s.Wanted.CutoffUnmet(ctx, query)
	if err != nil {
		return nil, err
	}

	return apigen.ListCutoffUnmet200JSONResponse(toWantedPage(page)), nil
}

// wantedQuery reads the filters the two lists of wanted units share.
func wantedQuery(
	kind *apigen.MediaKind, mediaID, profileID *int64, from, to *openapi_types.Date, cursor *string, limit *int,
) (app.WantedQuery, error) {
	var query app.WantedQuery
	if kind != nil {
		if !core.MediaKind(*kind).Valid() {
			return app.WantedQuery{}, fmt.Errorf("%w: unknown kind %q", core.ErrInvalid, *kind)
		}
		query.Filter.Kind = core.MediaKind(*kind)
	}
	if mediaID != nil {
		query.Filter.MediaID = *mediaID
	}
	if profileID != nil {
		query.Filter.ProfileID = *profileID
	}
	if from != nil {
		query.Filter.From = from.Time
	}
	if to != nil {
		query.Filter.To = to.Time
	}
	if !query.Filter.From.IsZero() && !query.Filter.To.IsZero() && query.Filter.To.Before(query.Filter.From) {
		return app.WantedQuery{}, fmt.Errorf("%w: from comes after to", core.ErrInvalid)
	}
	if cursor != nil {
		query.After = *cursor
	}
	if limit != nil {
		if *limit == 0 {
			return app.WantedQuery{}, fmt.Errorf("%w: limit must be at least 1", core.ErrInvalid)
		}
		query.Limit = *limit
	}

	return query, nil
}

func toWantedPage(page app.WantedPage) apigen.WantedPage {
	out := apigen.WantedPage{Items: make([]apigen.WantedUnit, 0, len(page.Items))}
	for _, unit := range page.Items {
		item := apigen.WantedUnit{
			MediaId:     unit.MediaID,
			MediaTitle:  unit.MediaTitle,
			MediaKind:   apigen.MediaKind(unit.MediaKind),
			UnitId:      unit.UnitID,
			UnitKind:    apigen.UnitKind(unit.UnitKind),
			Title:       optional(unit.Title),
			VersionId:   unit.VersionID,
			VersionName: unit.VersionName,
			HeldQuality: optional(string(unit.Held)),
			Cutoff:      optional(string(unit.Cutoff)),
		}
		if unit.QualityProfileID != 0 {
			item.QualityProfileId = &unit.QualityProfileID
		}
		if unit.UnitKind == core.UnitKindEpisode {
			item.SeasonNumber, item.EpisodeNumber = &unit.SeasonNumber, &unit.EpisodeNumber
		}
		if !unit.ReleaseDate.IsZero() {
			item.ReleaseDate = &openapi_types.Date{Time: unit.ReleaseDate}
		}
		if unit.Cutoff != "" {
			item.UpgradesAllowed = &unit.UpgradesAllowed
		}
		if !unit.LastSearchAt.IsZero() {
			at, outcome := unit.LastSearchAt, apigen.SearchOutcome(unit.LastOutcome)
			item.LastSearchAt, item.LastOutcome = &at, &outcome
		}
		out.Items = append(out.Items, item)
	}
	if page.Next != "" {
		out.NextCursor = &page.Next
	}

	return out
}

func (s *server) GetSystemHealth(ctx context.Context, _ apigen.GetSystemHealthRequestObject) (apigen.GetSystemHealthResponseObject, error) {
	health, err := s.Health.Current(ctx)
	if err != nil {
		return nil, err
	}

	return apigen.GetSystemHealth200JSONResponse(toSystemHealth(health)), nil
}

func (s *server) RunHealthCheck(ctx context.Context, _ apigen.RunHealthCheckRequestObject) (apigen.RunHealthCheckResponseObject, error) {
	health, err := s.Health.Check(ctx)
	if err != nil {
		return nil, err
	}

	return apigen.RunHealthCheck200JSONResponse(toSystemHealth(health)), nil
}

func toSystemHealth(health core.Health) apigen.SystemHealth {
	out := apigen.SystemHealth{
		Status: apigen.SystemHealthStatus(health.Status),
		Issues: make([]apigen.HealthIssue, 0, len(health.Issues)),
	}
	if !health.CheckedAt.IsZero() {
		at := health.CheckedAt.Truncate(time.Second)
		out.CheckedAt = &at
	}
	for _, issue := range health.Issues {
		item := apigen.HealthIssue{
			Code:        apigen.HealthCode(issue.Code),
			Severity:    apigen.HealthSeverity(issue.Severity),
			Detail:      optional(issue.Detail),
			Since:       issue.Since,
			SubjectKind: optional(issue.Subject.Kind),
			SubjectName: optional(issue.Subject.Name),
		}
		if issue.Subject.ID != 0 {
			item.SubjectId = &issue.Subject.ID
		}
		out.Issues = append(out.Issues, item)
	}

	return out
}
