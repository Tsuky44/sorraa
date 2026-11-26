package app

import (
	"context"
	"fmt"

	"github.com/Tsuky44/sorraa/internal/core"
)

// QualityProfileStore is the port to the persisted quality profiles.
type QualityProfileStore interface {
	// CreateQualityProfile returns core.ErrQualityProfileExists for a name
	// another profile has.
	CreateQualityProfile(ctx context.Context, profile core.QualityProfile) (core.QualityProfile, error)
	QualityProfiles(ctx context.Context) ([]core.QualityProfile, error)
	QualityProfile(ctx context.Context, id int64) (core.QualityProfile, error)
	// UpdateQualityProfile replaces everything the profile says, the kinds
	// it is the default of included.
	UpdateQualityProfile(ctx context.Context, profile core.QualityProfile) error
	DeleteQualityProfile(ctx context.Context, id int64) error
}

// QualityProfileDraft is what a user says of a quality profile.
type QualityProfileDraft struct {
	Name string
	// Qualities lists the accepted qualities, the most wanted first.
	Qualities []core.Quality
	// Cutoff is the quality to reach; empty for the most wanted one.
	Cutoff          core.Quality
	UpgradesAllowed bool
	// Languages lists the wanted audio languages, as ISO 639-1 codes.
	Languages []string
	// SubtitleLanguages lists the wanted subtitle languages, as ISO 639-1
	// codes.
	SubtitleLanguages []string
	// LanguageRequired tells to take nothing in another language.
	LanguageRequired bool
	// FormatScores gives the score of each custom format the profile
	// counts, by identifier.
	FormatScores map[int64]int
	// MinFormatScore is the least the formats of a release must add up to.
	MinFormatScore int
	// FormatScoreCutoff is the score at which a held file is good enough;
	// 0 for none. MinFormatScoreGain is the least a better score has to
	// bring to replace at the same quality; 0 for any.
	FormatScoreCutoff  int
	MinFormatScoreGain int
	// ForbiddenFormats lists the custom formats a release may not have.
	ForbiddenFormats []int64
	// Rules are the rules about the size and the health of releases and
	// about upgrades; nil for the defaults.
	Rules *core.ReleaseRules
	// DelayHours is how long to wait for a wanted language or a better
	// quality before taking a release; 0 takes at once.
	DelayHours int
	DefaultFor []core.MediaKind
}

// profile checks a draft and builds the profile it describes.
func (d QualityProfileDraft) profile() (core.QualityProfile, error) {
	profile, err := core.NewQualityProfile(d.Name, d.Qualities, d.Cutoff, d.UpgradesAllowed, d.DefaultFor)
	if err != nil {
		return core.QualityProfile{}, err
	}

	if profile, err = profile.WithLanguages(d.Languages, d.LanguageRequired); err != nil {
		return core.QualityProfile{}, err
	}

	if profile, err = profile.WithSubtitleLanguages(d.SubtitleLanguages); err != nil {
		return core.QualityProfile{}, err
	}

	if profile, err = profile.WithFormatScores(d.FormatScores, d.MinFormatScore); err != nil {
		return core.QualityProfile{}, err
	}
	if profile, err = profile.WithFormatThresholds(d.FormatScoreCutoff, d.MinFormatScoreGain, d.ForbiddenFormats); err != nil {
		return core.QualityProfile{}, err
	}
	if d.Rules != nil {
		if profile, err = profile.WithRules(*d.Rules); err != nil {
			return core.QualityProfile{}, err
		}
	}

	return profile.WithDelay(d.DelayHours)
}

// QualityProfiles is the use cases around quality profiles (EF-11): one set
// of profiles, shared by every media (EA-01).
type QualityProfiles struct {
	store QualityProfileStore
}

// NewQualityProfiles wires the quality profile use cases to their port.
func NewQualityProfiles(store QualityProfileStore) *QualityProfiles {
	return &QualityProfiles{store: store}
}

// Qualities returns every quality a profile can accept, the best first.
func (q *QualityProfiles) Qualities() []core.QualityDefinition {
	return core.QualityDefinitions()
}

// List returns the quality profiles, by name.
func (q *QualityProfiles) List(ctx context.Context) ([]core.QualityProfile, error) {
	profiles, err := q.store.QualityProfiles(ctx)
	if err != nil {
		return nil, fmt.Errorf("list quality profiles: %w", err)
	}

	return profiles, nil
}

// Get returns one quality profile.
func (q *QualityProfiles) Get(ctx context.Context, id int64) (core.QualityProfile, error) {
	profile, err := q.store.QualityProfile(ctx, id)
	if err != nil {
		return core.QualityProfile{}, fmt.Errorf("quality profile %d: %w", id, err)
	}

	return profile, nil
}

// Add creates a quality profile.
func (q *QualityProfiles) Add(ctx context.Context, draft QualityProfileDraft) (core.QualityProfile, error) {
	profile, err := draft.profile()
	if err != nil {
		return core.QualityProfile{}, fmt.Errorf("add quality profile: %w", err)
	}
	created, err := q.store.CreateQualityProfile(ctx, profile)
	if err != nil {
		return core.QualityProfile{}, fmt.Errorf("add quality profile %q: %w", profile.Name, err)
	}

	return created, nil
}

// Replace makes a quality profile say exactly what the draft says.
func (q *QualityProfiles) Replace(ctx context.Context, id int64, draft QualityProfileDraft) (core.QualityProfile, error) {
	profile, err := draft.profile()
	if err != nil {
		return core.QualityProfile{}, fmt.Errorf("replace quality profile %d: %w", id, err)
	}
	profile.ID = id
	if err := q.store.UpdateQualityProfile(ctx, profile); err != nil {
		return core.QualityProfile{}, fmt.Errorf("replace quality profile %d: %w", id, err)
	}

	return profile, nil
}

// Remove forgets a quality profile.
func (q *QualityProfiles) Remove(ctx context.Context, id int64) error {
	if err := q.store.DeleteQualityProfile(ctx, id); err != nil {
		return fmt.Errorf("remove quality profile %d: %w", id, err)
	}

	return nil
}
