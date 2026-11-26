package core_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/Tsuky44/sorraa/internal/core"
)

func TestQualityOf(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		source     core.Source
		resolution int
		remux      bool
		want       core.Quality
	}{
		{name: "a 1080p Blu-ray encode", source: core.SourceBluray, resolution: 1080, want: core.QualityBluray1080p},
		{name: "a 1080p remux", source: core.SourceBluray, resolution: 1080, remux: true, want: core.QualityRemux1080p},
		{name: "a 2160p remux", source: core.SourceBluray, resolution: 2160, remux: true, want: core.QualityRemux2160p},
		{name: "a remux that does not say its resolution", source: core.SourceBluray, remux: true, want: core.QualityRemux1080p},
		{name: "a Blu-ray rip that does not say its resolution", source: core.SourceBluray, want: core.QualityBluray480p},
		{name: "a 576p Blu-ray rip is standard definition", source: core.SourceBluray, resolution: 576, want: core.QualityBluray480p},
		{name: "a 720p web download", source: core.SourceWebDL, resolution: 720, want: core.QualityWebDL720p},
		{name: "a web download that does not say its resolution", source: core.SourceWebDL, want: core.QualityWebDL480p},
		{name: "a 2160p web rip", source: core.SourceWebRip, resolution: 2160, want: core.QualityWebRip2160p},
		{name: "a 1080p web rip", source: core.SourceWebRip, resolution: 1080, want: core.QualityWebRip1080p},
		{name: "a TV capture that does not say its resolution", source: core.SourceTV, want: core.QualitySDTV},
		{name: "a 720p TV capture", source: core.SourceTV, resolution: 720, want: core.QualityHDTV720p},
		{name: "a 1080i TV capture", source: core.SourceTV, resolution: 1080, want: core.QualityHDTV1080p},
		{name: "an 8K TV capture counts with the 2160p ones", source: core.SourceTV, resolution: 4320, want: core.QualityHDTV2160p},
		{name: "a DVD", source: core.SourceDVD, want: core.QualityDVD},
		{name: "an upscaled DVD is still a DVD", source: core.SourceDVD, resolution: 1080, want: core.QualityDVD},
		{name: "a cam, whatever its resolution", source: core.SourceCam, resolution: 1080, want: core.QualityCam},
		{name: "a telesync", source: core.SourceTelesync, want: core.QualityTelesync},
		{name: "a telecine", source: core.SourceTelecine, want: core.QualityTelecine},
		{name: "a screener", source: core.SourceScreener, want: core.QualityScreener},
		{name: "a resolution without a source says too little", resolution: 1080, want: core.QualityUnknown},
		{name: "nothing known", want: core.QualityUnknown},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := core.QualityOf(tt.source, tt.resolution, tt.remux); got != tt.want {
				t.Errorf("QualityOf(%q, %d, %v) = %q, want %q", tt.source, tt.resolution, tt.remux, got, tt.want)
			}
		})
	}
}

func TestQualityDefinitionsCoverEveryQualityOnce(t *testing.T) {
	t.Parallel()

	seen := map[core.Quality]bool{}
	for _, definition := range core.QualityDefinitions() {
		if seen[definition.Quality] || definition.Name == "" || !definition.Quality.Valid() {
			t.Errorf("definition %+v is listed twice, unnamed or unknown", definition)
		}
		seen[definition.Quality] = true
	}
	for _, quality := range []core.Quality{core.QualityUnknown, core.QualityCam, core.QualityRemux2160p, core.QualityWebDL1080p} {
		if !seen[quality] {
			t.Errorf("quality %q has no definition", quality)
		}
	}
	if core.Quality("vhs").Valid() {
		t.Error(`Quality("vhs").Valid() = true`)
	}
}

func hd(t *testing.T) core.QualityProfile {
	t.Helper()

	profile, err := core.NewQualityProfile(" HD ",
		[]core.Quality{core.QualityBluray1080p, core.QualityWebDL1080p, core.QualityHDTV1080p, core.QualityWebDL720p},
		core.QualityWebDL1080p, true, []core.MediaKind{core.MediaKindSeries, core.MediaKindMovie})
	if err != nil {
		t.Fatal(err)
	}

	return profile
}

func TestNewQualityProfile(t *testing.T) {
	t.Parallel()

	profile := hd(t)
	if profile.Name != "HD" || !slices.Equal(profile.DefaultFor, []core.MediaKind{core.MediaKindMovie, core.MediaKindSeries}) {
		t.Errorf("NewQualityProfile() = %+v, want the name trimmed and the kinds sorted", profile)
	}

	// Without a cutoff, the most wanted quality is the one to reach.
	best, err := core.NewQualityProfile("Best", []core.Quality{core.QualityWebDL720p, core.QualitySDTV}, "", false, nil)
	if err != nil || best.Cutoff != core.QualityWebDL720p || best.DefaultFor == nil {
		t.Errorf("NewQualityProfile() without cutoff = %+v, %v", best, err)
	}

	tests := []struct {
		name      string
		profile   string
		qualities []core.Quality
		cutoff    core.Quality
		kinds     []core.MediaKind
	}{
		{name: "no name", profile: "  ", qualities: []core.Quality{core.QualityDVD}},
		{name: "a name too long", profile: string(make([]byte, 101)), qualities: []core.Quality{core.QualityDVD}},
		{name: "no quality", profile: "Empty"},
		{name: "an unknown quality", profile: "VHS", qualities: []core.Quality{"vhs"}},
		{name: "a quality listed twice", profile: "Twice", qualities: []core.Quality{core.QualityDVD, core.QualityDVD}},
		{name: "a cutoff that is not accepted", profile: "Cutoff", qualities: []core.Quality{core.QualityDVD}, cutoff: core.QualitySDTV},
		{name: "an unknown kind", profile: "Kind", qualities: []core.Quality{core.QualityDVD}, kinds: []core.MediaKind{"book"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if _, err := core.NewQualityProfile(tt.profile, tt.qualities, tt.cutoff, true, tt.kinds); !errors.Is(err, core.ErrInvalid) {
				t.Errorf("NewQualityProfile() error = %v, want %v", err, core.ErrInvalid)
			}
		})
	}
}

