package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
	"github.com/Tsuky44/sorraa/internal/store/sqlcgen"
)

// candidateJSON is how the closest release of a search is kept: only what
// the engine concluded, so that a change of the domain types does not
// invalidate what is stored.
type candidateJSON struct {
	ReleaseName  string `json:"releaseName"`
	Indexer      string `json:"indexer"`
	Accepted     bool   `json:"accepted"`
	Upgrade      bool   `json:"upgrade,omitempty"`
	Quality      string `json:"quality,omitempty"`
	QualityRank  int    `json:"qualityRank,omitempty"`
	QualityCount int    `json:"qualityCount,omitempty"`
	Language     string `json:"language,omitempty"`
	FormatScore  int    `json:"formatScore,omitempty"`
	// FileFormatScore is kept when it differs from FormatScore (ADR 0060).
	FileFormatScore *int            `json:"fileFormatScore,omitempty"`
	Revision        int             `json:"revision,omitempty"`
	Formats         []formatJSON    `json:"formats,omitempty"`
	Rejections      []rejectionJSON `json:"rejections,omitempty"`
}

type formatJSON struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Score int    `json:"score"`
}

type rejectionJSON struct {
	Reason  string `json:"reason"`
	Quality string `json:"quality,omitempty"`
	Cutoff  string `json:"cutoff,omitempty"`
	Score   int    `json:"score,omitempty"`
	Minimum int    `json:"minimum,omitempty"`
}

// SaveUnitDecision keeps what the engine concluded of a unit, replacing the
// previous search of it. A decision about a media that is gone is dropped.
func (s *Store) SaveUnitDecision(ctx context.Context, decision core.UnitDecision) error {
	candidate := ""
	if decision.Candidate != nil {
		encoded, err := json.Marshal(toCandidateJSON(*decision.Candidate))
		if err != nil {
			return fmt.Errorf("encode the candidate of media %d: %w", decision.MediaID, err)
		}
		candidate = string(encoded)
	}

	return s.inTx(ctx, func(tx *sql.Tx) error {
		err := sqlcgen.New(tx).UpsertUnitDecision(ctx, sqlcgen.UpsertUnitDecisionParams{
			MediaID:    decision.MediaID,
			UnitID:     decision.UnitID,
			SearchedAt: decision.SearchedAt.Unix(),
			Outcome:    string(decision.Outcome),
			Releases:   int64(decision.Releases),
			Candidate:  candidate,
		})
		if isForeignKeyViolation(err) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("upsert decision of unit %d: %w", decision.UnitID, err)
		}

		return nil
	})
}

// UnitDecision returns the last search of a unit, or core.ErrDecisionNotFound
// when it was never looked for.
func (s *Store) UnitDecision(ctx context.Context, mediaID, unitID int64) (core.UnitDecision, error) {
	row, err := s.reader().GetUnitDecision(ctx, sqlcgen.GetUnitDecisionParams{MediaID: mediaID, UnitID: unitID})
	if errors.Is(err, sql.ErrNoRows) {
		return core.UnitDecision{}, core.ErrDecisionNotFound
	}
	if err != nil {
		return core.UnitDecision{}, fmt.Errorf("select decision of unit %d: %w", unitID, err)
	}

	decision := core.UnitDecision{
		MediaID:    row.MediaID,
		UnitID:     row.UnitID,
		SearchedAt: time.Unix(row.SearchedAt, 0).UTC(),
		Outcome:    core.DecisionOutcome(row.Outcome),
		Releases:   int(row.Releases),
	}
	if row.Candidate != "" {
		var stored candidateJSON
		if err := json.Unmarshal([]byte(row.Candidate), &stored); err != nil {
			return core.UnitDecision{}, fmt.Errorf("decode the candidate of unit %d: %w", unitID, err)
		}
		candidate := fromCandidateJSON(stored)
		decision.Candidate = &candidate
	}

	return decision, nil
}

// QueuedJobAt returns when the queued job of a kind and key runs, and
// whether there is one.
func (s *Store) QueuedJobAt(ctx context.Context, kind, key string) (time.Time, bool, error) {
	row, err := s.reader().GetQueuedJob(ctx, sqlcgen.GetQueuedJobParams{Kind: kind, Key: key})
	if errors.Is(err, sql.ErrNoRows) {
		return time.Time{}, false, nil
	}
	if err != nil {
		return time.Time{}, false, fmt.Errorf("select job %s %q: %w", kind, key, err)
	}

	return time.Unix(row.RunAt, 0).UTC(), true, nil
}

func toCandidateJSON(candidate core.Candidate) candidateJSON {
	decision := candidate.Decision
	out := candidateJSON{
		ReleaseName:  candidate.ReleaseName,
		Indexer:      candidate.Indexer,
		Accepted:     decision.Accepted,
		Upgrade:      decision.Upgrade,
		Quality:      string(decision.Quality),
		QualityRank:  decision.QualityRank,
		QualityCount: decision.QualityCount,
		Language:     string(decision.Language),
		FormatScore:  decision.FormatScore,
		Revision:     decision.Revision,
	}
	if decision.FileFormatScore != decision.FormatScore {
		out.FileFormatScore = &decision.FileFormatScore
	}
	for _, format := range decision.Formats {
		out.Formats = append(out.Formats, formatJSON{ID: format.ID, Name: format.Name, Score: format.Score})
	}
	for _, rejection := range decision.Rejections {
		out.Rejections = append(out.Rejections, rejectionJSON{
			Reason: string(rejection.Reason), Quality: string(rejection.Quality), Cutoff: string(rejection.Cutoff),
			Score: rejection.Score, Minimum: rejection.Minimum,
		})
	}

	return out
}

// fileScore is the score of a release as a file (ADR 0060): the one kept
// when it differs from its score, else its score, as for every decision
// kept before the two were told apart.
func fileScore(score int, kept *int) int {
	if kept != nil {
		return *kept
	}

	return score
}

func fromCandidateJSON(stored candidateJSON) core.Candidate {
	decision := core.Decision{
		Accepted:     stored.Accepted,
		Upgrade:      stored.Upgrade,
		Quality:      core.Quality(stored.Quality),
		QualityRank:  stored.QualityRank,
		QualityCount: stored.QualityCount,
		Language:     core.LanguageMatch(stored.Language),
		FormatScore:  stored.FormatScore,
		Revision:     stored.Revision,
	}
	decision.FileFormatScore = fileScore(stored.FormatScore, stored.FileFormatScore)
	for _, format := range stored.Formats {
		decision.Formats = append(decision.Formats, core.FormatMatch{ID: format.ID, Name: format.Name, Score: format.Score})
	}
	for _, rejection := range stored.Rejections {
		decision.Rejections = append(decision.Rejections, core.Rejection{
			Reason: core.RejectionReason(rejection.Reason), Quality: core.Quality(rejection.Quality),
			Cutoff: core.Quality(rejection.Cutoff), Score: rejection.Score, Minimum: rejection.Minimum,
		})
	}

	return core.Candidate{ReleaseName: stored.ReleaseName, Indexer: stored.Indexer, Decision: decision}
}
