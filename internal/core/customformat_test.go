package core_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/Tsuky44/sorraa/internal/core"
)

func format(t *testing.T, conditions ...core.Condition) core.CustomFormat {
	t.Helper()

	f, err := core.NewCustomFormat("Format", conditions)
	if err != nil {
		t.Fatalf("NewCustomFormat() error = %v", err)
	}

	return f
}

func TestCustomFormatMatches(t *testing.T) {
	t.Parallel()

	release := core.ReleaseInfo{
		Name:   "Show.S01E01.MULTi.2160p.WEB-DL.DDP5.1.DV.HDR.H.265-FLUX",
		Source: core.SourceWebDL, Resolution: 2160, VideoCodec: "h265", AudioCodec: "eac3",
		HDR: []string{"dv", "hdr10"}, Languages: []string{"multi"}, Group: "FLUX", Revision: 1,
	}
	remux := core.ReleaseInfo{Name: "Film.2020.1080p.BluRay.REMUX.AVC-GRP", Source: core.SourceBluray, Remux: true, Resolution: 1080}
	light := core.ReleaseInfo{Name: "Film.2020.FRENCH.1080p.HDLight.x264-GRP", Source: core.SourceBluray, Light: true, Resolution: 1080}

	tests := []struct {
		name    string
		format  core.CustomFormat
		release core.ReleaseInfo
		want    bool
	}{
		{name: "a codec", format: format(t, core.Condition{Kind: core.ConditionVideoCodec, Value: "H265"}), release: release, want: true},
		{name: "another codec", format: format(t, core.Condition{Kind: core.ConditionVideoCodec, Value: "av1"}), release: release},
		{name: "a source", format: format(t, core.Condition{Kind: core.ConditionSource, Value: "webdl"}), release: release, want: true},
		{name: "a remux", format: format(t, core.Condition{Kind: core.ConditionSource, Value: "remux"}), release: remux, want: true},
		{name: "a remux is asked and the release is not one", format: format(t, core.Condition{Kind: core.ConditionSource, Value: "remux"}), release: release},
		{name: "a light encode", format: format(t, core.Condition{Kind: core.ConditionSource, Value: "light"}), release: light, want: true},
		{name: "a light encode is asked and the release is a remux", format: format(t, core.Condition{Kind: core.ConditionSource, Value: "light"}), release: remux},
		{name: "a light encode is still a Bluray", format: format(t, core.Condition{Kind: core.ConditionSource, Value: "bluray"}), release: light, want: true},
		{name: "a resolution", format: format(t, core.Condition{Kind: core.ConditionResolution, Value: "2160"}), release: release, want: true},
		{name: "an HDR format among several", format: format(t, core.Condition{Kind: core.ConditionHDR, Value: "dv"}), release: release, want: true},
		{name: "a language", format: format(t, core.Condition{Kind: core.ConditionLanguage, Value: "multi"}), release: release, want: true},
		{name: "a group, whatever its case", format: format(t, core.Condition{Kind: core.ConditionGroup, Value: "flux"}), release: release, want: true},
		{name: "a word of the name", format: format(t, core.Condition{Kind: core.ConditionName, Value: `\bddp5\.1\b`}), release: release, want: true},
		{name: "a word the name does not have", format: format(t, core.Condition{Kind: core.ConditionName, Value: `\bhdcam\b`}), release: release},
		{
			name: "one of two values of the same kind is enough",
			format: format(t,
				core.Condition{Kind: core.ConditionGroup, Value: "NTb"},
				core.Condition{Kind: core.ConditionGroup, Value: "FLUX"},
			),
			release: release, want: true,
		},
		{
			name: "every kind must hold",
			format: format(t,
				core.Condition{Kind: core.ConditionSource, Value: "webdl"},
				core.Condition{Kind: core.ConditionVideoCodec, Value: "h264"},
			),
			release: release,
		},
		{name: "a negated condition holds when the value is absent", format: format(t, core.Condition{Kind: core.ConditionGroup, Value: "EVO", Negate: true}), release: release, want: true},
		{name: "a negated condition fails when the value is there", format: format(t, core.Condition{Kind: core.ConditionHDR, Value: "dv", Negate: true}), release: release},
		{
			name: "a value wanted and another refused, of the same kind",
			format: format(t,
				core.Condition{Kind: core.ConditionHDR, Value: "hdr10"},
				core.Condition{Kind: core.ConditionHDR, Value: "dv", Negate: true},
			),
			release: release,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := tt.format.Matches(tt.release); got != tt.want {
				t.Errorf("Matches() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestNewCustomFormat(t *testing.T) {
	t.Parallel()

	got, err := core.NewCustomFormat("  x265  ", []core.Condition{{Kind: core.ConditionVideoCodec, Value: " H265 "}})
	if err != nil || got.Name != "x265" || got.Conditions[0].Value != "h265" {
		t.Errorf("NewCustomFormat() = %+v, %v; want the name trimmed and the value in lower case", got, err)
	}
	// A pattern keeps its case: it is matched whatever the case anyway.
	if got, err := core.NewCustomFormat("Words", []core.Condition{{Kind: core.ConditionName, Value: `\bHDCAM\b`}}); err != nil || got.Conditions[0].Value != `\bHDCAM\b` {
		t.Errorf("NewCustomFormat(pattern) = %+v, %v", got, err)
	}

	codec := core.Condition{Kind: core.ConditionVideoCodec, Value: "h265"}
	tests := []struct {
		name       string
		format     string
		conditions []core.Condition
	}{
		{name: "no name", format: " ", conditions: []core.Condition{codec}},
		{name: "a name too long", format: strings.Repeat("x", 101), conditions: []core.Condition{codec}},
		{name: "no condition", format: "Empty"},
		{name: "an unknown kind", format: "Kind", conditions: []core.Condition{{Kind: "colour", Value: "red"}}},
		{name: "an empty value", format: "Value", conditions: []core.Condition{{Kind: core.ConditionGroup, Value: " "}}},
		{name: "a resolution that is not a number", format: "Res", conditions: []core.Condition{{Kind: core.ConditionResolution, Value: "1080p"}}},
		{name: "a pattern that does not compile", format: "Pattern", conditions: []core.Condition{{Kind: core.ConditionName, Value: `(`}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if _, err := core.NewCustomFormat(tt.format, tt.conditions); !errors.Is(err, core.ErrInvalid) {
				t.Errorf("NewCustomFormat() error = %v, want %v", err, core.ErrInvalid)
			}
		})
	}
}
