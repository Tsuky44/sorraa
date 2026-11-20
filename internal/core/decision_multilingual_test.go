package core_test

import (
	"reflect"
	"testing"

	"github.com/Tsuky44/sorraa/internal/core"
)

// A file with several audio tracks, the wanted language among them, is worth
// more than one in the wanted language alone: it ranks above it, at a quality
// that is not lower.
func TestDecideOnSeveralAudioTracks(t *testing.T) {
	t.Parallel()

	// HD wants French; the cutoff is WEB-DL 1080p.
	profile := hd(t)
	profile.Languages = []string{"fr"}

	release := func(source core.Source, resolution int, languages ...string) core.ReleaseInfo {
		return core.ReleaseInfo{Source: source, Resolution: resolution, Revision: 1, Languages: languages}
	}
	held := func(quality core.Quality, languages ...string) *core.HeldFile {
		return &core.HeldFile{Quality: quality, Revision: 1, Languages: languages}
	}

	tests := []struct {
		name             string
		release          core.ReleaseInfo
		held             *core.HeldFile
		wantAccept       bool
		wantMultilingual bool
		wantReason       []core.RejectionReason
	}{
		{
			name:    "the tag beside the wanted language says several tracks",
			release: release(core.SourceWebDL, 1080, "fr", "multi"), wantAccept: true, wantMultilingual: true,
		},
		{
			name:    "two named tracks, one of them the wanted one",
			release: release(core.SourceWebDL, 1080, "fr", "ja"), wantAccept: true, wantMultilingual: true,
		},
		{
			name:    "a single wanted track is not several",
			release: release(core.SourceWebDL, 1080, "fr"), wantAccept: true,
		},
		{
			// A MULTi that names German only says nothing of French: it is
			// another language, which does not replace the French.
			name:    "a multi tag that names another language than the wanted one is not several tracks",
			release: release(core.SourceWebDL, 1080, "de", "multi"), held: held(core.QualityWebDL1080p, "fr"),
			wantReason: []core.RejectionReason{core.RejectLanguageNotWanted},
		},
		{
			name:    "several tracks without the wanted one are not wanted",
			release: release(core.SourceWebDL, 1080, "en", "ja"), wantAccept: true,
		},
		{
			name:    "several tracks replace the wanted language alone at the same quality, past the cutoff",
			release: release(core.SourceWebDL, 1080, "fr", "ja"), held: held(core.QualityWebDL1080p, "fr"),
			wantAccept: true, wantMultilingual: true,
		},
		{
			name:    "several tracks replace the wanted language alone at a better quality",
			release: release(core.SourceBluray, 1080, "fr", "multi"), held: held(core.QualityWebDL1080p, "fr"),
			wantAccept: true, wantMultilingual: true,
		},
		{
			name:    "several tracks do not replace a better quality of the wanted language",
			release: release(core.SourceWebDL, 720, "fr", "multi"), held: held(core.QualityWebDL1080p, "fr"),
			wantMultilingual: true, wantReason: []core.RejectionReason{core.RejectNotAnUpgrade},
		},
		{
			name:    "the wanted language alone does not replace several tracks at the same quality",
			release: release(core.SourceWebDL, 1080, "fr"), held: held(core.QualityWebDL1080p, "fr", "multi"),
			wantReason: []core.RejectionReason{core.RejectMultilingualLost},
		},
		{
			name:    "the wanted language alone does not replace several tracks at a lower quality",
			release: release(core.SourceWebDL, 720, "fr"), held: held(core.QualityWebDL1080p, "fr", "ja"),
			wantReason: []core.RejectionReason{core.RejectMultilingualLost},
		},
		{
			name:    "the wanted language alone replaces several tracks for a better quality",
			release: release(core.SourceWebDL, 1080, "fr"), held: held(core.QualityHDTV1080p, "fr", "ja"),
			wantAccept: true,
		},
		{
			name:    "a better quality past the cutoff is not taken for the language",
			release: release(core.SourceBluray, 1080, "fr"), held: held(core.QualityWebDL1080p, "fr", "multi"),
			wantReason: []core.RejectionReason{core.RejectCutoffMet},
		},
		{
			name:    "several tracks held, several tracks again: the quality decides",
			release: release(core.SourceWebDL, 1080, "fr", "ja"), held: held(core.QualityWebDL720p, "fr", "multi"),
			wantAccept: true, wantMultilingual: true,
		},
		{
			name:    "several tracks held, the cutoff is met",
			release: release(core.SourceBluray, 1080, "fr", "multi"), held: held(core.QualityWebDL1080p, "fr", "ja"),
			wantMultilingual: true, wantReason: []core.RejectionReason{core.RejectCutoffMet},
		},
		{
			// The series came out in subtitled Japanese, then in French; a
			// better subtitled release does not take the place of the French.
			name:    "a better quality in another language does not replace the wanted one",
			release: release(core.SourceBluray, 1080, "ja"), held: held(core.QualityWebDL720p, "fr"),
			wantReason: []core.RejectionReason{core.RejectLanguageNotWanted},
		},
		{
			name:    "the wanted language replaces another one, whatever the quality",
			release: release(core.SourceWebDL, 720, "fr"), held: held(core.QualityBluray1080p, "ja"),
			wantAccept: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := core.Decide(core.Target{Profile: profile, Held: tt.held}, tt.release)
			var reasons []core.RejectionReason
			for _, rejection := range got.Rejections {
				reasons = append(reasons, rejection.Reason)
			}
			if got.Accepted != tt.wantAccept || got.Multilingual != tt.wantMultilingual || !reflect.DeepEqual(reasons, tt.wantReason) {
				t.Errorf("Decide() accepted = %v, multilingual = %v, reasons = %v; want %v, %v, %v",
					got.Accepted, got.Multilingual, reasons, tt.wantAccept, tt.wantMultilingual, tt.wantReason)
			}
		})
	}

	// A profile that does not look at languages does not look at tracks.
	if got := core.Decide(core.Target{Profile: hd(t)}, release(core.SourceWebDL, 1080, "fr", "multi")); got.Multilingual {
		t.Errorf("without a wanted language, Decide() = %+v", got)
	}
}

