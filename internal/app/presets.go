package app

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/Tsuky44/sorraa/internal/core"
)

// presetFiles holds the presets shipped with sorraa, one document each
// (ADR 0038).
//
//go:embed presets/*.json
var presetFiles embed.FS

// PresetCondition is one condition of a format of a preset.
type PresetCondition struct {
	Kind     core.ConditionKind `json:"kind"`
	Value    string             `json:"value"`
	Negate   bool               `json:"negate"`
	Required bool               `json:"required"`
}

// PresetFormat is a custom format, or a tier, of a preset, with what the
// preset makes of it: a score, a ban, or nothing when Score is nil.
type PresetFormat struct {
	Name       string            `json:"name"`
	Conditions []PresetCondition `json:"conditions"`
	InFilename bool              `json:"inFilename"`
	Score      *int              `json:"score"`
	Forbidden  bool              `json:"forbidden"`
}

// PresetLadder is a format ladder of a preset.
type PresetLadder struct {
	Name       string         `json:"name"`
	PerEpisode bool           `json:"perEpisode"`
	Tiers      []PresetFormat `json:"tiers"`
}

// Preset is a whole quality profile shipped with sorraa, with the ladders
// and the custom formats it scores.
type Preset struct {
	ID                 string           `json:"id"`
	Name               string           `json:"name"`
	Description        string           `json:"description"`
	Qualities          []core.Quality   `json:"qualities"`
	Cutoff             core.Quality     `json:"cutoff"`
	Languages          []string         `json:"languages"`
	LanguageRequired   bool             `json:"languageRequired"`
	MinFormatScore     int              `json:"minFormatScore"`
	FormatScoreCutoff  int              `json:"formatScoreCutoff"`
	MinFormatScoreGain int              `json:"minFormatScoreGain"`
	DefaultFor         []core.MediaKind `json:"defaultFor"`
	Ladders            []PresetLadder   `json:"ladders"`
	Formats            []PresetFormat   `json:"formats"`
}

// LoadPresets reads the presets shipped with sorraa, by name.
func LoadPresets() ([]Preset, error) {
	entries, err := presetFiles.ReadDir("presets")
	if err != nil {
		return nil, fmt.Errorf("list presets: %w", err)
	}

	presets := make([]Preset, 0, len(entries))
	for _, entry := range entries {
		raw, err := presetFiles.ReadFile("presets/" + entry.Name())
		if err != nil {
			return nil, fmt.Errorf("read preset %s: %w", entry.Name(), err)
		}
		var preset Preset
		if err := json.Unmarshal(raw, &preset); err != nil {
			return nil, fmt.Errorf("read preset %s: %w", entry.Name(), err)
		}
		presets = append(presets, preset)
	}
	slices.SortFunc(presets, func(a, b Preset) int { return strings.Compare(a.Name, b.Name) })

	return presets, nil
}

// PresetStore is the port a preset is applied through.
type PresetStore interface {
	CustomFormats(ctx context.Context) ([]core.CustomFormat, error)
	CreateCustomFormat(ctx context.Context, format core.CustomFormat) (core.CustomFormat, error)
	FormatLadders(ctx context.Context) ([]core.FormatLadder, error)
	SaveFormatLadder(ctx context.Context, ladder core.FormatLadder, tiers []core.CustomFormat) (core.FormatLadder, []core.CustomFormat, error)
	CreateQualityProfile(ctx context.Context, profile core.QualityProfile) (core.QualityProfile, error)
}

// PresetOutcome says what applying a preset did with one of its ladders or
// custom formats.
type PresetOutcome struct {
	// Name is the name in the preset.
	Name string
	// Outcome is "created", "reused" or "renamed".
	Outcome string
	// As is the name it was created under, for "renamed".
	As string
}

// What applying a preset does with a ladder or a format.
const (
	PresetCreated = "created"
	PresetReused  = "reused"
	PresetRenamed = "renamed"
)

// Presets is the use cases around the quality profiles shipped with sorraa.
type Presets struct {
	store   PresetStore
	presets []Preset
}

// NewPresets wires the preset use cases to their port.
func NewPresets(store PresetStore, presets []Preset) *Presets {
	return &Presets{store: store, presets: presets}
}

// List returns the presets, by name.
func (p *Presets) List() []Preset {
	return p.presets
}

