package core_test

import (
	"reflect"
	"testing"

	"github.com/Tsuky44/sorraa/internal/core"
)

func TestDecide(t *testing.T) {
	t.Parallel()

	// Accepted, most wanted first; the cutoff is WEB-DL 1080p.
	profile := hd(t)
	frozen := hd(t)
	frozen.UpgradesAllowed = false

	webdl1080 := core.ReleaseInfo{Source: core.SourceWebDL, Resolution: 1080, Revision: 1}
	bluray1080 := core.ReleaseInfo{Source: core.SourceBluray, Resolution: 1080, Revision: 1}
	webdl720 := core.ReleaseInfo{Source: core.SourceWebDL, Resolution: 720, Revision: 1}
	proper720 := core.ReleaseInfo{Source: core.SourceWebDL, Resolution: 720, Revision: 2, Proper: true}
	dvd := core.ReleaseInfo{Source: core.SourceDVD, Revision: 1}
	unknown := core.ReleaseInfo{Resolution: 1080, Revision: 1}

	held := func(quality core.Quality, revision int) *core.HeldFile {
		return &core.HeldFile{Quality: quality, Revision: revision}
	}

	tests := []struct {
		name    string
		profile core.QualityProfile
		release core.ReleaseInfo
		held    *core.HeldFile
		want    core.Decision
	}{
		{
			name: "an accepted quality when nothing is held", profile: profile, release: webdl1080,
			want: core.Decision{Accepted: true, Quality: core.QualityWebDL1080p, QualityRank: 2, QualityCount: 4, Revision: 1},
		},
		{
			name: "the most wanted quality ranks first", profile: profile, release: bluray1080,
			want: core.Decision{Accepted: true, Quality: core.QualityBluray1080p, QualityRank: 1, QualityCount: 4, Revision: 1},
		},
		{
			name: "a quality the profile does not accept", profile: profile, release: dvd,
			want: core.Decision{
				Quality: core.QualityDVD, QualityCount: 4, Revision: 1,
				Rejections: []core.Rejection{{Reason: core.RejectQualityNotAccepted, Quality: core.QualityDVD}},
			},
		},
		{
			name: "a name that does not say its source", profile: profile, release: unknown,
			want: core.Decision{
				Quality: core.QualityUnknown, QualityCount: 4, Revision: 1,
				Rejections: []core.Rejection{{Reason: core.RejectQualityNotAccepted, Quality: core.QualityUnknown}},
			},
		},
		{
			name: "a better quality than the one held, below the cutoff", profile: profile, release: webdl1080, held: held(core.QualityWebDL720p, 1),
			want: core.Decision{Accepted: true, Upgrade: true, Quality: core.QualityWebDL1080p, QualityRank: 2, QualityCount: 4, Revision: 1},
		},
		{
			name: "the cutoff is already met", profile: profile, release: bluray1080, held: held(core.QualityWebDL1080p, 1),
			want: core.Decision{
				Quality: core.QualityBluray1080p, QualityRank: 1, QualityCount: 4, Revision: 1,
				Rejections: []core.Rejection{{Reason: core.RejectCutoffMet, Quality: core.QualityWebDL1080p, Cutoff: core.QualityWebDL1080p}},
			},
		},
		{
			name: "a worse quality than the one held", profile: profile, release: webdl720, held: held(core.QualityHDTV1080p, 1),
			want: core.Decision{
				Quality: core.QualityWebDL720p, QualityRank: 4, QualityCount: 4, Revision: 1,
				Rejections: []core.Rejection{{Reason: core.RejectNotAnUpgrade, Quality: core.QualityHDTV1080p}},
			},
		},
		{
			name: "the same quality again", profile: profile, release: webdl720, held: held(core.QualityWebDL720p, 1),
			want: core.Decision{
				Quality: core.QualityWebDL720p, QualityRank: 4, QualityCount: 4, Revision: 1,
				Rejections: []core.Rejection{{Reason: core.RejectNotAnUpgrade, Quality: core.QualityWebDL720p}},
			},
		},
		{
			name: "a proper of the quality held replaces it", profile: profile, release: proper720, held: held(core.QualityWebDL720p, 1),
			want: core.Decision{Accepted: true, Upgrade: true, Quality: core.QualityWebDL720p, QualityRank: 4, QualityCount: 4, Revision: 2},
		},
		{
			name: "upgrades are not allowed", profile: frozen, release: webdl1080, held: held(core.QualityWebDL720p, 1),
			want: core.Decision{
				Quality: core.QualityWebDL1080p, QualityRank: 2, QualityCount: 4, Revision: 1,
				Rejections: []core.Rejection{{Reason: core.RejectUpgradesNotAllowed, Quality: core.QualityWebDL720p}},
			},
		},
		{
			name: "every reason is given, not only the first", profile: frozen, release: dvd, held: held(core.QualityWebDL1080p, 1),
			want: core.Decision{
				Quality: core.QualityDVD, QualityCount: 4, Revision: 1,
				Rejections: []core.Rejection{
					{Reason: core.RejectQualityNotAccepted, Quality: core.QualityDVD},
					{Reason: core.RejectUpgradesNotAllowed, Quality: core.QualityWebDL1080p},
				},
			},
		},
		{
			name: "what is held is not accepted by the profile: anything accepted replaces it", profile: profile, release: webdl720, held: held(core.QualityDVD, 1),
			want: core.Decision{Accepted: true, Upgrade: true, Quality: core.QualityWebDL720p, QualityRank: 4, QualityCount: 4, Revision: 1},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := core.Decide(core.Target{Profile: tt.profile, Held: tt.held}, tt.release); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Decide() =\n%+v\nwant\n%+v", got, tt.want)
			}
		})
	}
}

