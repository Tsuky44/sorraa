package arrimport

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
)

// exportedFormat is a custom format as Sonarr and Radarr export it in JSON.
// Only the shape of that export is known here, from files users provide.
type exportedFormat struct {
	Name           string                  `json:"name"`
	InFilename     bool                    `json:"includeCustomFormatWhenRenaming"`
	Specifications []exportedSpecification `json:"specifications"`
}

type exportedSpecification struct {
	Name           string `json:"name"`
	Implementation string `json:"implementation"`
	Negate         bool   `json:"negate"`
	Required       bool   `json:"required"`
	Fields         struct {
		Value json.RawMessage `json:"value"`
		Min   *float64        `json:"min"`
		Max   *float64        `json:"max"`
	} `json:"fields"`
}

// Bounds of what is read.
const (
	maxImportedFormats = 500
	// openSize is the upper bound, in gigabytes, from which a size is read
	// as having none: exports write a very large number for "and more".
	openSize = 1000
	// flagFreeleech is the number exports give the freeleech flag.
	flagFreeleech = 1
)

// FormatImporter reads custom formats exported by Sonarr or Radarr.
type FormatImporter struct{}

// PreviewFormats reads one or several exported custom formats, one JSON
// document after the other or an array of them, into drafts, and proposes
// ladders for those that go together: sizes that follow each other, and
// resolutions. Every doubt is reported; nothing is stored (ADR 0038).
func (FormatImporter) PreviewFormats(text string) (app.FormatImportPreview, error) {
	exported, err := decodeFormats(text)
	if err != nil {
		return app.FormatImportPreview{}, err
	}

	preview := app.FormatImportPreview{Formats: []app.CustomFormatDraft{}, Ladders: []app.FormatLadderDraft{}, Warnings: []app.FormatImportWarning{}}
	warn := func(format, code, detail string) {
		preview.Warnings = append(preview.Warnings, app.FormatImportWarning{Format: format, Code: code, Detail: detail})
	}

	var drafts []app.CustomFormatDraft
	for _, format := range exported {
		name := strings.TrimSpace(format.Name)
		if slices.ContainsFunc(drafts, func(draft app.CustomFormatDraft) bool { return strings.EqualFold(draft.Name, name) }) {
			warn(name, app.FormatImportDuplicate, "read more than once: the first one is kept")

			continue
		}

		draft := app.CustomFormatDraft{Name: name, InFilename: format.InFilename}
		for _, specification := range format.Specifications {
			draft.Conditions = append(draft.Conditions, readSpecification(name, specification, warn)...)
		}
		if len(draft.Conditions) == 0 {
			warn(name, app.FormatImportEmpty, "none of its conditions could be read")

			continue
		}
		if _, err := core.NewCustomFormat(draft.Name, draft.Conditions); err != nil {
			warn(name, app.FormatImportEmpty, err.Error())

			continue
		}
		drafts = append(drafts, draft)
	}

	drafts, sizes := sizeLadder(drafts)
	drafts, resolutions := resolutionLadder(drafts)
	for _, ladder := range []*app.FormatLadderDraft{sizes, resolutions} {
		if ladder != nil {
			preview.Ladders = append(preview.Ladders, *ladder)
		}
	}
	preview.Formats = append(preview.Formats, drafts...)

	return preview, nil
}

// decodeFormats reads the documents of the text: objects one after the
// other, or arrays of them.
func decodeFormats(text string) ([]exportedFormat, error) {
	decoder := json.NewDecoder(strings.NewReader(text))
	var formats []exportedFormat
	for {
		var raw json.RawMessage
		err := decoder.Decode(&raw)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("%w: the text is not JSON: %w", core.ErrInvalid, err)
		}

		var several []exportedFormat
		if json.Unmarshal(raw, &several) != nil {
			var one exportedFormat
			if err := json.Unmarshal(raw, &one); err != nil {
				return nil, fmt.Errorf("%w: not an exported custom format: %w", core.ErrInvalid, err)
			}
			several = []exportedFormat{one}
		}
		formats = append(formats, several...)
		if len(formats) > maxImportedFormats {
			return nil, fmt.Errorf("%w: more than %d custom formats", core.ErrInvalid, maxImportedFormats)
		}
	}
	if len(formats) == 0 {
		return nil, fmt.Errorf("%w: no custom format in the text", core.ErrInvalid)
	}

	return formats, nil
}

// readSpecification turns one exported condition into conditions of sorraa,
// none when it has no equivalent.
func readSpecification(format string, specification exportedSpecification, warn func(format, code, detail string)) []core.Condition {
	condition := core.Condition{Negate: specification.Negate, Required: specification.Required && !specification.Negate}
	unknown := func(detail string) []core.Condition {
		warn(format, app.FormatImportConditionUnknown, fmt.Sprintf("%s (%s): %s", specification.Name, specification.Implementation, detail))

		return nil
	}

	switch specification.Implementation {
	case "ResolutionSpecification":
		var lines int
		if json.Unmarshal(specification.Fields.Value, &lines) != nil || lines <= 0 {
			return unknown("no resolution")
		}
		condition.Kind, condition.Value = core.ConditionResolution, strconv.Itoa(lines)
	case "SizeSpecification":
		if specification.Fields.Min == nil || specification.Fields.Max == nil {
			return unknown("no bounds")
		}
		least, most := number(*specification.Fields.Min), number(*specification.Fields.Max)
		if *specification.Fields.Max >= openSize {
			most = ""
		}
		condition.Kind, condition.Value = core.ConditionSize, least+"-"+most
	case "IndexerFlagSpecification":
		var flag int
		if json.Unmarshal(specification.Fields.Value, &flag) != nil || flag != flagFreeleech {
			return unknown("only the freeleech flag is known")
		}
		condition.Kind, condition.Value = core.ConditionIndexerFlag, core.FlagFreeleech
	case "ReleaseTitleSpecification":
		var pattern string
		if json.Unmarshal(specification.Fields.Value, &pattern) != nil || pattern == "" {
			return unknown("no pattern")
		}

		return readPattern(format, pattern, condition, warn)
	default:
		return unknown("this kind of condition has no equivalent")
	}

	return []core.Condition{condition}
}

