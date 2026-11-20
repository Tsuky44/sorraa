package core

import (
	"testing"
	"time"
)

func TestDelayUntil(t *testing.T) {
	noon := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	profile := QualityProfile{
		Qualities: []Quality{QualityBluray1080p, QualityWebDL1080p, QualityWebDL720p}, Cutoff: QualityBluray1080p,
		Languages: []string{"fr"}, DelayHours: 24,
	}
	other := DelayCandidate{Decision: Decision{Quality: QualityWebDL720p, Language: LanguageOther}, PublishedAt: noon.Add(-2 * time.Hour)}
	cutoffOther := DelayCandidate{Decision: Decision{Quality: QualityBluray1080p, Language: LanguageOther}, PublishedAt: noon.Add(-time.Hour)}
	cutoffWanted := DelayCandidate{Decision: Decision{Quality: QualityBluray1080p, Language: LanguageWanted}, PublishedAt: noon.Add(-time.Hour)}
	belowCutoffWanted := DelayCandidate{Decision: Decision{Quality: QualityWebDL720p, Language: LanguageWanted}, PublishedAt: noon.Add(-time.Hour)}
	old := DelayCandidate{Decision: Decision{Quality: QualityWebDL720p, Language: LanguageOther}, PublishedAt: noon.Add(-25 * time.Hour)}

	tests := []struct {
		name       string
		profile    QualityProfile
		candidates []DelayCandidate
		firstSeen  time.Time
		want       time.Time
	}{
		{"no delay takes at once", func() QualityProfile { p := profile; p.DelayHours = 0; return p }(), []DelayCandidate{other}, time.Time{}, time.Time{}},
		{"no candidate", profile, nil, time.Time{}, time.Time{}},
		{"fresh release is held until the delay from its publication", profile, []DelayCandidate{other}, time.Time{}, noon.Add(22 * time.Hour)},
		{"deadline counts from the oldest release", profile, []DelayCandidate{cutoffOther, other}, time.Time{}, noon.Add(22 * time.Hour)},
		{"cutoff in a wanted language is taken at once", profile, []DelayCandidate{other, cutoffWanted}, time.Time{}, time.Time{}},
		{"wanted language below the cutoff still waits", profile, []DelayCandidate{belowCutoffWanted}, time.Time{}, noon.Add(23 * time.Hour)},
		{"cutoff in another language still waits", profile, []DelayCandidate{cutoffOther}, time.Time{}, noon.Add(23 * time.Hour)},
		{"delay over", profile, []DelayCandidate{old, other}, time.Time{}, time.Time{}},
		{"unknown publication counts as now", profile, []DelayCandidate{{Decision: other.Decision}}, time.Time{}, noon.Add(24 * time.Hour)},
		{"cutoff alone settles a profile without languages", QualityProfile{
			Qualities: profile.Qualities, Cutoff: QualityBluray1080p, DelayHours: 24,
		}, []DelayCandidate{{Decision: Decision{Quality: QualityBluray1080p}, PublishedAt: noon}}, time.Time{}, time.Time{}},
		// The first sighting is kept: a release that left the feed still
		// counts (ADR 0035).
		{"the delay counts from the first sighting", profile, []DelayCandidate{other}, noon.Add(-20 * time.Hour), noon.Add(4 * time.Hour)},
		{"the delay is over since the first sighting", profile, []DelayCandidate{other}, noon.Add(-25 * time.Hour), time.Time{}},
		{"a release older than the first sighting still counts", profile, []DelayCandidate{old}, noon.Add(-time.Hour), time.Time{}},
		{"a first sighting does not hold a settled release", profile, []DelayCandidate{cutoffWanted}, noon, time.Time{}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := test.profile.DelayUntil(test.candidates, test.firstSeen, noon); !got.Equal(test.want) {
				t.Errorf("DelayUntil = %v, want %v", got, test.want)
			}
		})
	}
}

func TestWithDelayBounds(t *testing.T) {
	for hours, ok := range map[int]bool{-1: false, 0: true, 48: true, MaxDelayHours: true, MaxDelayHours + 1: false} {
		if _, err := (QualityProfile{}).WithDelay(hours); (err == nil) != ok {
			t.Errorf("WithDelay(%d) error = %v, want ok=%v", hours, err, ok)
		}
	}
}