func TestDecideOnLanguage(t *testing.T) {
	t.Parallel()

	// HD wants French; the cutoff is WEB-DL 1080p.
	profile := hd(t)
	profile.Languages = []string{"fr"}

	release := func(resolution int, languages ...string) core.ReleaseInfo {
		return core.ReleaseInfo{Source: core.SourceWebDL, Resolution: resolution, Revision: 1, Languages: languages}
	}
	held := func(quality core.Quality, languages ...string) *core.HeldFile {
		return &core.HeldFile{Quality: quality, Revision: 1, Languages: languages}
	}

	tests := []struct {
		name       string
		release    core.ReleaseInfo
		held       *core.HeldFile
		wantAccept bool
		wantMatch  core.LanguageMatch
		wantReason []core.RejectionReason
	}{
		{name: "nothing held: a release in another language is taken while waiting", release: release(1080, "en"), wantAccept: true, wantMatch: core.LanguageOther},
		{name: "nothing held: a release that states no language is taken too", release: release(1080), wantAccept: true, wantMatch: core.LanguageOther},
		{name: "nothing held: the wanted language", release: release(1080, "fr"), wantAccept: true, wantMatch: core.LanguageWanted},
		{
			name:    "the wanted language replaces a file in another one, even past the cutoff",
			release: release(1080, "fr"), held: held(core.QualityBluray1080p, "en"), wantAccept: true, wantMatch: core.LanguageWanted,
		},
		{
			name:    "several audio tracks, the wanted one among them, count as the wanted language",
			release: release(720, "fr", "multi"), held: held(core.QualityWebDL1080p), wantAccept: true, wantMatch: core.LanguageWanted,
		},
		{
			name:    "a better quality that loses the wanted language is refused",
			release: release(1080, "en"), held: held(core.QualityWebDL720p, "fr"), wantMatch: core.LanguageOther,
			wantReason: []core.RejectionReason{core.RejectLanguageNotWanted},
		},
		{
			name:    "both in the wanted language: the quality decides",
			release: release(1080, "fr"), held: held(core.QualityWebDL720p, "fr"), wantAccept: true, wantMatch: core.LanguageWanted,
		},
		{
			name:    "both in the wanted language and the cutoff is met",
			release: release(1080, "fr"), held: held(core.QualityWebDL1080p, "fr"), wantMatch: core.LanguageWanted,
			wantReason: []core.RejectionReason{core.RejectCutoffMet},
		},
		{
			name:    "neither in the wanted language: the quality decides",
			release: release(1080, "en"), held: held(core.QualityWebDL720p, "en"), wantAccept: true, wantMatch: core.LanguageOther,
		},
		{
			name:    "the wanted language in a quality the profile does not accept is still refused",
			release: release(480, "fr"), held: held(core.QualityWebDL720p, "en"), wantMatch: core.LanguageWanted,
			wantReason: []core.RejectionReason{core.RejectQualityNotAccepted},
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
			if got.Accepted != tt.wantAccept || got.Language != tt.wantMatch || !reflect.DeepEqual(reasons, tt.wantReason) {
				t.Errorf("Decide() accepted = %v, language = %q, reasons = %v; want %v, %q, %v",
					got.Accepted, got.Language, reasons, tt.wantAccept, tt.wantMatch, tt.wantReason)
			}
		})
	}

	// A profile without a wanted language does not look at languages.
	if got := core.Decide(core.Target{Profile: hd(t), Held: held(core.QualityWebDL720p, "fr")}, release(1080, "en")); !got.Accepted || got.Language != "" {
		t.Errorf("without a wanted language, Decide() = %+v", got)
	}
}