// readPattern keeps a pattern the engine compiles. One it does not, because
// of a negative look-ahead, becomes two conditions: the pattern without the
// look-ahead, and what the look-ahead refuses, negated.
func readPattern(format, pattern string, condition core.Condition, warn func(format, code, detail string)) []core.Condition {
	condition.Kind, condition.Value = core.ConditionName, pattern
	if compiles(pattern) {
		return []core.Condition{condition}
	}

	before, refused, after, found := cutLookAhead(pattern)
	if !found || condition.Negate || !compiles(before+after) || !compiles(before+refused) {
		warn(format, app.FormatImportPatternUnreadable, fmt.Sprintf("%q is not a pattern the engine reads; its condition is left out", pattern))

		return nil
	}
	wanted, unwanted := condition, core.Condition{Kind: core.ConditionName, Value: before + refused, Negate: true}
	wanted.Value = before + after
	warn(format, app.FormatImportPatternRewritten,
		fmt.Sprintf("%q uses a look-ahead; read as %q wanted and %q refused", pattern, wanted.Value, unwanted.Value))

	return []core.Condition{wanted, unwanted}
}

func compiles(pattern string) bool {
	_, err := regexp.Compile("(?i)" + pattern)

	return err == nil
}

// cutLookAhead splits a pattern around its negative look-ahead, when it has
// exactly one: what is before, what the look-ahead refuses, what is after.
func cutLookAhead(pattern string) (before, refused, after string, found bool) {
	const opening = "(?!"
	start := strings.Index(pattern, opening)
	if start < 0 || strings.Count(pattern, opening) != 1 {
		return "", "", "", false
	}

	depth := 1
	for i := start + len(opening); i < len(pattern); i++ {
		switch pattern[i] {
		case '\\':
			i++
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return pattern[:start], pattern[start+len(opening) : i], pattern[i+1:], true
			}
		}
	}

	return "", "", "", false
}

func number(value float64) string {
	return strconv.FormatFloat(value, 'f', -1, 64)
}

// sizeLadder takes out the formats that are one bound of size and, when
// their bounds follow each other up to an open one, returns them as a
// ladder, the lightest first.
func sizeLadder(drafts []app.CustomFormatDraft) ([]app.CustomFormatDraft, *app.FormatLadderDraft) {
	type sized struct {
		draft       app.CustomFormatDraft
		least, most float64
		open        bool
	}
	var tiers []sized
	var others []app.CustomFormatDraft
	for _, draft := range drafts {
		if least, most, open, ok := boundsOf(draft); ok {
			tiers = append(tiers, sized{draft: draft, least: least, most: most, open: open})

			continue
		}
		others = append(others, draft)
	}
	if len(tiers) < 2 {
		return drafts, nil
	}

	slices.SortStableFunc(tiers, func(a, b sized) int { return cmp.Compare(a.least, b.least) })
	ladder := app.FormatLadderDraft{Name: "Size"}
	for i, tier := range tiers {
		last := i == len(tiers)-1
		if tier.open != last || i > 0 && tier.least != tiers[i-1].most {
			return drafts, nil
		}
		ladder.Tiers = append(ladder.Tiers, app.FormatLadderTierDraft{CustomFormatDraft: tier.draft})
	}

	return others, &ladder
}

// boundsOf reads the bounds, in gigabytes, of a format that is one plain
// size condition.
func boundsOf(draft app.CustomFormatDraft) (least, most float64, open, ok bool) {
	if len(draft.Conditions) != 1 || draft.Conditions[0].Kind != core.ConditionSize || draft.Conditions[0].Negate {
		return 0, 0, false, false
	}
	lower, upper, _ := strings.Cut(draft.Conditions[0].Value, "-")
	least, err := strconv.ParseFloat(lower, 64)
	if err != nil {
		return 0, 0, false, false
	}
	if upper == "" {
		return least, 0, true, true
	}
	most, err = strconv.ParseFloat(upper, 64)

	return least, most, false, err == nil
}

// resolutionLadder takes out the formats that are one resolution and returns
// them as a ladder, the highest first: a release has one resolution.
func resolutionLadder(drafts []app.CustomFormatDraft) ([]app.CustomFormatDraft, *app.FormatLadderDraft) {
	lines := func(draft app.CustomFormatDraft) int {
		if len(draft.Conditions) != 1 || draft.Conditions[0].Kind != core.ConditionResolution || draft.Conditions[0].Negate {
			return 0
		}
		value, _ := strconv.Atoi(draft.Conditions[0].Value)

		return value
	}

	var tiers, others []app.CustomFormatDraft
	for _, draft := range drafts {
		if lines(draft) > 0 {
			tiers = append(tiers, draft)

			continue
		}
		others = append(others, draft)
	}
	if len(tiers) < 2 {
		return drafts, nil
	}

	slices.SortStableFunc(tiers, func(a, b app.CustomFormatDraft) int { return cmp.Compare(lines(b), lines(a)) })
	ladder := app.FormatLadderDraft{Name: "Resolution"}
	for _, tier := range tiers {
		ladder.Tiers = append(ladder.Tiers, app.FormatLadderTierDraft{CustomFormatDraft: tier})
	}

	return others, &ladder
}
