package api

import (
	"context"
	"fmt"
	"slices"
	"strconv"

	"github.com/Tsuky44/sorraa/internal/api/apigen"
	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
)

// Cleanups is the port to the cleanup rule use cases.
type Cleanups interface {
	List(ctx context.Context) ([]core.CleanupRule, error)
	Add(ctx context.Context, settings app.CleanupRuleSettings) (core.CleanupRule, error)
	Replace(ctx context.Context, id int64, settings app.CleanupRuleSettings) (core.CleanupRule, error)
	Remove(ctx context.Context, id int64) error
	Preview(ctx context.Context, id int64) (core.CleanupPlan, error)
	RunNow(ctx context.Context, id int64) (core.CleanupRun, error)
	Runs(ctx context.Context, ruleID, beforeID int64) ([]core.CleanupRun, int64, error)
}

func (s *server) ListCleanupRules(ctx context.Context, _ apigen.ListCleanupRulesRequestObject) (apigen.ListCleanupRulesResponseObject, error) {
	rules, err := s.Cleanups.List(ctx)
	if err != nil {
		return nil, err
	}

	response := apigen.ListCleanupRules200JSONResponse{Items: make([]apigen.CleanupRule, 0, len(rules))}
	for _, rule := range rules {
		response.Items = append(response.Items, toCleanupRule(rule))
	}

	return response, nil
}

func (s *server) AddCleanupRule(ctx context.Context, request apigen.AddCleanupRuleRequestObject) (apigen.AddCleanupRuleResponseObject, error) {
	if request.Body == nil {
		return nil, fmt.Errorf("%w: no body", core.ErrInvalid)
	}

	rule, err := s.Cleanups.Add(ctx, toCleanupRuleSettings(*request.Body))
	if err != nil {
		return nil, err
	}
	location := BasePath + "/cleanup-rules/" + strconv.FormatInt(rule.ID, 10)

	return apigen.AddCleanupRule201JSONResponse{
		Body:    toCleanupRule(rule),
		Headers: apigen.AddCleanupRule201ResponseHeaders{Location: &location},
	}, nil
}

func (s *server) ReplaceCleanupRule(ctx context.Context, request apigen.ReplaceCleanupRuleRequestObject) (apigen.ReplaceCleanupRuleResponseObject, error) {
	if request.Body == nil {
		return nil, fmt.Errorf("%w: no body", core.ErrInvalid)
	}

	rule, err := s.Cleanups.Replace(ctx, request.CleanupRuleId, toCleanupRuleSettings(*request.Body))
	if err != nil {
		return nil, err
	}

	return apigen.ReplaceCleanupRule200JSONResponse(toCleanupRule(rule)), nil
}

func (s *server) RemoveCleanupRule(ctx context.Context, request apigen.RemoveCleanupRuleRequestObject) (apigen.RemoveCleanupRuleResponseObject, error) {
	if err := s.Cleanups.Remove(ctx, request.CleanupRuleId); err != nil {
		return nil, err
	}

	return apigen.RemoveCleanupRule204Response{}, nil
}

func (s *server) PreviewCleanupRule(ctx context.Context, request apigen.PreviewCleanupRuleRequestObject) (apigen.PreviewCleanupRuleResponseObject, error) {
	plan, err := s.Cleanups.Preview(ctx, request.CleanupRuleId)
	if err != nil {
		return nil, err
	}

	return apigen.PreviewCleanupRule200JSONResponse(toCleanupPlan(plan)), nil
}

func (s *server) RunCleanupRule(ctx context.Context, request apigen.RunCleanupRuleRequestObject) (apigen.RunCleanupRuleResponseObject, error) {
	run, err := s.Cleanups.RunNow(ctx, request.CleanupRuleId)
	if err != nil {
		return nil, err
	}

	return apigen.RunCleanupRule200JSONResponse(toCleanupRun(run)), nil
}

func (s *server) ListCleanupRuns(ctx context.Context, request apigen.ListCleanupRunsRequestObject) (apigen.ListCleanupRunsResponseObject, error) {
	beforeID, err := decodeCursor(request.Params.Cursor)
	if err != nil {
		return nil, err
	}
	runs, next, err := s.Cleanups.Runs(ctx, request.CleanupRuleId, beforeID)
	if err != nil {
		return nil, err
	}

	response := apigen.ListCleanupRuns200JSONResponse{Items: make([]apigen.CleanupRun, 0, len(runs))}
	for _, run := range runs {
		response.Items = append(response.Items, toCleanupRun(run))
	}
	if next != 0 {
		cursor := encodeCursor(next)
		response.NextCursor = &cursor
	}

	return response, nil
}

