package core_test

import (
	"errors"
	"reflect"
	"testing"

	"github.com/Tsuky44/sorraa/internal/core"
)

const gigabyte = int64(1) << 30

// tier builds a tier of a ladder: a custom format with its place in it.
func tier(t *testing.T, id, ladder int64, position int, name string, conditions ...core.Condition) core.CustomFormat {
	t.Helper()

	f, err := core.NewCustomFormat(name, conditions)
	if err != nil {
		t.Fatalf("NewCustomFormat(%q) error = %v", name, err)
	}
	f.ID, f.LadderID, f.Position, f.LadderName = id, ladder, position, "Ladder"

	return f
}

func size(bounds string) core.Condition {
	return core.Condition{Kind: core.ConditionSize, Value: bounds}
}

func TestNewFormatLadder(t *testing.T) {
	t.Parallel()

	sized := func(bounds ...string) []core.CustomFormat {
		tiers := make([]core.CustomFormat, 0, len(bounds))
		for i, bound := range bounds {
			tiers = append(tiers, tier(t, int64(i+1), 1, i, bound, size(bound)))
		}

		return tiers
	}
	named := []core.CustomFormat{
		tier(t, 1, 1, 0, "MULTi", core.Condition{Kind: core.ConditionName, Value: `\bmulti\b`}),
		tier(t, 2, 1, 1, "VFF", core.Condition{Kind: core.ConditionName, Value: `\bvff\b`}),
	}

	tests := []struct {
		name    string
		tiers   []core.CustomFormat
		wantErr bool
	}{
		{name: "bounds that follow each other", tiers: sized("0-2", "2-5", "5-")},
		{name: "a gap between two tiers", tiers: sized("0-2", "3-5", "5-"), wantErr: true},
		{name: "an overlap between two tiers", tiers: sized("0-3", "2-5", "5-"), wantErr: true},
		{name: "a last tier that is closed", tiers: sized("0-2", "2-5"), wantErr: true},
		{name: "an open tier before the last", tiers: sized("0-", "2-5", "5-"), wantErr: true},
		{name: "tiers that are not sizes are not checked", tiers: named},
		{name: "no tier", tiers: nil, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, err := core.NewFormatLadder("Size", false, tt.tiers)
			if (err != nil) != tt.wantErr {
				t.Fatalf("NewFormatLadder() error = %v, wantErr %v", err, tt.wantErr)
			}
			if err != nil && !errors.Is(err, core.ErrInvalid) {
				t.Errorf("NewFormatLadder() error = %v, want core.ErrInvalid", err)
			}
		})
	}
}

