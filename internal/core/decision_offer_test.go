package core_test

import (
	"reflect"
	"testing"

	"github.com/Tsuky44/sorraa/internal/core"
)

// What is the indexer's, a flag or its name, ranks a release among the
// others and does not make it better than a file held (ADR 0060).
func TestDecideWeighsAReleaseAgainstAFileHeldAsTheFileItBecomes(t *testing.T) {
	t.Parallel()

	free := format(t, core.Condition{Kind: core.ConditionIndexerFlag, Value: core.FlagFreeleech})
	free.ID, free.Name = 1, "FreeLeech"
	tracker := format(t, core.Condition{Kind: core.ConditionIndexer, Value: "Old School"})
	tracker.ID, tracker.Name = 2, "Old School"
	x265 := format(t, core.Condition{Kind: core.ConditionVideoCodec, Value: "h265"})
	x265.ID, x265.Name = 3, "x265"
	formats := []core.CustomFormat{free, tracker, x265}

	asking := func(gain int) core.QualityProfile {
		profile := hd(t)
		profile.FormatScores = map[int64]int{1: 40, 2: 30, 3: 200}
		profile.MinFormatScoreGain = gain

		return profile
	}
	release := core.ReleaseInfo{Name: "Show.S01E01.720p.WEB-DL.H.265-GRP", Source: core.SourceWebDL, Resolution: 720, VideoCodec: "h265", Revision: 1}
	flagged, named := release, release
	flagged.Flags = []string{core.FlagFreeleech}
	named.Indexer = "Old School"
	held := func(score int) *core.HeldFile {
		return &core.HeldFile{Quality: core.QualityWebDL720p, Revision: 1, FormatScore: score}
	}
	notBetter := []core.Rejection{{Reason: core.RejectNotAnUpgrade, Quality: core.QualityWebDL720p}}

	tests := []struct {
		name      string
		release   core.ReleaseInfo
		gain      int
		held      *core.HeldFile
		wantScore int
		wantFile  int
		want      []core.Rejection
	}{
		{name: "nothing held: the flag counts", release: flagged, wantScore: 240, wantFile: 200},
		{name: "a release with nothing of its indexer scores the same as a file", release: release, held: held(100), wantScore: 200, wantFile: 200},
		{name: "the release held, offered free of ratio, is not better", release: flagged, held: held(200), wantScore: 240, wantFile: 200, want: notBetter},
		{name: "nor is it for the name of its indexer", release: named, held: held(200), wantScore: 230, wantFile: 200, want: notBetter},
		{
			name: "a flag does not top up a gain under the least asked for", release: flagged, gain: 50, held: held(160), wantScore: 240, wantFile: 200,
			want: []core.Rejection{{Reason: core.RejectFormatScoreGainTooLow, Quality: core.QualityWebDL720p, Score: 200, Minimum: 210}},
		},
		{name: "a gain of its own replaces the file", release: flagged, gain: 50, held: held(150), wantScore: 240, wantFile: 200},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := core.Decide(core.Target{Profile: asking(tt.gain), Formats: formats, Held: tt.held}, tt.release)
			if got.FormatScore != tt.wantScore || got.FileFormatScore != tt.wantFile {
				t.Errorf("Decide() scores %d, %d as a file; want %d and %d", got.FormatScore, got.FileFormatScore, tt.wantScore, tt.wantFile)
			}
			if !reflect.DeepEqual(got.Rejections, tt.want) || got.Accepted != (tt.want == nil) {
				t.Errorf("Decide() = accepted %v, %+v; want %+v", got.Accepted, got.Rejections, tt.want)
			}
		})
	}

	// A format for what has no flag is the file's as much as the release's.
	paid := format(t, core.Condition{Kind: core.ConditionIndexerFlag, Value: core.FlagFreeleech, Negate: true})
	paid.ID, paid.Name = 4, "Costs ratio"
	profile := asking(0)
	profile.FormatScores[4] = -25
	got := core.Decide(core.Target{Profile: profile, Formats: append(formats, paid), Held: held(175)}, flagged)
	if got.FormatScore != 240 || got.FileFormatScore != 175 || !reflect.DeepEqual(got.Rejections, notBetter) {
		t.Errorf("Decide(a format for no flag) = %d, %d as a file, %+v; want 240, 175 and not better", got.FormatScore, got.FileFormatScore, got.Rejections)
	}
}