func toCleanupRuleSettings(draft apigen.CleanupRuleDraft) app.CleanupRuleSettings {
	settings := app.CleanupRuleSettings{
		Name:             draft.Name,
		DownloadClientID: draft.DownloadClientId,
		Enabled:          draft.Enabled == nil || *draft.Enabled,
		DryRun:           draft.DryRun == nil || *draft.DryRun,
		IntervalMinutes:  draft.IntervalMinutes,
		FreeBelowGB:      draft.FreeBelowGB,
		FreeTargetGB:     draft.FreeTargetGB,
	}
	if draft.MinAgeHours != nil {
		settings.MinAgeHours = *draft.MinAgeHours
	}
	if draft.MinInactiveHours != nil {
		settings.MinInactiveHours = *draft.MinInactiveHours
	}
	if draft.CrossSeedTag != nil {
		settings.CrossSeedTag = *draft.CrossSeedTag
	}
	if draft.Categories != nil {
		settings.Categories = *draft.Categories
	}
	if draft.KeepTags != nil {
		settings.KeepTags = *draft.KeepTags
	}

	return settings
}

func toCleanupRule(rule core.CleanupRule) apigen.CleanupRule {
	out := apigen.CleanupRule{
		Id:               rule.ID,
		Name:             rule.Name,
		DownloadClientId: rule.DownloadClientID,
		Enabled:          rule.Enabled,
		DryRun:           rule.DryRun,
		IntervalMinutes:  rule.IntervalMinutes,
		FreeBelowGB:      rule.FreeBelowGB,
		FreeTargetGB:     rule.FreeTargetGB,
		MinAgeHours:      rule.MinAgeHours,
		MinInactiveHours: rule.MinInactiveHours,
		CrossSeedTag:     rule.CrossSeedTag,
		Categories:       append([]string{}, rule.Categories...),
		KeepTags:         append([]string{}, rule.KeepTags...),
	}
	if !rule.LastRunAt.IsZero() {
		lastRunAt := rule.LastRunAt
		out.LastRunAt = &lastRunAt
	}

	return out
}

func toCleanupPlan(plan core.CleanupPlan) apigen.CleanupPlan {
	out := apigen.CleanupPlan{
		FreeBytes:   plan.FreeBytes,
		BelowBytes:  plan.BelowBytes,
		TargetBytes: plan.TargetBytes,
		Triggered:   plan.Triggered,
		FreedBytes:  plan.Freed,
		Reached:     plan.Reached,
		Items:       make([]apigen.CleanupItem, 0, len(plan.Items)),
		Skipped:     make([]apigen.CleanupSkipCount, 0, len(plan.Skipped)),
	}
	for _, item := range plan.Items {
		out.Items = append(out.Items, apigen.CleanupItem{Name: item.Base.Name, Size: item.Freed, Hashes: item.Hashes(), CrossSeeds: len(item.CrossSeeds)})
	}
	for reason, count := range plan.Skipped {
		out.Skipped = append(out.Skipped, apigen.CleanupSkipCount{Reason: apigen.CleanupSkipReason(reason), Count: count})
	}
	slices.SortFunc(out.Skipped, func(a, b apigen.CleanupSkipCount) int { return b.Count - a.Count })

	return out
}

func toCleanupRun(run core.CleanupRun) apigen.CleanupRun {
	out := apigen.CleanupRun{
		Id:          run.ID,
		RuleId:      run.RuleID,
		RanAt:       run.RanAt,
		DryRun:      run.DryRun,
		Triggered:   run.Triggered,
		FreeBytes:   run.FreeBytes,
		TargetBytes: run.TargetBytes,
		FreedBytes:  run.FreedBytes,
		Reached:     run.Reached,
		Items:       make([]apigen.CleanupItem, 0, len(run.Items)),
	}
	for _, item := range run.Items {
		out.Items = append(out.Items, apigen.CleanupItem{Name: item.Name, Size: item.Size, Hashes: item.Hashes, CrossSeeds: item.CrossSeeds})
	}
	if run.Error != "" {
		message := run.Error
		out.Error = &message
	}

	return out
}