// Several tracks come before the quality when two releases are compared.
func TestCompareDecisionsPutsSeveralTracksFirst(t *testing.T) {
	t.Parallel()

	profile := hd(t)
	profile.Languages = []string{"fr"}
	decide := func(source core.Source, languages ...string) core.Decision {
		return core.Decide(core.Target{Profile: profile}, core.ReleaseInfo{Source: source, Resolution: 1080, Revision: 1, Languages: languages})
	}

	multiWebDL, frenchBluray, englishBluray := decide(core.SourceWebDL, "fr", "multi"), decide(core.SourceBluray, "fr"), decide(core.SourceBluray, "en")
	if core.CompareDecisions(multiWebDL, frenchBluray) >= 0 || core.CompareDecisions(frenchBluray, englishBluray) >= 0 {
		t.Errorf("want several tracks, then the wanted language, then another one")
	}
}

// An episode of a season pack that holds several tracks is not given up for
// one that holds a single one at the same quality.
func TestAPackThatLosesSeveralTracksIsNotAnUpgrade(t *testing.T) {
	t.Parallel()

	profile := hd(t)
	profile.Languages = []string{"fr"}
	pack := core.ReleaseInfo{Source: core.SourceWebDL, Resolution: 720, Revision: 1, Seasons: []int{1}, Languages: []string{"fr"}}
	got := core.Decide(core.Target{Profile: profile, HeldEpisodes: []core.HeldEpisode{
		{Episode: 1, File: core.HeldFile{Quality: core.QualityWebDL720p, Revision: 1, Languages: []string{"fr", "ja"}}},
	}}, pack)
	if got.Accepted || len(got.Episodes) != 1 || got.Episodes[0].Change != core.EpisodeLanguageLost {
		t.Errorf("Decide() = %+v, want the episode reported as losing its languages", got)
	}
}
