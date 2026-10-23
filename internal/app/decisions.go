package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
)

// DecisionStore is the port to what the engine concluded of each unit.
type DecisionStore interface {
	// SaveUnitDecision keeps the last search of a unit, replacing the
	// previous one.
	SaveUnitDecision(ctx context.Context, decision core.UnitDecision) error
	// UnitDecision returns core.ErrDecisionNotFound for a unit never
	// looked for.
	UnitDecision(ctx context.Context, mediaID, unitID int64) (core.UnitDecision, error)
	// QueuedJobAt returns when the queued job of a kind and key runs.
	QueuedJobAt(ctx context.Context, kind, key string) (time.Time, bool, error)
	// UnitSearches returns what the active search remembers of the units
	// of a media: how many times each was looked for and when it may be
	// looked for again (EF-10).
	UnitSearches(ctx context.Context, mediaID int64) (map[int64]core.UnitSearch, error)
}

// Decisions remembers what the engine concluded in every automatic search
// and answers "why is it not here?". It stands in front of the releases the
// automatic searches use: a search made by hand is a conversation of its
// own and is not remembered.
type Decisions struct {
	FoundReleases
	store  DecisionStore
	media  MediaReader
	now    func() time.Time
	logger *slog.Logger
}

// NewDecisions wires the use case around the releases it records the
// searches of.
func NewDecisions(inner FoundReleases, store DecisionStore, media MediaReader, now func() time.Time, logger *slog.Logger) *Decisions {
	return &Decisions{FoundReleases: inner, store: store, media: media, now: now, logger: logger}
}

// Search searches through the releases it stands for and remembers the
// conclusion for the unit searched.
func (d *Decisions) Search(ctx context.Context, request ReleaseSearchRequest) (ReleaseSearch, error) {
	search, err := d.FoundReleases.Search(ctx, request)
	if err != nil {
		return search, err
	}

	decision := Conclude(search)
	decision.MediaID, decision.UnitID, decision.SearchedAt = request.MediaID, request.UnitID, d.now().UTC()
	// A search that cannot be remembered is still a search.
	if err := d.store.SaveUnitDecision(context.WithoutCancel(ctx), decision); err != nil {
		d.logger.WarnContext(ctx, "decision not recorded", "media_id", request.MediaID, "unit_id", request.UnitID, "error", err)
	}

	return search, nil
}

// Conclude says how a search ended: a release accepted, the closest one
// when all were refused, or nothing found. The releases of a search come
// the one to prefer first.
func Conclude(search ReleaseSearch) core.UnitDecision {
	decision := core.UnitDecision{Releases: len(search.Releases)}
	if len(search.Releases) == 0 {
		decision.Outcome = core.OutcomeNothingFound

		return decision
	}

	closest := &search.Releases[0]
	for i := range search.Releases {
		if search.Releases[i].Decision.Distance() < closest.Decision.Distance() {
			closest = &search.Releases[i]
		}
	}
	decision.Outcome = core.OutcomeRejected
	if closest.Decision.Accepted {
		decision.Outcome = core.OutcomeAccepted
	}
	decision.Candidate = &core.Candidate{ReleaseName: closest.Release.Name, Indexer: closest.Indexer, Decision: closest.Decision}

	return decision
}

// Why is the answer to "why is this film or episode not here?" (EA-04).
type Why struct {
	MediaID int64
	UnitID  int64
	// Monitored tells whether the unit and its media are looked for.
	Monitored bool
	// Status says whether the unit is downloaded, missing or not out yet.
	Status core.UnitStatus
	// Decision is the last search; nil when none ran.
	Decision *core.UnitDecision
	// FromSeason tells that the decision is the one of the whole season
	// the episode was looked for with.
	FromSeason bool
	// NextAttempt is when the unit is looked for next: the earlier of the
	// moment the active search allows and the one a queued search runs;
	// zero when neither is known.
	NextAttempt time.Time
	// Attempts counts the searches that found nothing to take.
	Attempts int
}

// Why returns what is known of why a unit of a media is as it is: its
// state, the last conclusion of the engine and the next attempt if one is
// queued. It returns core.ErrMediaNotFound or core.ErrUnitNotFound.
func (d *Decisions) Why(ctx context.Context, mediaID, unitID int64) (Why, error) {
	media, err := d.media.Media(ctx, mediaID)
	if err != nil {
		return Why{}, fmt.Errorf("why media %d: %w", mediaID, err)
	}
	var unit *core.Unit
	for i := range media.Units {
		if media.Units[i].ID == unitID {
			unit = &media.Units[i]
		}
	}
	if unit == nil {
		return Why{}, fmt.Errorf("why unit %d: %w", unitID, core.ErrUnitNotFound)
	}

	why := Why{MediaID: mediaID, UnitID: unitID, Monitored: media.Monitored && unit.Monitored, Status: unit.Status}

	decision, err := d.store.UnitDecision(ctx, mediaID, unitID)
	if errors.Is(err, core.ErrDecisionNotFound) && unit.Kind == core.UnitKindEpisode {
		// An episode may have been looked for with its whole season.
		for _, season := range media.Units {
			if season.Kind == core.UnitKindSeason && season.SeasonNumber == unit.SeasonNumber {
				decision, err = d.store.UnitDecision(ctx, mediaID, season.ID)
				why.FromSeason = err == nil
			}
		}
	}
	switch {
	case err == nil:
		why.Decision = &decision
	case errors.Is(err, core.ErrDecisionNotFound):
	default:
		return Why{}, fmt.Errorf("why unit %d: %w", unitID, err)
	}

	at, queued, err := d.store.QueuedJobAt(ctx, JobSearchMedia, strconv.FormatInt(mediaID, 10))
	if err != nil {
		return Why{}, fmt.Errorf("why unit %d: %w", unitID, err)
	}
	if queued {
		why.NextAttempt = at
	}
	searches, err := d.store.UnitSearches(ctx, mediaID)
	if err != nil {
		return Why{}, fmt.Errorf("why unit %d: %w", unitID, err)
	}
	if search, known := searches[unitID]; known {
		why.Attempts = search.Attempts
		if why.NextAttempt.IsZero() || search.NextAt.Before(why.NextAttempt) {
			why.NextAttempt = search.NextAt
		}
	}

	return why, nil
}
