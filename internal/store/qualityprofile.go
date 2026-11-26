package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/Tsuky44/sorraa/internal/core"
	"github.com/Tsuky44/sorraa/internal/store/sqlcgen"
)

// maxQualityProfiles bounds the list of quality profiles: an installation
// has a handful of them.
const maxQualityProfiles = 200

// CreateQualityProfile stores a quality profile and makes it the default of
// its kinds, taking them over from any other profile.
func (s *Store) CreateQualityProfile(ctx context.Context, profile core.QualityProfile) (core.QualityProfile, error) {
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		rules, err := encodeRules(profile.Rules)
		if err != nil {
			return err
		}
		q := sqlcgen.New(tx)

		id, err := q.InsertQualityProfile(ctx, sqlcgen.InsertQualityProfileParams{
			Name:               profile.Name,
			Cutoff:             string(profile.Cutoff),
			UpgradesAllowed:    boolToInt(profile.UpgradesAllowed),
			Languages:          strings.Join(profile.Languages, ","),
			LanguageRequired:   boolToInt(profile.LanguageRequired),
			MinFormatScore:     int64(profile.MinFormatScore),
			SubtitleLanguages:  strings.Join(profile.SubtitleLanguages, ","),
			DelayHours:         int64(profile.DelayHours),
			ReleaseRules:       rules,
			FormatScoreCutoff:  int64(profile.FormatScoreCutoff),
			MinFormatScoreGain: int64(profile.MinFormatScoreGain),
		})
		if isUniqueViolation(err) {
			return core.ErrQualityProfileExists
		}
		if err != nil {
			return fmt.Errorf("insert quality profile: %w", err)
		}
		profile.ID = id

		return setProfileContent(ctx, q, profile)
	})
	if err != nil {
		return core.QualityProfile{}, err
	}

	return profile, nil
}

// UpdateQualityProfile replaces everything a quality profile says, its
// defaults included.
func (s *Store) UpdateQualityProfile(ctx context.Context, profile core.QualityProfile) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		rules, err := encodeRules(profile.Rules)
		if err != nil {
			return err
		}
		q := sqlcgen.New(tx)

		changed, err := q.UpdateQualityProfile(ctx, sqlcgen.UpdateQualityProfileParams{
			Name:               profile.Name,
			Cutoff:             string(profile.Cutoff),
			UpgradesAllowed:    boolToInt(profile.UpgradesAllowed),
			Languages:          strings.Join(profile.Languages, ","),
			LanguageRequired:   boolToInt(profile.LanguageRequired),
			MinFormatScore:     int64(profile.MinFormatScore),
			SubtitleLanguages:  strings.Join(profile.SubtitleLanguages, ","),
			DelayHours:         int64(profile.DelayHours),
			ReleaseRules:       rules,
			FormatScoreCutoff:  int64(profile.FormatScoreCutoff),
			MinFormatScoreGain: int64(profile.MinFormatScoreGain),
			ID:                 profile.ID,
		})
		if isUniqueViolation(err) {
			return core.ErrQualityProfileExists
		}
		if err != nil {
			return fmt.Errorf("update quality profile %d: %w", profile.ID, err)
		}
		if changed == 0 {
			return core.ErrQualityProfileNotFound
		}
		if err := q.DeleteQualityProfileQualities(ctx, profile.ID); err != nil {
			return fmt.Errorf("clear qualities of profile %d: %w", profile.ID, err)
		}
		if err := q.DeleteQualityProfileFormatScores(ctx, profile.ID); err != nil {
			return fmt.Errorf("clear format scores of profile %d: %w", profile.ID, err)
		}

		return setProfileContent(ctx, q, profile)
	})
}

// QualityProfile returns one quality profile, or
// core.ErrQualityProfileNotFound.
func (s *Store) QualityProfile(ctx context.Context, id int64) (core.QualityProfile, error) {
	q := s.reader()

	row, err := q.GetQualityProfile(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return core.QualityProfile{}, core.ErrQualityProfileNotFound
	}
	if err != nil {
		return core.QualityProfile{}, fmt.Errorf("select quality profile %d: %w", id, err)
	}
	profiles, err := withProfileContent(ctx, q, []sqlcgen.QualityProfile{row})
	if err != nil {
		return core.QualityProfile{}, err
	}

	return profiles[0], nil
}

// QualityProfiles returns the quality profiles, by name.
func (s *Store) QualityProfiles(ctx context.Context) ([]core.QualityProfile, error) {
	q := s.reader()

	rows, err := q.ListQualityProfiles(ctx, maxQualityProfiles)
	if err != nil {
		return nil, fmt.Errorf("select quality profiles: %w", err)
	}

	return withProfileContent(ctx, q, rows)
}

// DeleteQualityProfile forgets a quality profile; the kinds it was the
// default of are left without one. It returns core.ErrQualityProfileInUse
// while a version of a media uses the profile as its own.
func (s *Store) DeleteQualityProfile(ctx context.Context, id int64) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		deleted, err := sqlcgen.New(tx).DeleteQualityProfile(ctx, id)
		if isForeignKeyViolation(err) {
			return core.ErrQualityProfileInUse
		}
		if err != nil {
			return fmt.Errorf("delete quality profile %d: %w", id, err)
		}
		if deleted == 0 {
			return core.ErrQualityProfileNotFound
		}

		return nil
	})
}