func TestQualityProfileLanguages(t *testing.T) {
	t.Parallel()

	profile := hd(t)
	got, err := profile.WithLanguages([]string{" FR ", "en", "fr"}, false)
	if err != nil || !reflect.DeepEqual(got.Languages, []string{"fr", "en"}) {
		t.Errorf("WithLanguages() = %v, %v; want [fr en]", got.Languages, err)
	}
	if none, err := profile.WithLanguages(nil, false); err != nil || none.Languages == nil || len(none.Languages) != 0 {
		t.Errorf("WithLanguages(nil) = %v, %v; want an empty list", none.Languages, err)
	}
	for _, bad := range [][]string{{"french"}, {"f1"}, {""}, {"multi"}} {
		if _, err := profile.WithLanguages(bad, false); err == nil {
			t.Errorf("WithLanguages(%v) error = nil", bad)
		}
	}
}

func TestDecideWhenTheWantedLanguageIsRequired(t *testing.T) {
	t.Parallel()

	// HD wants French and takes nothing else while waiting for it.
	profile, err := hd(t).WithLanguages([]string{"fr"}, true)
	if err != nil {
		t.Fatal(err)
	}
	english := core.ReleaseInfo{Source: core.SourceWebDL, Resolution: 1080, Revision: 1, Languages: []string{"en"}}
	silent := core.ReleaseInfo{Source: core.SourceWebDL, Resolution: 1080, Revision: 1}
	french := core.ReleaseInfo{Source: core.SourceWebDL, Resolution: 720, Revision: 1, Languages: []string{"fr"}}
	multi := core.ReleaseInfo{Source: core.SourceWebDL, Resolution: 720, Revision: 1, Languages: []string{"fr", "multi"}}

	tests := []struct {
		name       string
		release    core.ReleaseInfo
		held       *core.HeldFile
		wantAccept bool
		wantReason []core.RejectionReason
	}{
		{name: "another language is not taken, even when nothing is held", release: english, wantReason: []core.RejectionReason{core.RejectLanguageRequired}},
		{name: "a release that states no language is not taken either", release: silent, wantReason: []core.RejectionReason{core.RejectLanguageRequired}},
		{name: "the wanted language is taken", release: french, wantAccept: true},
		{name: "several audio tracks, the wanted one among them, are taken", release: multi, wantAccept: true},
		{
			name:    "over a file in the wanted language, only the requirement is reported",
			release: english, held: &core.HeldFile{Quality: core.QualityWebDL720p, Revision: 1, Languages: []string{"fr"}},
			wantReason: []core.RejectionReason{core.RejectLanguageRequired},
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
			if got.Accepted != tt.wantAccept || !reflect.DeepEqual(reasons, tt.wantReason) {
				t.Errorf("Decide() accepted = %v, reasons = %v; want %v, %v", got.Accepted, reasons, tt.wantAccept, tt.wantReason)
			}
		})
	}

	// Requiring a language without naming one means nothing.
	if _, err := hd(t).WithLanguages(nil, true); err == nil {
		t.Error("WithLanguages(nil, true) error = nil")
	}
}

