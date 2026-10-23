package core_test

import (
	"testing"

	"github.com/Tsuky44/sorraa/internal/core"
)

func TestDecideJudgesTheTracksOfTheFile(t *testing.T) {
	t.Parallel()

	audioFR, err := hd(t).WithLanguages([]string{"fr"}, false)
	if err != nil {
		t.Fatal(err)
	}
	subsFR, err := hd(t).WithSubtitleLanguages([]string{"fr"})
	if err != nil {
		t.Fatal(err)
	}
	both, err := audioFR.WithSubtitleLanguages([]string{"fr"})
	if err != nil {
		t.Fatal(err)
	}

	release := func(audio, subs []string) core.ReleaseInfo {
		return core.ReleaseInfo{Source: core.SourceWebDL, Resolution: 1080, Revision: 1, Languages: audio, SubtitleLanguages: subs}
	}
	held := func(audio, subs []string) *core.HeldFile {
		return &core.HeldFile{Quality: core.QualityWebDL1080p, Revision: 1, Languages: audio, SubtitleLanguages: subs}
	}
	fr, en := []string{"fr"}, []string{"en"}

	tests := []struct {
		name        string
		profile     core.QualityProfile
		held        *core.HeldFile
		release     core.ReleaseInfo
		wantUpgrade bool
		wantMatch   core.LanguageMatch
	}{
		{
			name:    "a MULTi file whose tracks hold no French is not in the wanted language",
			profile: audioFR, held: held(en, nil), release: release(fr, nil), wantUpgrade: true, wantMatch: core.LanguageWanted,
		},
		{
			name:    "VOSTFR held, a VF comes out: upgrade",
			profile: audioFR, held: held(nil, fr), release: release(fr, nil), wantUpgrade: true, wantMatch: core.LanguageWanted,
		},
		{
			name:    "a file whose tracks hold French is not replaced for nothing",
			profile: audioFR, held: held(fr, nil), release: release(fr, nil), wantMatch: core.LanguageWanted,
		},
		{
			name:    "a VOSTFR release is no French audio",
			profile: audioFR, held: nil, release: release(nil, fr), wantMatch: core.LanguageOther,
		},
		{
			name:    "a profile after subtitles is content with VOSTFR",
			profile: subsFR, held: nil, release: release(nil, fr), wantMatch: core.LanguageWanted,
		},
		{
			name:    "a profile after subtitles replaces a file without them",
			profile: subsFR, held: held(en, nil), release: release(en, fr), wantUpgrade: true, wantMatch: core.LanguageWanted,
		},
		{
			name:    "a profile after both needs both",
			profile: both, held: nil, release: release(fr, nil), wantMatch: core.LanguageOther,
		},
		{
			name:    "a profile after both is met by both",
			profile: both, held: nil, release: release(fr, fr), wantMatch: core.LanguageWanted,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := core.Decide(core.Target{Profile: tt.profile, Held: tt.held, OriginalLanguage: "ja"}, tt.release)
			if got.Upgrade != tt.wantUpgrade || got.Language != tt.wantMatch {
				t.Errorf("Upgrade = %v, Language = %q; want %v, %q (rejections %v)",
					got.Upgrade, got.Language, tt.wantUpgrade, tt.wantMatch, got.Rejections)
			}
		})
	}
}

func TestLanguageFromTag(t *testing.T) {
	t.Parallel()

	tests := []struct {
		tag  string
		want string
		ok   bool
	}{
		{"fra", "fr", true},
		{"fre", "fr", true},
		{"FR", "fr", true},
		{"fr-CA", "fr", true},
		{"eng", "en", true},
		{"jpn", "ja", true},
		{"und", "", false},
		{"zxx", "", false},
		{"", "", false},
		{"mis", "", false},
	}
	for _, tt := range tests {
		got, ok := core.LanguageFromTag(tt.tag)
		if got != tt.want || ok != tt.ok {
			t.Errorf("LanguageFromTag(%q) = %q, %v; want %q, %v", tt.tag, got, ok, tt.want, tt.ok)
		}
	}
}
