package core_test

import (
	"reflect"
	"testing"

	"github.com/Tsuky44/sorraa/internal/core"
)

func TestRankedByNamesWhatSetsAReleaseAfterAnother(t *testing.T) {
	t.Parallel()

	base := core.Decision{Accepted: true, QualityRank: 2, QualityCount: 5, Revision: 1, Health: core.HealthHealthy, FormatScore: 100}
	cases := []struct {
		name  string
		other func(d *core.Decision)
		want  core.RankCriterion
	}{
		{"refused", func(d *core.Decision) { d.Accepted = false }, core.RankedByAcceptance},
		{"a lesser quality", func(d *core.Decision) { d.QualityRank = 3 }, core.RankedByQuality},
		{"fewer seeders", func(d *core.Decision) { d.Health = core.HealthWeak }, core.RankedByHealth},
		{"a lower score", func(d *core.Decision) { d.FormatScore = 90 }, core.RankedByFormatScore},
		{"an earlier revision", func(d *core.Decision) { d.Revision = 0 }, core.RankedByRevision},
		{"the same", func(*core.Decision) {}, core.RankedEqual},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			other := base
			tc.other(&other)
			if got := core.RankedBy(base, other); got != tc.want {
				t.Errorf("RankedBy() = %q, want %q", got, tc.want)
			}
			if core.CompareDecisions(base, other) > 0 {
				t.Error("CompareDecisions() puts the other one first")
			}
		})
	}
}

