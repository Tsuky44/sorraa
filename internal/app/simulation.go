package app

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/Tsuky44/sorraa/internal/core"
)

// Bounds of a simulation.
const (
	maxSimulatedProfiles = 8
	maxSimulatedReleases = 50
)

// SimulatedRelease is a release to weigh without an indexer: its name and
// what an indexer would say of it.
type SimulatedRelease struct {
	Name string
	// Size is in bytes, 0 when unknown.
	Size  int64
	Flags []string
	// PackEpisodes is how many episodes a season pack holds, 0 when
	// unknown.
	PackEpisodes int
}

// SimulationRequest is releases to weigh against quality profiles that are
// not saved (ADR 0038).
type SimulationRequest struct {
	Profiles []QualityProfileDraft
	Releases []SimulatedRelease
	// Held is what the version already holds, or nil.
	Held *core.HeldFile
	// OriginalLanguage is the ISO 639-1 code of the language the title was
	// made in, or empty when unknown.
	OriginalLanguage string
	// MultiLanguages lists the audio languages a release that says MULTi is
	// taken to hold, as an indexer states them (ADR 0032).
	MultiLanguages []string
}

// SimulatedDecisions is what each profile of a simulation decides of one
// release, in the order of the profiles.
type SimulatedDecisions struct {
	Release   core.ReleaseInfo
	Decisions []core.Decision
}

// Simulate decides what each of the given profiles would make of each
// release. Nothing is searched, grabbed or stored: it shows what a change to
// a profile does before it is saved, and how profiles differ.
func (r *Releases) Simulate(ctx context.Context, request SimulationRequest) ([]SimulatedDecisions, error) {
	if len(request.Profiles) == 0 || len(request.Profiles) > maxSimulatedProfiles {
		return nil, fmt.Errorf("%w: a simulation takes 1 to %d profiles", core.ErrInvalid, maxSimulatedProfiles)
	}
	if len(request.Releases) == 0 || len(request.Releases) > maxSimulatedReleases {
		return nil, fmt.Errorf("%w: a simulation takes 1 to %d releases", core.ErrInvalid, maxSimulatedReleases)
	}
	held := request.Held
	if held != nil {
		if !held.Quality.Valid() {
			return nil, fmt.Errorf("%w: unknown held quality %q", core.ErrInvalid, held.Quality)
		}
		held.Revision = max(held.Revision, 1)
	}

	profiles := make([]core.QualityProfile, 0, len(request.Profiles))
	for i, draft := range request.Profiles {
		profile, err := draft.profile()
		if err != nil {
			return nil, fmt.Errorf("simulate: profile %d: %w", i+1, err)
		}
		profiles = append(profiles, profile)
	}
	formats, err := r.formats.CustomFormats(ctx)
	if err != nil {
		return nil, fmt.Errorf("simulate: custom formats: %w", err)
	}

	original := strings.ToLower(strings.TrimSpace(request.OriginalLanguage))
	multi, err := core.NormalizeLanguages("multi", request.MultiLanguages)
	if err != nil {
		return nil, fmt.Errorf("simulate: %w", err)
	}
	simulated := make([]SimulatedDecisions, 0, len(request.Releases))
	for _, asked := range request.Releases {
		name := strings.TrimSpace(asked.Name)
		if length := utf8.RuneCountInString(name); length == 0 || length > MaxReleaseNameLength {
			return nil, fmt.Errorf("%w: a release name is 1 to %d characters long", core.ErrInvalid, MaxReleaseNameLength)
		}
		for _, flag := range asked.Flags {
			if !slices.Contains(core.IndexerFlags(), flag) {
				return nil, fmt.Errorf("%w: unknown indexer flag %q", core.ErrInvalid, flag)
			}
		}

		release := ReadReleaseName(name).FromIndexer(core.Indexer{MultiLanguages: multi})
		release.Size, release.Flags = max(asked.Size, 0), asked.Flags
		entry := SimulatedDecisions{Release: release, Decisions: make([]core.Decision, 0, len(profiles))}
		for _, profile := range profiles {
			target := core.Target{
				Profile: profile, Formats: formats, Held: held, OriginalLanguage: original, PackEpisodes: asked.PackEpisodes,
			}
			entry.Decisions = append(entry.Decisions, core.Decide(target, release))
		}
		simulated = append(simulated, entry)
	}

	return simulated, nil
}

// FormatImportWarning is a doubt about one custom format read from another
// tool.
type FormatImportWarning struct {
	// Format is the name of the format, as read.
	Format string
	// Code is one of the FormatImport constants.
	Code   string
	Detail string
}

// The doubts an import of custom formats reports.
const (
	FormatImportPatternRewritten  = "pattern_rewritten"
	FormatImportPatternUnreadable = "pattern_unreadable"
	FormatImportConditionUnknown  = "condition_unknown"
	FormatImportMayOverlap        = "may_overlap"
	FormatImportDuplicate         = "duplicate"
	FormatImportEmpty             = "empty"
)

// FormatImportPreview is what custom formats exported by another tool would
// create: formats on their own, ladders proposed for those that go together,
// and every doubt. Nothing of it is stored.
type FormatImportPreview struct {
	Formats  []CustomFormatDraft
	Ladders  []FormatLadderDraft
	Warnings []FormatImportWarning
}