// Apply creates a quality profile from a preset, under the given name (the
// name of the preset when empty) and as the default of the given kinds (those
// of the preset when nil). The preset is copied: a ladder or a format of the
// same name and the same definition is reused, one of the same name and
// another definition is created under a new name.
func (p *Presets) Apply(ctx context.Context, id, name string, defaultFor []core.MediaKind) (core.QualityProfile, []PresetOutcome, error) {
	index := slices.IndexFunc(p.presets, func(preset Preset) bool { return preset.ID == id })
	if index < 0 {
		return core.QualityProfile{}, nil, fmt.Errorf("apply preset %q: %w", id, core.ErrQualityProfilePresetNotFound)
	}
	preset := p.presets[index]
	if strings.TrimSpace(name) == "" {
		name = preset.Name
	}
	if defaultFor == nil {
		defaultFor = preset.DefaultFor
	}

	applying, err := p.begin(ctx)
	if err != nil {
		return core.QualityProfile{}, nil, fmt.Errorf("apply preset %q: %w", id, err)
	}
	for _, ladder := range preset.Ladders {
		if err := applying.ladder(ctx, ladder); err != nil {
			return core.QualityProfile{}, nil, fmt.Errorf("apply preset %q: ladder %q: %w", id, ladder.Name, err)
		}
	}
	for _, format := range preset.Formats {
		if err := applying.format(ctx, format); err != nil {
			return core.QualityProfile{}, nil, fmt.Errorf("apply preset %q: format %q: %w", id, format.Name, err)
		}
	}

	draft := QualityProfileDraft{
		Name: name, Qualities: preset.Qualities, Cutoff: preset.Cutoff, UpgradesAllowed: true,
		Languages: preset.Languages, LanguageRequired: preset.LanguageRequired,
		FormatScores: applying.scores, MinFormatScore: preset.MinFormatScore,
		FormatScoreCutoff: preset.FormatScoreCutoff, MinFormatScoreGain: preset.MinFormatScoreGain,
		ForbiddenFormats: applying.forbidden, DefaultFor: defaultFor,
	}
	profile, err := draft.profile()
	if err != nil {
		return core.QualityProfile{}, nil, fmt.Errorf("apply preset %q: %w", id, err)
	}
	created, err := p.store.CreateQualityProfile(ctx, profile)
	if err != nil {
		return core.QualityProfile{}, nil, fmt.Errorf("apply preset %q: %w", id, err)
	}

	return created, applying.outcomes, nil
}

// presetRun is one application of a preset: what exists, and what the
// profile to come will say of the formats met so far.
type presetRun struct {
	store     PresetStore
	formats   []core.CustomFormat
	ladders   []core.FormatLadder
	scores    map[int64]int
	forbidden []int64
	outcomes  []PresetOutcome
}

func (p *Presets) begin(ctx context.Context) (*presetRun, error) {
	formats, err := p.store.CustomFormats(ctx)
	if err != nil {
		return nil, err
	}
	ladders, err := p.store.FormatLadders(ctx)
	if err != nil {
		return nil, err
	}

	return &presetRun{store: p.store, formats: formats, ladders: ladders, scores: map[int64]int{}}, nil
}

// build turns a format of a preset into a checked custom format.
func (f PresetFormat) build() (core.CustomFormat, error) {
	conditions := make([]core.Condition, 0, len(f.Conditions))
	for _, condition := range f.Conditions {
		conditions = append(conditions, core.Condition{
			Kind: condition.Kind, Value: condition.Value, Negate: condition.Negate, Required: condition.Required,
		})
	}
	format, err := core.NewCustomFormat(f.Name, conditions)
	if err != nil {
		return core.CustomFormat{}, err
	}
	format.InFilename = f.InFilename

	return format, nil
}

// count records what the preset makes of a stored format.
func (r *presetRun) count(id int64, format PresetFormat) {
	switch {
	case format.Forbidden:
		r.forbidden = append(r.forbidden, id)
	case format.Score != nil:
		r.scores[id] = *format.Score
	}
}

// freeName returns the name, or the name with the first number that makes
// it free, going by taken.
func freeName(name string, taken func(string) bool) string {
	if !taken(name) {
		return name
	}
	for n := 2; ; n++ {
		if candidate := fmt.Sprintf("%s (%d)", name, n); !taken(candidate) {
			return candidate
		}
	}
}

func (r *presetRun) formatNamed(name string) (core.CustomFormat, bool) {
	index := slices.IndexFunc(r.formats, func(format core.CustomFormat) bool { return strings.EqualFold(format.Name, name) })
	if index < 0 {
		return core.CustomFormat{}, false
	}

	return r.formats[index], true
}

