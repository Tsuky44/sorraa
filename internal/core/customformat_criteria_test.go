package core_test

import (
	"errors"
	"testing"

	"github.com/Tsuky44/sorraa/internal/core"
)

func TestANamePatternIsCompiledOnce(t *testing.T) { //nolint:paralleltest // AllocsPerRun cannot run in parallel
	release := core.ReleaseInfo{Name: "Show.S01E01.1080p.WEB-DL.DDP5.1.H.264-GRP"}
	built := format(t, core.Condition{Kind: core.ConditionName, Value: `\bddp5\.1\b`})
	// What the store reads back is built without validation, and compiled too.
	restored := core.RestoreCustomFormat(7, "Words", []core.Condition{{Kind: core.ConditionName, Value: `\bddp5\.1\b`}})
	for name, f := range map[string]core.CustomFormat{"built": built, "restored": restored} {
		if !f.Matches(release) {
			t.Fatalf("%s: Matches() = false, want true", name)
		}
		// Compiling a pattern allocates; matching a compiled one does not.
		if allocations := testing.AllocsPerRun(50, func() { f.Matches(release) }); allocations > 0 {
			t.Errorf("%s: Matches() allocates %v times a call: the pattern is compiled again", name, allocations)
		}
	}
	if restored.ID != 7 || restored.Name != "Words" {
		t.Errorf("RestoreCustomFormat() = %+v, want its identifier and name", restored)
	}
}

func TestCustomFormatNewCriteria(t *testing.T) {
	t.Parallel()

	gigabyte := int64(1 << 30)
	episode := core.ReleaseInfo{
		Name: "Show.S01E01.1080p.AMZN.WEB-DL.DDP5.1.H.265.10bit-GRP", Seasons: []int{1}, Episodes: []int{1},
		Size: 3 * gigabyte, Indexer: "My Tracker", StreamingService: "amzn", BitDepth: 10, Revision: 1,
	}
	pack := core.ReleaseInfo{Name: "Show.S01.FRENCH.1080p.WEB-DL-GRP", Seasons: []int{1}, Languages: []string{"fr"}, FrenchVariant: "vfq", Revision: 1}
	film := core.ReleaseInfo{Name: "Film.2020.TRUEFRENCH.1080p.BluRay-GRP", Languages: []string{"fr"}, FrenchVariant: "vff", Revision: 1}

	tests := []struct {
		name      string
		condition core.Condition
		release   core.ReleaseInfo
		want      bool
	}{
		{"a size within bounds, in gigabytes", core.Condition{Kind: core.ConditionSize, Value: "1-5"}, episode, true},
		{"a size above the bound", core.Condition{Kind: core.ConditionSize, Value: "0.5-2"}, episode, false},
		{"a size with no upper bound", core.Condition{Kind: core.ConditionSize, Value: "2.5-"}, episode, true},
		{"a size with no lower bound", core.Condition{Kind: core.ConditionSize, Value: "-2"}, episode, false},
		{"an unknown size is in no bounds", core.Condition{Kind: core.ConditionSize, Value: "0-100"}, pack, false},
		{"an indexer, whatever its case", core.Condition{Kind: core.ConditionIndexer, Value: "my tracker"}, episode, true},
		{"another indexer", core.Condition{Kind: core.ConditionIndexer, Value: "other"}, episode, false},
		{"a streaming service", core.Condition{Kind: core.ConditionStreamingService, Value: "AMZN"}, episode, true},
		{"another streaming service", core.Condition{Kind: core.ConditionStreamingService, Value: "nf"}, episode, false},
		{"ten bits", core.Condition{Kind: core.ConditionBitDepth, Value: "10"}, episode, true},
		{"ten bits not stated", core.Condition{Kind: core.ConditionBitDepth, Value: "10"}, pack, false},
		{"a season pack", core.Condition{Kind: core.ConditionReleaseType, Value: "pack"}, pack, true},
		{"an episode is not a pack", core.Condition{Kind: core.ConditionReleaseType, Value: "pack"}, episode, false},
		{"an episode", core.Condition{Kind: core.ConditionReleaseType, Value: "episode"}, episode, true},
		{"a film is neither", core.Condition{Kind: core.ConditionReleaseType, Value: "episode"}, film, false},
		{"a dub from France", core.Condition{Kind: core.ConditionFrenchVariant, Value: "vff"}, film, true},
		{"a dub from Quebec", core.Condition{Kind: core.ConditionFrenchVariant, Value: "VFQ"}, pack, true},
		{"refusing the dub from Quebec", core.Condition{Kind: core.ConditionFrenchVariant, Value: "vfq", Negate: true}, pack, false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			if got := format(t, test.condition).Matches(test.release); got != test.want {
				t.Errorf("Matches() = %v, want %v", got, test.want)
			}
		})
	}
}

func TestNewCustomFormatChecksTheNewCriteria(t *testing.T) {
	t.Parallel()

	for _, condition := range []core.Condition{
		{Kind: core.ConditionSize, Value: "5-1"},
		{Kind: core.ConditionSize, Value: "-"},
		{Kind: core.ConditionSize, Value: "big"},
		{Kind: core.ConditionSize, Value: "-1-2"},
		{Kind: core.ConditionBitDepth, Value: "ten"},
		{Kind: core.ConditionReleaseType, Value: "movie"},
		{Kind: core.ConditionFrenchVariant, Value: "vfb"},
	} {
		if _, err := core.NewCustomFormat("Bad", []core.Condition{condition}); !errors.Is(err, core.ErrInvalid) {
			t.Errorf("NewCustomFormat(%+v) error = %v, want %v", condition, err, core.ErrInvalid)
		}
	}
	for _, condition := range []core.Condition{
		{Kind: core.ConditionSize, Value: "1.5-4"},
		{Kind: core.ConditionSize, Value: "-4"},
		{Kind: core.ConditionSize, Value: "10-"},
		{Kind: core.ConditionReleaseType, Value: "Episode"},
		{Kind: core.ConditionFrenchVariant, Value: "vf2"},
	} {
		if _, err := core.NewCustomFormat("Good", []core.Condition{condition}); err != nil {
			t.Errorf("NewCustomFormat(%+v) error = %v", condition, err)
		}
	}
}
