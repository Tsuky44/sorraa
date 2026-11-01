package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
	"github.com/Tsuky44/sorraa/internal/store/sqlcgen"
)

const (
	// maxCleanupRules bounds the list of rules.
	maxCleanupRules = 100
	// keptCleanupRuns is how many runs of a rule are remembered.
	keptCleanupRuns = 30
	// maxUnimportedGrabs bounds the grabs read to protect their torrents.
	maxUnimportedGrabs = 10000
)

// CreateCleanupRule stores a cleanup rule. It returns core.ErrCleanupRuleExists
// for a name another rule has and core.ErrDownloadClientNotFound for a
// download client that does not exist.
func (s *Store) CreateCleanupRule(ctx context.Context, rule core.CleanupRule) (core.CleanupRule, error) {
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		id, err := sqlcgen.New(tx).InsertCleanupRule(ctx, sqlcgen.InsertCleanupRuleParams{
			Name:             rule.Name,
			DownloadClientID: rule.DownloadClientID,
			Enabled:          boolToInt(rule.Enabled),
			DryRun:           boolToInt(rule.DryRun),
			IntervalMinutes:  int64(rule.IntervalMinutes),
			FreeBelowGb:      int64(rule.FreeBelowGB),
			FreeTargetGb:     int64(rule.FreeTargetGB),
			MinAgeHours:      int64(rule.MinAgeHours),
			MinInactiveHours: int64(rule.MinInactiveHours),
			CrossSeedTag:     rule.CrossSeedTag,
			Categories:       strings.Join(rule.Categories, ","),
			KeepTags:         strings.Join(rule.KeepTags, ","),
		})
		switch {
		case isUniqueViolation(err):
			return core.ErrCleanupRuleExists
		case isForeignKeyViolation(err):
			return core.ErrDownloadClientNotFound
		case err != nil:
			return fmt.Errorf("insert cleanup rule: %w", err)
		}
		rule.ID = id

		return nil
	})
	if err != nil {
		return core.CleanupRule{}, err
	}

	return rule, nil
}

// UpdateCleanupRule replaces the settings of a rule, leaving the time of its
// last run.
func (s *Store) UpdateCleanupRule(ctx context.Context, rule core.CleanupRule) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		changed, err := sqlcgen.New(tx).UpdateCleanupRule(ctx, sqlcgen.UpdateCleanupRuleParams{
			Name:             rule.Name,
			DownloadClientID: rule.DownloadClientID,
			Enabled:          boolToInt(rule.Enabled),
			DryRun:           boolToInt(rule.DryRun),
			IntervalMinutes:  int64(rule.IntervalMinutes),
			FreeBelowGb:      int64(rule.FreeBelowGB),
			FreeTargetGb:     int64(rule.FreeTargetGB),
			MinAgeHours:      int64(rule.MinAgeHours),
			MinInactiveHours: int64(rule.MinInactiveHours),
			CrossSeedTag:     rule.CrossSeedTag,
			Categories:       strings.Join(rule.Categories, ","),
			KeepTags:         strings.Join(rule.KeepTags, ","),
			ID:               rule.ID,
		})
		switch {
		case isUniqueViolation(err):
			return core.ErrCleanupRuleExists
		case isForeignKeyViolation(err):
			return core.ErrDownloadClientNotFound
		case err != nil:
			return fmt.Errorf("update cleanup rule %d: %w", rule.ID, err)
		case changed == 0:
			return core.ErrCleanupRuleNotFound
		}

		return nil
	})
}

// CleanupRule returns one rule, or core.ErrCleanupRuleNotFound.
func (s *Store) CleanupRule(ctx context.Context, id int64) (core.CleanupRule, error) {
	row, err := s.reader().GetCleanupRule(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return core.CleanupRule{}, core.ErrCleanupRuleNotFound
	}
	if err != nil {
		return core.CleanupRule{}, fmt.Errorf("select cleanup rule %d: %w", id, err)
	}

	return toCleanupRule(row), nil
}

// CleanupRules returns the rules by name.
func (s *Store) CleanupRules(ctx context.Context) ([]core.CleanupRule, error) {
	rows, err := s.reader().ListCleanupRules(ctx, maxCleanupRules)
	if err != nil {
		return nil, fmt.Errorf("select cleanup rules: %w", err)
	}

	rules := make([]core.CleanupRule, 0, len(rows))
	for _, row := range rows {
		rules = append(rules, toCleanupRule(row))
	}

	return rules, nil
}

// DeleteCleanupRule forgets a rule and its runs.
func (s *Store) DeleteCleanupRule(ctx context.Context, id int64) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		deleted, err := sqlcgen.New(tx).DeleteCleanupRule(ctx, id)
		if err != nil {
			return fmt.Errorf("delete cleanup rule %d: %w", id, err)
		}
		if deleted == 0 {
			return core.ErrCleanupRuleNotFound
		}

		return nil
	})
}