// setProfileContent stores the qualities and the format scores of a profile,
// which has none yet, and makes it the default of exactly its kinds.
func setProfileContent(ctx context.Context, q *sqlcgen.Queries, profile core.QualityProfile) error {
	for position, quality := range profile.Qualities {
		err := q.InsertQualityProfileQuality(ctx, sqlcgen.InsertQualityProfileQualityParams{
			ProfileID: profile.ID,
			Position:  int64(position),
			Quality:   string(quality),
		})
		if err != nil {
			return fmt.Errorf("insert quality %s of profile %d: %w", quality, profile.ID, err)
		}
	}

	for formatID, score := range profile.FormatScores {
		err := q.InsertQualityProfileFormatScore(ctx, sqlcgen.InsertQualityProfileFormatScoreParams{
			ProfileID: profile.ID,
			FormatID:  formatID,
			Score:     int64(score),
		})
		if isForeignKeyViolation(err) {
			return fmt.Errorf("%w: custom format %d", core.ErrCustomFormatNotFound, formatID)
		}
		if err != nil {
			return fmt.Errorf("insert score of format %d in profile %d: %w", formatID, profile.ID, err)
		}
	}

	for _, formatID := range profile.ForbiddenFormats {
		err := q.InsertQualityProfileFormatScore(ctx, sqlcgen.InsertQualityProfileFormatScoreParams{
			ProfileID: profile.ID, FormatID: formatID, Forbidden: 1,
		})
		if isForeignKeyViolation(err) {
			return fmt.Errorf("%w: custom format %d", core.ErrCustomFormatNotFound, formatID)
		}
		if err != nil {
			return fmt.Errorf("forbid format %d in profile %d: %w", formatID, profile.ID, err)
		}
	}

	if err := q.DeleteQualityProfileDefaults(ctx, profile.ID); err != nil {
		return fmt.Errorf("clear defaults of quality profile %d: %w", profile.ID, err)
	}
	for _, kind := range profile.DefaultFor {
		err := q.UpsertQualityProfileDefault(ctx, sqlcgen.UpsertQualityProfileDefaultParams{Kind: string(kind), ProfileID: profile.ID})
		if err != nil {
			return fmt.Errorf("set quality profile %d as default for %s: %w", profile.ID, kind, err)
		}
	}

	return nil
}

// withProfileContent gives each profile row its qualities, in order, and
// the kinds it is the default for, sorted.
func withProfileContent(ctx context.Context, q *sqlcgen.Queries, rows []sqlcgen.QualityProfile) ([]core.QualityProfile, error) {
	qualities, err := q.ListQualityProfileQualities(ctx)
	if err != nil {
		return nil, fmt.Errorf("select qualities of profiles: %w", err)
	}
	defaults, err := q.ListQualityProfileDefaults(ctx)
	if err != nil {
		return nil, fmt.Errorf("select quality profile defaults: %w", err)
	}

	scores, err := q.ListQualityProfileFormatScores(ctx)
	if err != nil {
		return nil, fmt.Errorf("select format scores of profiles: %w", err)
	}

	profiles := make([]core.QualityProfile, 0, len(rows))
	for _, row := range rows {
		rules, err := decodeRules(row.ReleaseRules)
		if err != nil {
			return nil, fmt.Errorf("quality profile %d: %w", row.ID, err)
		}
		profile := core.QualityProfile{
			ID:                 row.ID,
			Name:               row.Name,
			Qualities:          []core.Quality{},
			Cutoff:             core.Quality(row.Cutoff),
			UpgradesAllowed:    row.UpgradesAllowed != 0,
			Languages:          []string{},
			LanguageRequired:   row.LanguageRequired != 0,
			SubtitleLanguages:  []string{},
			FormatScores:       map[int64]int{},
			MinFormatScore:     int(row.MinFormatScore),
			FormatScoreCutoff:  int(row.FormatScoreCutoff),
			MinFormatScoreGain: int(row.MinFormatScoreGain),
			DelayHours:         int(row.DelayHours),
			Rules:              rules,
			DefaultFor:         []core.MediaKind{},
		}
		if row.Languages != "" {
			profile.Languages = strings.Split(row.Languages, ",")
		}
		if row.SubtitleLanguages != "" {
			profile.SubtitleLanguages = strings.Split(row.SubtitleLanguages, ",")
		}
		for _, quality := range qualities {
			if quality.ProfileID == row.ID {
				profile.Qualities = append(profile.Qualities, core.Quality(quality.Quality))
			}
		}
		for _, score := range scores {
			switch {
			case score.ProfileID != row.ID:
			case score.Forbidden != 0:
				profile.ForbiddenFormats = append(profile.ForbiddenFormats, score.FormatID)
			default:
				profile.FormatScores[score.FormatID] = int(score.Score)
			}
		}
		for _, def := range defaults {
			if def.ProfileID == row.ID {
				profile.DefaultFor = append(profile.DefaultFor, core.MediaKind(def.Kind))
			}
		}
		profiles = append(profiles, profile)
	}

	return profiles, nil
}
