package core_test

import (
	"reflect"
	"testing"

	"github.com/Tsuky44/sorraa/internal/core"
)

// What MULTi and German DL say of the audio (ADR 0032).
func TestDecideOnMultiAndDualLanguageReleases(t *testing.T) {
	t.Parallel()

	wants := func(t *testing.T, required bool, languages ...string) core.QualityProfile {
		t.Helper()

		profile, err := hd(t).WithLanguages(languages, required)
		if err != nil {
			t.Fatal(err)
		}

		return profile
	}
	release := func(languages ...string) core.ReleaseInfo {
		return core.ReleaseInfo{Source: core.SourceWebDL, Resolution: 1080, Revision: 1, Languages: languages}
	}

	tests := []struct {
		name         string
		profile      core.QualityProfile
		release      core.ReleaseInfo
		original     string
		wantMatch    core.LanguageMatch
		multilingual bool
		wantReason   []core.RejectionReason
	}{
		{name: "MULTi alone guarantees no language", profile: wants(t, false, "fr"), release: release("multi"), wantMatch: core.LanguageOther},
		{
			name: "MULTi alone is not taken by a profile that waits for its language", profile: wants(t, true, "fr"), release: release("multi"),
			wantMatch: core.LanguageOther, wantReason: []core.RejectionReason{core.RejectLanguageRequired},
		},
		{name: "MULTi beside the wanted language is several tracks", profile: wants(t, false, "fr"), release: release("fr", "multi"), wantMatch: core.LanguageWanted, multilingual: true},
		{name: "German DL is not French", profile: wants(t, false, "fr"), release: release("de", "original"), original: "en", wantMatch: core.LanguageOther},
		{name: "German DL of a title of unknown language is not French", profile: wants(t, false, "fr"), release: release("de", "original"), wantMatch: core.LanguageOther},
		{name: "German DL is German and the original", profile: wants(t, false, "de"), release: release("de", "original"), original: "en", wantMatch: core.LanguageWanted, multilingual: true},
		{name: "German DL of a French film holds the French audio", profile: wants(t, false, "fr"), release: release("de", "original"), original: "fr", wantMatch: core.LanguageWanted, multilingual: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := core.Decide(core.Target{Profile: tt.profile, OriginalLanguage: tt.original}, tt.release)
			var reasons []core.RejectionReason
			for _, rejection := range got.Rejections {
				reasons = append(reasons, rejection.Reason)
			}
			if got.Language != tt.wantMatch || got.Multilingual != tt.multilingual || !reflect.DeepEqual(reasons, tt.wantReason) {
				t.Errorf("Decide() language = %q, multilingual = %v, reasons = %v; want %q, %v, %v",
					got.Language, got.Multilingual, reasons, tt.wantMatch, tt.multilingual, tt.wantReason)
			}
		})
	}

	// A held MULTi that guarantees nothing gives way to the wanted language.
	held := &core.HeldFile{Quality: core.QualityWebDL1080p, Revision: 1, Languages: []string{"multi"}}
	if got := core.Decide(core.Target{Profile: wants(t, false, "fr"), Held: held}, release("fr")); !got.Upgrade {
		t.Errorf("Decide(French over a bare MULTi held) = %+v, want an upgrade", got)
	}
}

func TestAReleaseFromAnIndexerHoldsWhatItsMultiMeans(t *testing.T) {
	t.Parallel()

	french := core.Indexer{MultiLanguages: []string{"fr"}}
	tests := []struct {
		name      string
		indexer   core.Indexer
		languages []string
		want      []string
	}{
		{"MULTi on a French tracker", french, []string{"multi"}, []string{"fr", "multi"}},
		{"MULTi that names French already", french, []string{"fr", "multi"}, []string{"fr", "multi"}},
		{"MULTi beside another language", french, []string{"it", "multi"}, []string{"fr", "it", "multi"}},
		{"no MULTi", french, []string{"en"}, []string{"en"}},
		{"no language", french, []string{}, []string{}},
		{"MULTi on an indexer that guarantees nothing", core.Indexer{}, []string{"multi"}, []string{"multi"}},
	}
	for _, tt := range tests {
		got := core.ReleaseInfo{Languages: tt.languages}.FromIndexer(tt.indexer)
		if !reflect.DeepEqual(got.Languages, tt.want) {
			t.Errorf("%s: languages = %v, want %v", tt.name, got.Languages, tt.want)
		}
	}
}

func TestNewIndexerChecksWhatItsMultiMeans(t *testing.T) {
	t.Parallel()

	draft := core.IndexerDraft{Name: "Tracker", Protocol: core.IndexerTorznab, URL: "http://prowlarr:9696/1", MultiLanguages: []string{" FR ", "fr", "en"}}
	indexer, err := core.NewIndexer(draft)
	if err != nil || !reflect.DeepEqual(indexer.MultiLanguages, []string{"fr", "en"}) {
		t.Errorf("NewIndexer() = %v, %v; want [fr en]", indexer.MultiLanguages, err)
	}
	draft.MultiLanguages = nil
	if indexer, err := core.NewIndexer(draft); err != nil || indexer.MultiLanguages == nil || len(indexer.MultiLanguages) != 0 {
		t.Errorf("NewIndexer(no languages) = %v, %v; want an empty list", indexer.MultiLanguages, err)
	}
	for _, bad := range [][]string{{"french"}, {"multi"}, {""}} {
		draft.MultiLanguages = bad
		if _, err := core.NewIndexer(draft); err == nil {
			t.Errorf("NewIndexer(%v) error = nil", bad)
		}
	}
}
