package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
	"github.com/Tsuky44/sorraa/internal/store/sqlcgen"
)

// rulesDocument is how the release rules of a profile are kept.
type rulesDocument struct {
	SizeLimits             []sizeLimitDocument `json:"size_limits"`
	MinSeeders             int                 `json:"min_seeders"`
	RejectUndersized       bool                `json:"reject_undersized"`
	PackUpgradeMinEpisodes int                 `json:"pack_upgrade_min_episodes"`
	UpgradePauseHours      int                 `json:"upgrade_pause_hours"`
}

type sizeLimitDocument struct {
	Quality string  `json:"quality"`
	Min     float64 `json:"min_per_minute"`
	Max     float64 `json:"max_per_minute"`
}

func encodeRules(rules core.ReleaseRules) (string, error) {
	document := rulesDocument{
		SizeLimits: make([]sizeLimitDocument, 0, len(rules.SizeLimits)),
		MinSeeders: rules.MinSeeders, RejectUndersized: rules.RejectUndersized,
		PackUpgradeMinEpisodes: rules.PackUpgradeMinEpisodes, UpgradePauseHours: rules.UpgradePauseHours,
	}
	for _, limit := range rules.SizeLimits {
		document.SizeLimits = append(document.SizeLimits, sizeLimitDocument{Quality: string(limit.Quality), Min: limit.MinPerMinute, Max: limit.MaxPerMinute})
	}
	encoded, err := json.Marshal(document)
	if err != nil {
		return "", fmt.Errorf("encode release rules: %w", err)
	}

	return string(encoded), nil
}

func decodeRules(encoded string) (core.ReleaseRules, error) {
	var document rulesDocument
	if err := json.Unmarshal([]byte(encoded), &document); err != nil {
		return core.ReleaseRules{}, fmt.Errorf("decode release rules: %w", err)
	}
	rules := core.ReleaseRules{
		SizeLimits: make([]core.SizeLimit, 0, len(document.SizeLimits)),
		MinSeeders: document.MinSeeders, RejectUndersized: document.RejectUndersized,
		PackUpgradeMinEpisodes: document.PackUpgradeMinEpisodes, UpgradePauseHours: document.UpgradePauseHours,
	}
	for _, limit := range document.SizeLimits {
		rules.SizeLimits = append(rules.SizeLimits, core.SizeLimit{Quality: core.Quality(limit.Quality), MinPerMinute: limit.Min, MaxPerMinute: limit.Max})
	}

	return rules, nil
}

// PauseUpgrade makes a unit rest after an upgrade went wrong; a pause the
// unit was under is replaced.
func (s *Store) PauseUpgrade(ctx context.Context, pause core.UpgradePause) error {
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		return sqlcgen.New(tx).UpsertUpgradePause(ctx, sqlcgen.UpsertUpgradePauseParams{
			MediaID: pause.MediaID, UnitID: pause.UnitID, VersionID: pause.VersionID,
			Reason: string(pause.Reason), PausedAt: pause.PausedAt.Unix(),
		})
	})
	if isForeignKeyViolation(err) {
		return core.ErrMediaNotFound
	}
	if err != nil {
		return fmt.Errorf("pause the upgrade of unit %d: %w", pause.UnitID, err)
	}

	return nil
}

// UpgradePauses returns the pauses of the units of a media.
func (s *Store) UpgradePauses(ctx context.Context, mediaID int64) ([]core.UpgradePause, error) {
	rows, err := s.reader().ListUpgradePauses(ctx, mediaID)
	if err != nil {
		return nil, fmt.Errorf("select upgrade pauses of media %d: %w", mediaID, err)
	}
	pauses := make([]core.UpgradePause, 0, len(rows))
	for _, row := range rows {
		pauses = append(pauses, core.UpgradePause{
			MediaID: row.MediaID, UnitID: row.UnitID, VersionID: row.VersionID,
			Reason: core.UpgradePauseReason(row.Reason), PausedAt: time.Unix(row.PausedAt, 0).UTC(),
		})
	}

	return pauses, nil
}