// TouchCleanupRule records the time a rule last ran. A rule that is gone is
// left alone.
func (s *Store) TouchCleanupRule(ctx context.Context, id int64, at time.Time) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		if _, err := sqlcgen.New(tx).TouchCleanupRule(ctx, sqlcgen.TouchCleanupRuleParams{LastRunAt: at.Unix(), ID: id}); err != nil {
			return fmt.Errorf("touch cleanup rule %d: %w", id, err)
		}

		return nil
	})
}

// SaveCleanupRun records a run and forgets the oldest ones of its rule.
func (s *Store) SaveCleanupRun(ctx context.Context, run core.CleanupRun) (core.CleanupRun, error) {
	items, err := json.Marshal(run.Items)
	if err != nil {
		return core.CleanupRun{}, fmt.Errorf("encode the items of a cleanup run: %w", err)
	}

	err = s.inTx(ctx, func(tx *sql.Tx) error {
		q := sqlcgen.New(tx)
		id, err := q.InsertCleanupRun(ctx, sqlcgen.InsertCleanupRunParams{
			RuleID:      run.RuleID,
			RanAt:       run.RanAt.Unix(),
			DryRun:      boolToInt(run.DryRun),
			Triggered:   boolToInt(run.Triggered),
			FreeBytes:   run.FreeBytes,
			TargetBytes: run.TargetBytes,
			FreedBytes:  run.FreedBytes,
			Reached:     boolToInt(run.Reached),
			Items:       string(items),
			Error:       run.Error,
		})
		if isForeignKeyViolation(err) {
			return core.ErrCleanupRuleNotFound
		}
		if err != nil {
			return fmt.Errorf("insert cleanup run: %w", err)
		}
		run.ID = id
		if err := q.PruneCleanupRuns(ctx, sqlcgen.PruneCleanupRunsParams{RuleID: run.RuleID, Keep: keptCleanupRuns}); err != nil {
			return fmt.Errorf("prune cleanup runs: %w", err)
		}

		return nil
	})
	if err != nil {
		return core.CleanupRun{}, err
	}

	return run, nil
}

// CleanupRuns returns at most limit runs of a rule, the latest first, those
// whose id is below beforeID (all of them when it is 0 or less).
func (s *Store) CleanupRuns(ctx context.Context, ruleID, beforeID int64, limit int) ([]core.CleanupRun, error) {
	if beforeID <= 0 {
		beforeID = math.MaxInt64
	}
	rows, err := s.reader().ListCleanupRuns(ctx, sqlcgen.ListCleanupRunsParams{RuleID: ruleID, BeforeID: beforeID, PageSize: int64(limit)})
	if err != nil {
		return nil, fmt.Errorf("select cleanup runs of rule %d: %w", ruleID, err)
	}

	runs := make([]core.CleanupRun, 0, len(rows))
	for _, row := range rows {
		var items []core.CleanupRunItem
		// Items this version cannot read are not worth failing the list for.
		if err := json.Unmarshal([]byte(row.Items), &items); err != nil {
			items = nil
		}
		runs = append(runs, core.CleanupRun{
			ID:          row.ID,
			RuleID:      row.RuleID,
			RanAt:       time.Unix(row.RanAt, 0).UTC(),
			DryRun:      row.DryRun == 1,
			Triggered:   row.Triggered == 1,
			FreeBytes:   row.FreeBytes,
			TargetBytes: row.TargetBytes,
			FreedBytes:  row.FreedBytes,
			Reached:     row.Reached == 1,
			Items:       items,
			Error:       row.Error,
		})
	}

	return runs, nil
}

// UnimportedDownloadIDs returns the ids, lower case, of the downloads of a
// client that are grabs of sorraa not in the library yet.
func (s *Store) UnimportedDownloadIDs(ctx context.Context, downloadClientID int64) ([]string, error) {
	ids, err := s.reader().ListUnimportedDownloadIDs(ctx, sqlcgen.ListUnimportedDownloadIDsParams{
		DownloadClientID: downloadClientID, PageSize: maxUnimportedGrabs,
	})
	if err != nil {
		return nil, fmt.Errorf("select the grabs not imported yet: %w", err)
	}
	for i, id := range ids {
		ids[i] = strings.ToLower(id)
	}

	return ids, nil
}

func toCleanupRule(row sqlcgen.CleanupRule) core.CleanupRule {
	return core.CleanupRule{
		ID:               row.ID,
		Name:             row.Name,
		DownloadClientID: row.DownloadClientID,
		Enabled:          row.Enabled == 1,
		DryRun:           row.DryRun == 1,
		IntervalMinutes:  int(row.IntervalMinutes),
		FreeBelowGB:      int(row.FreeBelowGb),
		FreeTargetGB:     int(row.FreeTargetGb),
		MinAgeHours:      int(row.MinAgeHours),
		MinInactiveHours: int(row.MinInactiveHours),
		CrossSeedTag:     row.CrossSeedTag,
		Categories:       splitList(row.Categories),
		KeepTags:         splitList(row.KeepTags),
		LastRunAt:        timeOrZero(row.LastRunAt),
	}
}

// splitList reads a list kept as comma-separated text.
func splitList(text string) []string {
	if text == "" {
		return nil
	}

	return strings.Split(text, ",")
}
