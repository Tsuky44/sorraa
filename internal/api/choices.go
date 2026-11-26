package api

import (
	"context"
	"fmt"

	"github.com/Tsuky44/sorraa/internal/api/apigen"
	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
)

// Why a release was taken, and acting on many grabs, events and blocked
// releases (ADR 0039).

func (s *server) ForgetGrab(ctx context.Context, request apigen.ForgetGrabRequestObject) (apigen.ForgetGrabResponseObject, error) {
	if err := s.Grabs.Forget(ctx, request.GrabId); err != nil {
		return nil, err
	}

	return apigen.ForgetGrab204Response{}, nil
}

func (s *server) ActOnGrabs(ctx context.Context, request apigen.ActOnGrabsRequestObject) (apigen.ActOnGrabsResponseObject, error) {
	if request.Body == nil {
		return nil, fmt.Errorf("%w: a batch names its action and its grabs", core.ErrInvalid)
	}
	outcomes, err := s.Grabs.Act(ctx, app.GrabAction{
		Kind: app.GrabActionKind(request.Body.Action),
		IDs:  request.Body.GrabIds,
		GiveUp: app.GiveUpOptions{
			Blocklist: orTrue(request.Body.Blocklist), SearchAgain: orTrue(request.Body.SearchAgain),
		},
	})
	if err != nil {
		return nil, err
	}

	report := apigen.ActOnGrabs200JSONResponse{Results: make([]apigen.GrabActionResult, 0, len(outcomes))}
	for _, outcome := range outcomes {
		result := apigen.GrabActionResult{GrabId: outcome.GrabID, Done: outcome.Err == nil}
		if outcome.Err != nil {
			problem := problemFor(outcome.Err)
			if problem.Code != apigen.InternalError {
				detail := outcome.Err.Error()
				problem.Detail = &detail
			} else {
				s.logger.WarnContext(ctx, "grab action failed", "grab_id", outcome.GrabID, "action", string(request.Body.Action), "error", outcome.Err)
			}
			result.Problem = &problem
		}
		report.Results = append(report.Results, result)
	}

	return report, nil
}

func (s *server) DeleteEvent(ctx context.Context, request apigen.DeleteEventRequestObject) (apigen.DeleteEventResponseObject, error) {
	deleted, err := s.History.Delete(ctx, []int64{request.EventId})
	if err != nil {
		return nil, err
	}
	if deleted == 0 {
		return nil, fmt.Errorf("delete event %d: %w", request.EventId, core.ErrEventNotFound)
	}

	return apigen.DeleteEvent204Response{}, nil
}

func (s *server) DeleteEvents(ctx context.Context, request apigen.DeleteEventsRequestObject) (apigen.DeleteEventsResponseObject, error) {
	if request.Body == nil {
		return nil, fmt.Errorf("%w: name the events to remove", core.ErrInvalid)
	}
	deleted, err := s.History.Delete(ctx, request.Body.Ids)
	if err != nil {
		return nil, err
	}

	return apigen.DeleteEvents200JSONResponse{Deleted: deleted}, nil
}

func (s *server) UnblockReleases(ctx context.Context, request apigen.UnblockReleasesRequestObject) (apigen.UnblockReleasesResponseObject, error) {
	if request.Body == nil {
		return nil, fmt.Errorf("%w: name the releases to take off", core.ErrInvalid)
	}
	deleted, err := s.Blocklist.RemoveMany(ctx, request.Body.Ids)
	if err != nil {
		return nil, err
	}

	return apigen.UnblockReleases200JSONResponse{Deleted: deleted}, nil
}

// orTrue reads an option that holds when it is absent.
func orTrue(value *bool) bool {
	return value == nil || *value
}

func toChoice(choice core.Choice) apigen.GrabChoice {
	out := apigen.GrabChoice{
		Trigger:  apigen.GrabTrigger(choice.Trigger),
		Decision: toDecision(choice.Decision),
		Profile: apigen.ProfileTerms{
			Name: choice.Profile.Name, Cutoff: string(choice.Profile.Cutoff), UpgradesAllowed: choice.Profile.UpgradesAllowed,
			MinFormatScore: choice.Profile.MinFormatScore, MinFormatScoreGain: choice.Profile.MinFormatScoreGain,
		},
		Gains:    toGains(choice.Gains),
		Weighed:  choice.Weighed,
		Accepted: choice.Accepted,
		Others:   make([]apigen.Alternative, 0, len(choice.Others)),
	}
	if choice.Profile.FormatScoreCutoff > 0 {
		out.Profile.FormatScoreCutoff = &choice.Profile.FormatScoreCutoff
	}
	if choice.RetryOf != nil {
		out.RetryOf = &apigen.GrabRef{Id: choice.RetryOf.ID, ReleaseName: choice.RetryOf.ReleaseName}
	}
	if choice.Held != nil {
		held := toHeldFile(*choice.Held)
		out.Held = &held
	}
	for _, other := range choice.Others {
		alternative := apigen.Alternative{
			ReleaseName: other.ReleaseName, Indexer: optional(other.Indexer), Decision: toDecision(other.Decision),
		}
		if other.Size > 0 {
			alternative.Size = &other.Size
		}
		if other.Seeders > 0 {
			alternative.Seeders = &other.Seeders
		}
		if other.Behind != "" {
			behind := apigen.RankCriterion(other.Behind)
			alternative.Behind = &behind
		}
		out.Others = append(out.Others, alternative)
	}

	return out
}

func toHeldFile(held core.HeldFile) apigen.HeldFile {
	out := apigen.HeldFile{
		Quality: string(held.Quality), Revision: max(held.Revision, 1), Languages: held.Languages, FormatScore: held.FormatScore,
	}
	if out.Languages == nil {
		out.Languages = []string{}
	}
	if len(held.SubtitleLanguages) > 0 {
		out.SubtitleLanguages = &held.SubtitleLanguages
	}

	return out
}

func toGains(gains []core.UpgradeGain) []apigen.UpgradeGain {
	out := make([]apigen.UpgradeGain, 0, len(gains))
	for _, gain := range gains {
		out = append(out, apigen.UpgradeGain(gain))
	}

	return out
}

// withEventDetail adds to an event what it keeps of what happened.
func withEventDetail(out *apigen.Event, event core.Event) {
	if event.Choice != nil {
		choice := toChoice(*event.Choice)
		out.Choice = &choice
	}
	if event.Replacement != nil {
		replacement := apigen.Replacement{File: toHeldFile(event.Replacement.File), Gains: toGains(event.Replacement.Gains)}
		if event.Replacement.Replaced != nil {
			replaced := toHeldFile(*event.Replacement.Replaced)
			replacement.Replaced = &replaced
		}
		out.Replacement = &replacement
	}
	if event.Failure != nil {
		out.Failure = &apigen.FailureOutcome{Blocklisted: event.Failure.Blocklisted, SearchedAgain: event.Failure.SearchedAgain}
	}
}
