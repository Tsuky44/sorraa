package core

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// ConditionKind is the fact of a release a condition looks at.
type ConditionKind string

// The kinds of condition of a custom format.
const (
	// ConditionSource compares the source; the value "remux" asks for an
	// untouched copy of a disc, "light" for a small re-encode of one.
	ConditionSource ConditionKind = "source"
	// ConditionResolution compares the number of lines.
	ConditionResolution ConditionKind = "resolution"
	ConditionVideoCodec ConditionKind = "video_codec"
	ConditionAudioCodec ConditionKind = "audio_codec"
	// ConditionHDR and ConditionLanguage look for the value among those
	// the release states.
	ConditionHDR      ConditionKind = "hdr"
	ConditionLanguage ConditionKind = "language"
	ConditionGroup    ConditionKind = "group"
	ConditionEdition  ConditionKind = "edition"
	// ConditionName matches a regular expression against the name of the
	// release, whatever the case: wanted or forbidden words.
	ConditionName ConditionKind = "name"
)

var conditionKinds = []ConditionKind{
	ConditionSource, ConditionResolution, ConditionVideoCodec, ConditionAudioCodec, ConditionHDR,
	ConditionLanguage, ConditionGroup, ConditionEdition, ConditionName,
}

// Limits of a custom format.
const (
	maxFormatNameRunes  = 100
	maxFormatConditions = 50
	maxConditionRunes   = 200
	conditionRemux      = "remux"
	conditionLight      = "light"
)

// Condition is one test of a custom format on a release.
type Condition struct {
	Kind  ConditionKind
	Value string
	// Negate turns the test around: the release must not have the value.
	Negate bool
}

// CustomFormat names a set of conditions on a release; profiles give it a
// score (EF-12). Custom formats are shared by every media (EA-01).
type CustomFormat struct {
	ID         int64
	Name       string
	Conditions []Condition
}

// NewCustomFormat builds a custom format. Values are compared in lower case,
// except the patterns of ConditionName, which are regular expressions.
func NewCustomFormat(name string, conditions []Condition) (CustomFormat, error) {
	name = strings.TrimSpace(name)
	if length := utf8.RuneCountInString(name); length == 0 || length > maxFormatNameRunes {
		return CustomFormat{}, fmt.Errorf("%w: a custom format name is 1 to %d characters long", ErrInvalid, maxFormatNameRunes)
	}
	if len(conditions) == 0 || len(conditions) > maxFormatConditions {
		return CustomFormat{}, fmt.Errorf("%w: custom format %q needs 1 to %d conditions", ErrInvalid, name, maxFormatConditions)
	}

	checked := make([]Condition, 0, len(conditions))
	for _, condition := range conditions {
		condition.Value = strings.TrimSpace(condition.Value)
		if !slices.Contains(conditionKinds, condition.Kind) {
			return CustomFormat{}, fmt.Errorf("%w: unknown kind of condition %q", ErrInvalid, condition.Kind)
		}
		if length := utf8.RuneCountInString(condition.Value); length == 0 || length > maxConditionRunes {
			return CustomFormat{}, fmt.Errorf("%w: the value of a %s condition is 1 to %d characters long", ErrInvalid, condition.Kind, maxConditionRunes)
		}
		switch condition.Kind {
		case ConditionName:
			if _, err := compilePattern(condition.Value); err != nil {
				return CustomFormat{}, fmt.Errorf("%w: pattern %q: %w", ErrInvalid, condition.Value, err)
			}
		case ConditionResolution:
			if lines, err := strconv.Atoi(condition.Value); err != nil || lines <= 0 {
				return CustomFormat{}, fmt.Errorf("%w: resolution %q is not a number of lines", ErrInvalid, condition.Value)
			}
		default:
			condition.Value = strings.ToLower(condition.Value)
		}
		checked = append(checked, condition)
	}

	return CustomFormat{Name: name, Conditions: checked}, nil
}

// compilePattern compiles a name pattern, matched whatever the case. The
// syntax has no backtracking: a pattern cannot be made to run for long.
func compilePattern(pattern string) (*regexp.Regexp, error) {
	return regexp.Compile("(?i)" + pattern)
}

// Matches reports whether a release has the format. For each kind of
// condition, one of the plain conditions must hold when there is any, and
// none of the negated ones may; every kind must agree.
func (f CustomFormat) Matches(release ReleaseInfo) bool {
	// wanted and found tell, per kind, whether a plain condition exists
	// and whether one holds.
	wanted, found := map[ConditionKind]bool{}, map[ConditionKind]bool{}
	for _, condition := range f.Conditions {
		holds := condition.holds(release)
		if condition.Negate {
			if holds {
				return false
			}

			continue
		}
		wanted[condition.Kind] = true
		found[condition.Kind] = found[condition.Kind] || holds
	}
	for kind := range wanted {
		if !found[kind] {
			return false
		}
	}

	return true
}

// holds reports whether the release has the value of the condition,
// whatever Negate says.
func (c Condition) holds(release ReleaseInfo) bool {
	switch c.Kind {
	case ConditionSource:
		switch c.Value {
		case conditionRemux:
			return release.Remux
		case conditionLight:
			return release.Light
		}

		return string(release.Source) == c.Value
	case ConditionResolution:
		return strconv.Itoa(release.Resolution) == c.Value
	case ConditionVideoCodec:
		return release.VideoCodec == c.Value
	case ConditionAudioCodec:
		return release.AudioCodec == c.Value
	case ConditionHDR:
		return slices.Contains(release.HDR, c.Value)
	case ConditionLanguage:
		return slices.Contains(release.Languages, c.Value)
	case ConditionGroup:
		return strings.ToLower(release.Group) == c.Value
	case ConditionEdition:
		return release.Edition == c.Value
	case ConditionName:
		pattern, err := compilePattern(c.Value)

		return err == nil && pattern.MatchString(release.Name)
	default:
		return false
	}
}