func TestQualityProfileWantsUpgrade(t *testing.T) {
	t.Parallel()

	frozen := hd(t)
	frozen.UpgradesAllowed = false

	tests := []struct {
		name      string
		profile   core.QualityProfile
		current   core.Quality
		candidate core.Quality
		want      bool
	}{
		{name: "a better quality below the cutoff", profile: hd(t), current: core.QualityWebDL720p, candidate: core.QualityHDTV1080p, want: true},
		{name: "a jump over the cutoff", profile: hd(t), current: core.QualityHDTV1080p, candidate: core.QualityBluray1080p, want: true},
		{name: "the same quality", profile: hd(t), current: core.QualityWebDL720p, candidate: core.QualityWebDL720p},
		{name: "a worse quality", profile: hd(t), current: core.QualityHDTV1080p, candidate: core.QualityWebDL720p},
		{name: "the cutoff is reached", profile: hd(t), current: core.QualityWebDL1080p, candidate: core.QualityBluray1080p},
		{name: "a quality the profile does not accept", profile: hd(t), current: core.QualityWebDL720p, candidate: core.QualityRemux1080p},
		{name: "what is held is not accepted: anything accepted is better", profile: hd(t), current: core.QualityDVD, candidate: core.QualityWebDL720p, want: true},
		{name: "upgrades are not allowed", profile: frozen, current: core.QualityWebDL720p, candidate: core.QualityBluray1080p},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := tt.profile.WantsUpgrade(tt.current, tt.candidate); got != tt.want {
				t.Errorf("WantsUpgrade(%q, %q) = %v, want %v", tt.current, tt.candidate, got, tt.want)
			}
		})
	}

	profile := hd(t)
	if !profile.Accepts(core.QualityHDTV1080p) || profile.Accepts(core.QualityDVD) {
		t.Error("Accepts() does not follow the list of qualities")
	}
	if !profile.CutoffMet(core.QualityBluray1080p) || !profile.CutoffMet(core.QualityWebDL1080p) || profile.CutoffMet(core.QualityHDTV1080p) {
		t.Error("CutoffMet() does not follow the cutoff")
	}
}

func TestMediaWithProfilesResolvesTheProfileOfEachVersion(t *testing.T) {
	t.Parallel()

	profiles := []core.QualityProfile{
		{ID: 1, DefaultFor: []core.MediaKind{core.MediaKindMovie}},
		{ID: 2, DefaultFor: []core.MediaKind{}},
	}
	versions := []core.Version{{ID: 10, Name: "Default"}, {ID: 11, Name: "4K", QualityProfileID: 2}}

	tests := []struct {
		name string
		kind core.MediaKind
		want []int64
	}{
		{name: "a film follows the default of films unless a version has its own", kind: core.MediaKindMovie, want: []int64{1, 2}},
		{name: "a series has no default: only its own profile applies", kind: core.MediaKindSeries, want: []int64{0, 2}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			media := core.Media{Kind: tt.kind, Versions: versions}
			got := media.WithProfiles(profiles)
			for i, version := range got.Versions {
				if version.EffectiveQualityProfileID != tt.want[i] {
					t.Errorf("version %q uses profile %d, want %d", version.Name, version.EffectiveQualityProfileID, tt.want[i])
				}
			}
			if media.Versions[0].EffectiveQualityProfileID != 0 || !got.HasVersion(11) || got.HasVersion(12) {
				t.Error("WithProfiles() changed the media it was called on, or HasVersion() is wrong")
			}
		})
	}
}

func TestQualitySourceAndResolution(t *testing.T) {
	t.Parallel()

	tests := []struct {
		quality core.Quality
		source  core.Source
		res     int
		remux   bool
	}{
		{core.QualityBluray1080p, core.SourceBluray, 1080, false},
		{core.QualityRemux2160p, core.SourceBluray, 2160, true},
		{core.QualityWebDL720p, core.SourceWebDL, 720, false},
		{core.QualityWebRip480p, core.SourceWebRip, 480, false},
		{core.QualityHDTV1080p, core.SourceTV, 1080, false},
		{core.QualityDVD, core.SourceDVD, 480, false},
		{core.QualityUnknown, "", 0, false},
	}
	for _, tt := range tests {
		t.Run(string(tt.quality), func(t *testing.T) {
			t.Parallel()
			src, res, remux := tt.quality.SourceAndResolution()
			if src != tt.source || res != tt.res || remux != tt.remux {
				t.Errorf("(%s).SourceAndResolution() = (%q, %d, %v); want (%q, %d, %v)",
					tt.quality, src, res, remux, tt.source, tt.res, tt.remux)
			}
		})
	}
}