// sameDefinition tells two formats that test the same thing.
func sameDefinition(a, b core.CustomFormat) bool {
	return a.InFilename == b.InFilename && slices.EqualFunc(a.Conditions, b.Conditions, func(x, y core.Condition) bool {
		return x.Kind == y.Kind && x.Value == y.Value && x.Negate == y.Negate && x.Required == y.Required
	})
}

func (r *presetRun) note(name, as string) {
	outcome := PresetOutcome{Name: name, Outcome: PresetCreated}
	if as != name {
		outcome.Outcome, outcome.As = PresetRenamed, as
	}
	r.outcomes = append(r.outcomes, outcome)
}

// format reuses or creates a format the preset has on its own.
func (r *presetRun) format(ctx context.Context, wanted PresetFormat) error {
	built, err := wanted.build()
	if err != nil {
		return err
	}
	if existing, found := r.formatNamed(built.Name); found && existing.LadderID == 0 && sameDefinition(existing, built) {
		r.count(existing.ID, wanted)
		r.outcomes = append(r.outcomes, PresetOutcome{Name: wanted.Name, Outcome: PresetReused})

		return nil
	}

	built.Name = freeName(built.Name, func(name string) bool { _, taken := r.formatNamed(name); return taken })
	created, err := r.store.CreateCustomFormat(ctx, built)
	if err != nil {
		return err
	}
	r.formats = append(r.formats, created)
	r.count(created.ID, wanted)
	r.note(wanted.Name, created.Name)

	return nil
}

// ladder reuses or creates a ladder of the preset, with its tiers.
func (r *presetRun) ladder(ctx context.Context, wanted PresetLadder) error {
	tiers := make([]core.CustomFormat, 0, len(wanted.Tiers))
	for _, tier := range wanted.Tiers {
		built, err := tier.build()
		if err != nil {
			return err
		}
		tiers = append(tiers, built)
	}
	if _, err := core.NewFormatLadder(wanted.Name, wanted.PerEpisode, tiers); err != nil {
		return err
	}

	if existing, found := r.sameLadder(wanted, tiers); found {
		for i, tier := range existing {
			r.count(tier.ID, wanted.Tiers[i])
		}
		r.outcomes = append(r.outcomes, PresetOutcome{Name: wanted.Name, Outcome: PresetReused})

		return nil
	}

	ladder := core.FormatLadder{
		Name: freeName(wanted.Name, func(name string) bool {
			return slices.ContainsFunc(r.ladders, func(ladder core.FormatLadder) bool { return strings.EqualFold(ladder.Name, name) })
		}),
		PerEpisode: wanted.PerEpisode,
	}
	for i := range tiers {
		taken := func(name string) bool {
			_, stored := r.formatNamed(name)

			return stored || slices.ContainsFunc(tiers[:i], func(tier core.CustomFormat) bool { return strings.EqualFold(tier.Name, name) })
		}
		tiers[i].Name = freeName(tiers[i].Name, taken)
	}
	stored, storedTiers, err := r.store.SaveFormatLadder(ctx, ladder, tiers)
	if err != nil {
		return err
	}
	r.ladders = append(r.ladders, stored)
	r.formats = append(r.formats, storedTiers...)
	r.note(wanted.Name, stored.Name)
	for i, tier := range storedTiers {
		r.count(tier.ID, wanted.Tiers[i])
		if tier.Name != wanted.Tiers[i].Name {
			r.note(wanted.Tiers[i].Name, tier.Name)
		}
	}

	return nil
}

// sameLadder returns the tiers of the stored ladder of that name, in order,
// when it says exactly what the preset says.
func (r *presetRun) sameLadder(wanted PresetLadder, tiers []core.CustomFormat) ([]core.CustomFormat, bool) {
	index := slices.IndexFunc(r.ladders, func(ladder core.FormatLadder) bool { return strings.EqualFold(ladder.Name, wanted.Name) })
	if index < 0 || r.ladders[index].PerEpisode != wanted.PerEpisode {
		return nil, false
	}

	var stored []core.CustomFormat
	for _, format := range r.formats {
		if format.LadderID == r.ladders[index].ID {
			stored = append(stored, format)
		}
	}
	slices.SortFunc(stored, func(a, b core.CustomFormat) int { return a.Position - b.Position })
	same := slices.EqualFunc(stored, tiers, func(a, b core.CustomFormat) bool {
		return strings.EqualFold(a.Name, b.Name) && sameDefinition(a, b)
	})

	return stored, same
}