func TestGainsSayWhatAFileBringsOverTheOneItReplaces(t *testing.T) {
	t.Parallel()

	profile := core.QualityProfile{
		Qualities: []core.Quality{"bluray-1080p", "webdl-1080p", "webdl-720p"},
		Languages: []string{"fr"},
	}
	french720 := core.HeldFile{Quality: "webdl-720p", Revision: 1, Languages: []string{"fr"}, FormatScore: 80}
	cases := []struct {
		name     string
		from, to core.HeldFile
		want     []core.UpgradeGain
	}{
		{
			"a better quality and score", french720,
			core.HeldFile{Quality: "webdl-1080p", Revision: 1, Languages: []string{"fr"}, FormatScore: 690},
			[]core.UpgradeGain{core.GainQuality, core.GainFormatScore},
		},
		{"the wanted language", core.HeldFile{Quality: "webdl-720p", Languages: []string{"en"}}, french720, []core.UpgradeGain{core.GainLanguage, core.GainFormatScore}},
		{"a repack", french720, core.HeldFile{Quality: "webdl-720p", Revision: 2, Languages: []string{"fr"}, FormatScore: 80}, []core.UpgradeGain{core.GainRevision}},
		{"nothing", french720, french720, nil},
		{
			"a file in no stated language is in the original one",
			core.HeldFile{Quality: "webdl-720p", Languages: []string{"en"}},
			core.HeldFile{Quality: "webdl-720p"},
			[]core.UpgradeGain{core.GainLanguage},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := profile.Gains(tc.from, tc.to, "fr"); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("Gains() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestAlternativesKeepTheTwoNextAndTheClosestRefused(t *testing.T) {
	t.Parallel()

	accepted := func(name string, rank int) core.Contender {
		return core.Contender{ReleaseName: name, Decision: core.Decision{Accepted: true, QualityRank: rank, QualityCount: 5}}
	}
	refused := func(name string, reasons ...core.RejectionReason) core.Contender {
		decision := core.Decision{QualityRank: 1, QualityCount: 5}
		for _, reason := range reasons {
			decision.Rejections = append(decision.Rejections, core.Rejection{Reason: reason})
		}

		return core.Contender{ReleaseName: name, Decision: decision}
	}
	taken := accepted("taken", 1)

	t.Run("two next and the closest refused", func(t *testing.T) {
		t.Parallel()

		others := []core.Contender{
			accepted("second", 2), accepted("third", 3), accepted("fourth", 4),
			refused("far", core.RejectWrongTitle), refused("blocked", core.RejectBlocklisted),
		}
		got := core.Alternatives(taken, others)
		names := make([]string, 0, len(got))
		for _, alternative := range got {
			names = append(names, alternative.ReleaseName)
		}
		if want := []string{"second", "third", "blocked"}; !reflect.DeepEqual(names, want) {
			t.Fatalf("Alternatives() = %v, want %v", names, want)
		}
		if got[0].Behind != core.RankedByQuality || got[2].Behind != "" {
			t.Errorf("Behind = %q, %q, want quality and none for a refused one", got[0].Behind, got[2].Behind)
		}
	})

	t.Run("the third next when none is refused", func(t *testing.T) {
		t.Parallel()

		got := core.Alternatives(taken, []core.Contender{accepted("second", 2), accepted("third", 3), accepted("fourth", 4), accepted("fifth", 5)})
		if len(got) != 3 || got[2].ReleaseName != "fourth" {
			t.Errorf("Alternatives() = %+v, want second, third and fourth", got)
		}
	})

	t.Run("a tie is settled by the seeders", func(t *testing.T) {
		t.Parallel()

		seeded := taken
		seeded.Seeders = 40
		other := accepted("other", 1)
		other.Seeders = 3
		if got := core.Alternatives(seeded, []core.Contender{other}); len(got) != 1 || got[0].Behind != core.RankedBySeeders {
			t.Errorf("Alternatives() = %+v, want one behind by its seeders", got)
		}
	})

	t.Run("nothing else", func(t *testing.T) {
		t.Parallel()

		if got := core.Alternatives(taken, nil); len(got) != 0 {
			t.Errorf("Alternatives() = %+v, want none", got)
		}
	})
}

func TestBettersKeepsTheOrderOfTheEngine(t *testing.T) {
	t.Parallel()
	plain := core.QualityProfile{Qualities: []core.Quality{core.QualityBluray2160p, core.QualityBluray1080p, core.QualityWebDL1080p}, Cutoff: core.QualityBluray1080p}
	french, err := plain.WithLanguages([]string{"fr"}, false)
	if err != nil {
		t.Fatal(err)
	}
	file := func(quality core.Quality, score, revision int, languages ...string) core.HeldFile {
		return core.HeldFile{Quality: quality, FormatScore: score, Revision: revision, Languages: languages}
	}
	tests := []struct {
		name       string
		profile    core.QualityProfile
		held, file core.HeldFile
		want       bool
	}{
		{"a quality more wanted, past the cutoff", plain, file(core.QualityBluray1080p, 0, 1), file(core.QualityBluray2160p, 0, 1), true},
		{"a quality less wanted with more formats", plain, file(core.QualityBluray2160p, 1000, 1), file(core.QualityBluray1080p, 1700, 2), false},
		{"a quality the profile does not accept", plain, file(core.QualityWebDL1080p, 0, 1), file(core.QualityWebDL720p, 500, 1), false},
		{"the same quality, any better score", plain, file(core.QualityBluray1080p, 100, 1), file(core.QualityBluray1080p, 101, 1), true},
		{"the same quality, a lower score", plain, file(core.QualityWebDL1080p, 1000, 1), file(core.QualityWebDL1080p, 900, 1), false},
		{"the same file", plain, file(core.QualityBluray1080p, 100, 1), file(core.QualityBluray1080p, 100, 1), false},
		{"a proper of the same", plain, file(core.QualityBluray1080p, 100, 1), file(core.QualityBluray1080p, 100, 2), true},
		{"the wanted language, at a lesser quality", french, file(core.QualityBluray2160p, 0, 1, "en"), file(core.QualityWebDL1080p, 0, 1, "fr"), true},
		{"the wanted language lost for a better quality", french, file(core.QualityWebDL1080p, 0, 1, "fr"), file(core.QualityBluray2160p, 0, 1, "en"), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := tt.profile.Betters(tt.held, tt.file, "en"); got != tt.want {
				t.Errorf("Betters(%+v, %+v) = %v, want %v", tt.held, tt.file, got, tt.want)
			}
		})
	}
}
