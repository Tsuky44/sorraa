package arrimport_test

import (
	"errors"
	"reflect"
	"testing"

	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/arrimport"
	"github.com/Tsuky44/sorraa/internal/core"
)

// exported is custom formats as a user exported them, one document after
// the other.
const exported = `{
  "name": "2160p", "includeCustomFormatWhenRenaming": false,
  "specifications": [{"name": "2160p", "implementation": "ResolutionSpecification", "negate": false, "required": true, "fields": {"value": 2160}}]
}
{
  "name": "1080p", "includeCustomFormatWhenRenaming": false,
  "specifications": [{"name": "1080p", "implementation": "ResolutionSpecification", "negate": false, "required": true, "fields": {"value": 1080}}]
}
{
  "name": "FreeLeech", "includeCustomFormatWhenRenaming": false,
  "specifications": [{"name": "FreeLeech", "implementation": "IndexerFlagSpecification", "negate": false, "required": false, "fields": {"value": 1}}]
}
{
  "name": "MULTi", "includeCustomFormatWhenRenaming": true,
  "specifications": [{"name": "Multi", "implementation": "ReleaseTitleSpecification", "negate": false, "required": true,
    "fields": {"value": "\\b(Multi)(?![ ._-]?sub(s)?)(\\b|\\d)"}}]
}
{
  "name": "Too Big (Over 30GB)", "includeCustomFormatWhenRenaming": false,
  "specifications": [{"name": "Size", "implementation": "SizeSpecification", "negate": false, "required": true, "fields": {"min": 30, "max": 10000}}]
}
{
  "name": "Size: 2-30 GB ", "includeCustomFormatWhenRenaming": false,
  "specifications": [{"name": "Size", "implementation": "SizeSpecification", "negate": false, "required": true, "fields": {"min": 2, "max": 30}}]
}
{
  "name": "Size: Ultra-Light (<2GB)", "includeCustomFormatWhenRenaming": false,
  "specifications": [{"name": "Size", "implementation": "SizeSpecification", "negate": false, "required": true, "fields": {"min": 0, "max": 2}}]
}
{
  "name": "size: 2-30 gb", "includeCustomFormatWhenRenaming": false,
  "specifications": [{"name": "Size", "implementation": "SizeSpecification", "negate": false, "required": true, "fields": {"min": 2, "max": 30}}]
}
{
  "name": "x265 (HD)", "includeCustomFormatWhenRenaming": false,
  "specifications": [
    {"name": "x265/HEVC", "implementation": "ReleaseTitleSpecification", "negate": false, "required": true, "fields": {"value": "[xh][ ._-]?265|\\bHEVC(\\b|\\d)"}},
    {"name": "Not 2160p", "implementation": "ResolutionSpecification", "negate": true, "required": true, "fields": {"value": 2160}},
    {"name": "Source", "implementation": "SourceSpecification", "negate": false, "required": false, "fields": {"value": 7}}
  ]
}`

func TestPreviewFormats(t *testing.T) {
	t.Parallel()

	got, err := arrimport.FormatImporter{}.PreviewFormats(exported)
	if err != nil {
		t.Fatalf("PreviewFormats() error = %v", err)
	}

	tier := func(name string, conditions ...core.Condition) app.FormatLadderTierDraft {
		return app.FormatLadderTierDraft{CustomFormatDraft: app.CustomFormatDraft{Name: name, Conditions: conditions}}
	}
	size := func(bounds string) core.Condition {
		return core.Condition{Kind: core.ConditionSize, Value: bounds, Required: true}
	}
	lines := func(value string) core.Condition {
		return core.Condition{Kind: core.ConditionResolution, Value: value, Required: true}
	}
	wantLadders := []app.FormatLadderDraft{
		{Name: "Size", Tiers: []app.FormatLadderTierDraft{
			tier("Size: Ultra-Light (<2GB)", size("0-2")), tier("Size: 2-30 GB", size("2-30")), tier("Too Big (Over 30GB)", size("30-")),
		}},
		{Name: "Resolution", Tiers: []app.FormatLadderTierDraft{tier("2160p", lines("2160")), tier("1080p", lines("1080"))}},
	}
	if !reflect.DeepEqual(got.Ladders, wantLadders) {
		t.Errorf("Ladders =\n%+v\nwant\n%+v", got.Ladders, wantLadders)
	}

	wantFormats := []app.CustomFormatDraft{
		{Name: "FreeLeech", Conditions: []core.Condition{{Kind: core.ConditionIndexerFlag, Value: core.FlagFreeleech}}},
		{Name: "MULTi", InFilename: true, Conditions: []core.Condition{
			{Kind: core.ConditionName, Value: `\b(Multi)(\b|\d)`, Required: true},
			{Kind: core.ConditionName, Value: `\b(Multi)[ ._-]?sub(s)?`, Negate: true},
		}},
		{Name: "x265 (HD)", Conditions: []core.Condition{
			{Kind: core.ConditionName, Value: `[xh][ ._-]?265|\bHEVC(\b|\d)`, Required: true},
			{Kind: core.ConditionResolution, Value: "2160", Negate: true},
		}},
	}
	if !reflect.DeepEqual(got.Formats, wantFormats) {
		t.Errorf("Formats =\n%+v\nwant\n%+v", got.Formats, wantFormats)
	}

	var codes []string
	for _, warning := range got.Warnings {
		codes = append(codes, warning.Format+": "+warning.Code)
	}
	wantCodes := []string{
		"MULTi: " + app.FormatImportPatternRewritten,
		"size: 2-30 gb: " + app.FormatImportDuplicate,
		"x265 (HD): " + app.FormatImportConditionUnknown,
	}
	if !reflect.DeepEqual(codes, wantCodes) {
		t.Errorf("warnings = %v, want %v", codes, wantCodes)
	}

	// What is proposed is what sorraa accepts.
	for _, ladder := range got.Ladders {
		tiers := make([]core.CustomFormat, 0, len(ladder.Tiers))
		for _, draft := range ladder.Tiers {
			built, err := core.NewCustomFormat(draft.Name, draft.Conditions)
			if err != nil {
				t.Fatalf("tier %q: %v", draft.Name, err)
			}
			tiers = append(tiers, built)
		}
		if _, err := core.NewFormatLadder(ladder.Name, ladder.PerEpisode, tiers); err != nil {
			t.Errorf("ladder %q: %v", ladder.Name, err)
		}
	}
}

func TestPreviewFormatsRefusesWhatIsNotAnExport(t *testing.T) {
	t.Parallel()

	for _, text := range []string{"", "not json", `"a string"`, `{"name":"X","specifications":"none"}`} {
		if _, err := (arrimport.FormatImporter{}).PreviewFormats(text); !errors.Is(err, core.ErrInvalid) {
			t.Errorf("PreviewFormats(%q) error = %v, want core.ErrInvalid", text, err)
		}
	}
}