func TestRequiredCondition(t *testing.T) {
	t.Parallel()

	release := core.ReleaseInfo{Name: "Film.2020.FRENCH.1080p.WEB.x265-GRP"}
	both, err := core.NewCustomFormat("Both words", []core.Condition{
		{Kind: core.ConditionName, Value: `\bfrench\b`, Required: true},
		{Kind: core.ConditionName, Value: `\bhdr\b`, Required: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	either, err := core.NewCustomFormat("Either word", []core.Condition{
		{Kind: core.ConditionName, Value: `\bfrench\b`},
		{Kind: core.ConditionName, Value: `\bhdr\b`},
	})
	if err != nil {
		t.Fatal(err)
	}

	if both.Matches(release) {
		t.Error("two required conditions of a kind: one holding is not enough")
	}
	if !either.Matches(release) {
		t.Error("two plain conditions of a kind: one holding is enough")
	}
}

func TestIndexerFlagCondition(t *testing.T) {
	t.Parallel()

	free, err := core.NewCustomFormat("FreeLeech", []core.Condition{{Kind: core.ConditionIndexerFlag, Value: "FreeLeech"}})
	if err != nil {
		t.Fatal(err)
	}
	if !free.Matches(core.ReleaseInfo{Flags: []string{core.FlagFreeleech}}) {
		t.Error("a release flagged freeleech has the format")
	}
	if free.Matches(core.ReleaseInfo{}) {
		t.Error("a release without a flag does not have the format")
	}
	if _, err := core.NewCustomFormat("Other", []core.Condition{{Kind: core.ConditionIndexerFlag, Value: "golden"}}); !errors.Is(err, core.ErrInvalid) {
		t.Errorf("an unknown flag: error = %v, want core.ErrInvalid", err)
	}
}

func TestDecideOnLadders(t *testing.T) {
	t.Parallel()

	// A size ladder (ladder 1) and a ladder of words (ladder 2), where a
	// release may have both words.
	formats := []core.CustomFormat{
		tier(t, 1, 1, 0, "Under 2", size("0-2")),
		tier(t, 2, 1, 1, "2 to 5", size("2-5")),
		tier(t, 3, 1, 2, "Over 5", size("5-")),
		tier(t, 4, 2, 0, "MULTi", core.Condition{Kind: core.ConditionName, Value: `\bmulti\b`}),
		tier(t, 5, 2, 1, "VFF", core.Condition{Kind: core.ConditionName, Value: `\bvff\b`}),
	}
	perEpisode := make([]core.CustomFormat, len(formats))
	copy(perEpisode, formats)
	for i := range perEpisode {
		perEpisode[i].PerEpisode = true
	}

	profile := hd(t)
	profile.FormatScores = map[int64]int{1: 800, 2: 700, 4: 1000, 5: 200}
	profile.ForbiddenFormats = []int64{3}

	match := func(id int64, name string, score int) core.FormatMatch {
		return core.FormatMatch{ID: id, Name: name, Score: score, Ladder: "Ladder"}
	}
	episode := func(name string, bytes int64) core.ReleaseInfo {
		return core.ReleaseInfo{
			Name: name, Source: core.SourceWebDL, Resolution: 1080, Revision: 1, Size: bytes, Seasons: []int{1}, Episodes: []int{1},
		}
	}
	pack := core.ReleaseInfo{Name: "Show.S01.1080p.WEB", Source: core.SourceWebDL, Resolution: 1080, Revision: 1, Size: 30 * gigabyte, Seasons: []int{1}}

	tests := []struct {
		name          string
		formats       []core.CustomFormat
		release       core.ReleaseInfo
		packEpisodes  int
		wantFormats   []core.FormatMatch
		wantScore     int
		wantForbidden string
	}{
		{
			name: "one tier per ladder: the first that matches", formats: formats,
			release:     episode("Show.S01E01.MULTi.VFF.1080p.WEB", gigabyte),
			wantFormats: []core.FormatMatch{match(1, "Under 2", 800), match(4, "MULTi", 1000)}, wantScore: 1800,
		},
		{
			name: "a bound belongs to the tier it opens", formats: formats,
			release:     episode("Show.S01E01.1080p.WEB", 2*gigabyte),
			wantFormats: []core.FormatMatch{match(2, "2 to 5", 700)}, wantScore: 700,
		},
		{
			name: "a forbidden tier rejects the release", formats: formats,
			release:     episode("Show.S01E01.VFF.1080p.WEB", 9*gigabyte),
			wantFormats: []core.FormatMatch{{ID: 3, Name: "Over 5", Ladder: "Ladder", Forbidden: true}, match(5, "VFF", 200)}, wantScore: 200,
			wantForbidden: "Over 5",
		},
		{
			name: "a pack is weighed whole without the option", formats: formats, release: pack, packEpisodes: 10,
			wantFormats:   []core.FormatMatch{{ID: 3, Name: "Over 5", Ladder: "Ladder", Forbidden: true}},
			wantForbidden: "Over 5",
		},
		{
			name: "a pack is weighed per episode with the option", formats: perEpisode, release: pack, packEpisodes: 10,
			wantFormats: []core.FormatMatch{match(2, "2 to 5", 700)}, wantScore: 700,
		},
		{
			// One.Piece.S02E62.a.77…: sixteen episodes in 24 GB.
			name: "a range of episodes is weighed per episode with the option", formats: perEpisode,
			release: core.ReleaseInfo{
				Name: "Show.S01E01-E10.1080p.WEB", Source: core.SourceWebDL, Resolution: 1080, Revision: 1, Size: 30 * gigabyte,
				Seasons: []int{1}, Episodes: []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10},
			},
			wantFormats: []core.FormatMatch{match(2, "2 to 5", 700)}, wantScore: 700,
		},
		{
			name: "a pack whose episodes are not counted is weighed whole", formats: perEpisode, release: pack,
			wantFormats:   []core.FormatMatch{{ID: 3, Name: "Over 5", Ladder: "Ladder", Forbidden: true}},
			wantForbidden: "Over 5",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := core.Decide(core.Target{Profile: profile, Formats: tt.formats, PackEpisodes: tt.packEpisodes}, tt.release)
			if !reflect.DeepEqual(got.Formats, tt.wantFormats) {
				t.Errorf("Formats =\n%+v\nwant\n%+v", got.Formats, tt.wantFormats)
			}
			if got.FormatScore != tt.wantScore {
				t.Errorf("FormatScore = %d, want %d", got.FormatScore, tt.wantScore)
			}
			var forbidden string
			for _, rejection := range got.Rejections {
				if rejection.Reason == core.RejectFormatForbidden {
					forbidden = rejection.Format
				}
			}
			if forbidden != tt.wantForbidden {
				t.Errorf("forbidden format = %q, want %q", forbidden, tt.wantForbidden)
			}
			if got.Accepted != (tt.wantForbidden == "") {
				t.Errorf("Accepted = %v with forbidden format %q", got.Accepted, tt.wantForbidden)
			}
		})
	}
}

func TestFilenameFormats(t *testing.T) {
	t.Parallel()

	multi := tier(t, 1, 1, 0, "MULTi", core.Condition{Kind: core.ConditionName, Value: `multi`})
	vff := tier(t, 2, 1, 1, "VFF", core.Condition{Kind: core.ConditionName, Value: `vff`})
	hdr := format(t, core.Condition{Kind: core.ConditionName, Value: `hdr`})
	quiet := format(t, core.Condition{Kind: core.ConditionResolution, Value: "2160"})
	multi.InFilename, vff.InFilename, hdr.InFilename = true, true, true
	hdr.Name = "HDR"

	// One tier of the ladder, the first; the format that does not ask for
	// it stays out of the name.
	release := core.ReleaseInfo{Name: "Film.2020.MULTi.VFF.2160p.WEB.HDR", Resolution: 2160}
	got := core.FilenameFormats([]core.CustomFormat{vff, quiet, hdr, multi}, release)
	if want := []string{"HDR", "MULTi"}; !reflect.DeepEqual(got, want) {
		t.Errorf("FilenameFormats() = %v, want %v", got, want)
	}
}

func TestDecideOnFormatScoreThresholds(t *testing.T) {
	t.Parallel()

	word := func(id int64, name, pattern string) core.CustomFormat {
		f, err := core.NewCustomFormat(name, []core.Condition{{Kind: core.ConditionName, Value: pattern}})
		if err != nil {
			t.Fatal(err)
		}
		f.ID = id

		return f
	}
	formats := []core.CustomFormat{word(1, "x265", `\bx265\b`), word(2, "HDR", `\bhdr\b`)}
	release := core.ReleaseInfo{Name: "Show.S01E01.720p.WEB.HDR.x265", Source: core.SourceWebDL, Resolution: 720, Revision: 1}

	base := hd(t)
	base.FormatScores = map[int64]int{1: 200, 2: 20}
	with := func(cutoff, gain int) core.QualityProfile {
		p := base
		p.FormatScoreCutoff, p.MinFormatScoreGain = cutoff, gain

		return p
	}
	heldAt := func(score int) *core.HeldFile {
		return &core.HeldFile{Quality: core.QualityWebDL720p, Revision: 1, FormatScore: score}
	}

	tests := []struct {
		name    string
		profile core.QualityProfile
		held    *core.HeldFile
		want    []core.Rejection
	}{
		{name: "any better score replaces by default", profile: with(0, 0), held: heldAt(219)},
		{
			name: "a gain under the least asked for", profile: with(0, 50), held: heldAt(200),
			want: []core.Rejection{{Reason: core.RejectFormatScoreGainTooLow, Quality: core.QualityWebDL720p, Score: 220, Minimum: 250}},
		},
		{name: "a gain that reaches the least asked for", profile: with(0, 20), held: heldAt(200)},
		{
			name: "the held score already reaches the cutoff", profile: with(200, 0), held: heldAt(200),
			want: []core.Rejection{{Reason: core.RejectFormatScoreCutoffReached, Quality: core.QualityWebDL720p, Score: 200, Minimum: 200}},
		},
		{name: "the held score is under the cutoff", profile: with(210, 0), held: heldAt(200)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := core.Decide(core.Target{Profile: tt.profile, Formats: formats, Held: tt.held}, release)
			if !reflect.DeepEqual(got.Rejections, tt.want) {
				t.Errorf("Rejections =\n%+v\nwant\n%+v", got.Rejections, tt.want)
			}
		})
	}
}