func TestDecideAssumesTheOriginalLanguageOfTheTitle(t *testing.T) {
	t.Parallel()

	profile, err := hd(t).WithLanguages([]string{"fr"}, true)
	if err != nil {
		t.Fatal(err)
	}
	silent := core.ReleaseInfo{Source: core.SourceWebDL, Resolution: 1080, Revision: 1}
	english := core.ReleaseInfo{Source: core.SourceWebDL, Resolution: 1080, Revision: 1, Languages: []string{"en"}}
	heldSilent := &core.HeldFile{Quality: core.QualityWebDL720p, Revision: 1}

	tests := []struct {
		name       string
		release    core.ReleaseInfo
		held       *core.HeldFile
		original   string
		wantAccept bool
		wantMatch  core.LanguageMatch
	}{
		{name: "a silent release of a French title is in French", release: silent, original: "fr", wantAccept: true, wantMatch: core.LanguageWanted},
		{name: "a silent release of an English title is not", release: silent, original: "en", wantMatch: core.LanguageOther},
		{name: "a silent release of a title of unknown language is not", release: silent, wantMatch: core.LanguageOther},
		{name: "what the name states wins over the original language", release: english, original: "fr", wantMatch: core.LanguageOther},
		{
			// Both are in French: the quality decides, and it is better.
			name: "a silent held file of a French title is in French too", release: silent, held: heldSilent, original: "fr",
			wantAccept: true, wantMatch: core.LanguageWanted,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := core.Decide(core.Target{Profile: profile, Held: tt.held, OriginalLanguage: tt.original}, tt.release)
			if got.Accepted != tt.wantAccept || got.Language != tt.wantMatch {
				t.Errorf("Decide() accepted = %v, language = %q; want %v, %q (%+v)", got.Accepted, got.Language, tt.wantAccept, tt.wantMatch, got.Rejections)
			}
		})
	}
}

func TestDecideScoresCustomFormats(t *testing.T) {
	t.Parallel()

	x265 := format(t, core.Condition{Kind: core.ConditionVideoCodec, Value: "h265"})
	x265.ID, x265.Name = 1, "x265"
	flux := format(t, core.Condition{Kind: core.ConditionGroup, Value: "flux"})
	flux.ID, flux.Name = 2, "FLUX"
	cam := format(t, core.Condition{Kind: core.ConditionName, Value: `\bhdcam\b`})
	cam.ID, cam.Name = 3, "Forbidden words"
	unscored := format(t, core.Condition{Kind: core.ConditionSource, Value: "webdl"})
	unscored.ID, unscored.Name = 4, "Web"
	formats := []core.CustomFormat{x265, flux, cam, unscored}

	profile, err := hd(t).WithFormatScores(map[int64]int{1: 50, 2: 100, 3: -1000}, 0)
	if err != nil {
		t.Fatal(err)
	}

	release := func(name, codec, group string) core.ReleaseInfo {
		return core.ReleaseInfo{Name: name, Source: core.SourceWebDL, Resolution: 720, VideoCodec: codec, Group: group, Revision: 1}
	}
	both := release("Show.S01E01.720p.WEB-DL.H.265-FLUX", "h265", "FLUX")
	plain := release("Show.S01E01.720p.WEB-DL.H.264-GRP", "h264", "GRP")
	forbidden := release("Show.S01E01.720p.WEB-DL.HDCAM.H.265-GRP", "h265", "GRP")

	got := core.Decide(core.Target{Profile: profile, Formats: formats}, both)
	// A format the profile gives no score to is not reported.
	wantFormats := []core.FormatMatch{{ID: 1, Name: "x265", Score: 50}, {ID: 2, Name: "FLUX", Score: 100}}
	if !got.Accepted || got.FormatScore != 150 || !reflect.DeepEqual(got.Formats, wantFormats) {
		t.Errorf("Decide() = %+v, want accepted with a score of 150 from %+v", got, wantFormats)
	}

	got = core.Decide(core.Target{Profile: profile, Formats: formats}, forbidden)
	wantRejections := []core.Rejection{{Reason: core.RejectFormatScoreTooLow, Score: -950, Minimum: 0}}
	if got.Accepted || got.FormatScore != -950 || !reflect.DeepEqual(got.Rejections, wantRejections) {
		t.Errorf("Decide(forbidden words) = %+v, want rejected for %+v", got, wantRejections)
	}

	held := func(score int) *core.HeldFile {
		return &core.HeldFile{Quality: core.QualityWebDL720p, Revision: 1, FormatScore: score}
	}
	tests := []struct {
		name       string
		release    core.ReleaseInfo
		held       *core.HeldFile
		wantAccept bool
	}{
		{name: "the same quality with a better score replaces the file", release: both, held: held(0), wantAccept: true},
		{name: "the same quality with the same score does not", release: both, held: held(150)},
		{name: "the same quality with a worse score does not", release: plain, held: held(50)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := core.Decide(core.Target{Profile: profile, Formats: formats, Held: tt.held}, tt.release); got.Accepted != tt.wantAccept {
				t.Errorf("Decide() = %+v, want accepted = %v", got, tt.wantAccept)
			}
		})
	}

	if _, err := hd(t).WithFormatScores(map[int64]int{1: 2_000_000}, 0); err == nil {
		t.Error("WithFormatScores(huge score) error = nil")
	}
}
