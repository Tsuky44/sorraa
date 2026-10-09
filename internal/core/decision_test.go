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

			if got := core.Decide(tt.profile, tt.release, tt.held); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Decide() =\n%+v\nwant\n%+v", got, tt.want)
			}
		})
	}
}
