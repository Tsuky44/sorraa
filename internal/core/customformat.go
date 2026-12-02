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
	// ConditionSize bounds the size of the release, in gigabytes: "1-5",
	// "-4" (at most) or "10-" (at least). A release whose size is not
	// known is in no bounds.
	ConditionSize ConditionKind = "size"
	// ConditionIndexer compares the name of the indexer that offers the
	// release, whatever its case.
	ConditionIndexer ConditionKind = "indexer"
	// ConditionStreamingService compares the service a web release was
	// taken from, as names write it: "amzn", "nf", "dsnp", "atvp"…
	ConditionStreamingService ConditionKind = "streaming_service"
	// ConditionBitDepth compares the bits per colour the name states: "10".
	ConditionBitDepth ConditionKind = "bit_depth"
	// ConditionReleaseType tells a season pack ("pack") from a release of
	// one or a few episodes ("episode").
	ConditionReleaseType ConditionKind = "release_type"
	// ConditionFrenchVariant compares the French dub a release states:
	// "vff" (France), "vfq" (Quebec), "vfi" (international), "vf2" (both
	// France and Quebec).
	ConditionFrenchVariant ConditionKind = "french_variant"
	// ConditionIndexerFlag compares what the indexer says of the release
	// beyond its name: "freeleech" for a torrent that costs no ratio.
	ConditionIndexerFlag ConditionKind = "indexer_flag"
)

// FlagFreeleech marks a release its indexer gives free of ratio.
const FlagFreeleech = "freeleech"

// IndexerFlags returns every flag an indexer may give a release.
func IndexerFlags() []string {
	return slices.Clone(indexerFlags)
}

var conditionKinds = []ConditionKind{
	ConditionSource, ConditionResolution, ConditionVideoCodec, ConditionAudioCodec, ConditionHDR,
	ConditionLanguage, ConditionGroup, ConditionEdition, ConditionName,
	ConditionSize, ConditionIndexer, ConditionStreamingService, ConditionBitDepth, ConditionReleaseType, ConditionFrenchVariant,
	ConditionIndexerFlag,
}

// The values of the kinds of condition that take one of a few.
var (
	releaseTypes   = []string{releaseTypePack, releaseTypeEpisode}
	frenchVariants = []string{"vff", "vfq", "vfi", "vf2"}
	indexerFlags   = []string{FlagFreeleech}
)

// Limits of a custom format.
const (
	maxFormatNameRunes  = 100
	maxFormatConditions = 50
	maxConditionRunes   = 200
	conditionRemux      = "remux"
	conditionLight      = "light"
	releaseTypePack     = "pack"
	releaseTypeEpisode  = "episode"
	bytesPerGigabyte    = 1 << 30
)

// Condition is one test of a custom format on a release.
type Condition struct {
	Kind  ConditionKind
	Value string
	// Negate turns the test around: the release must not have the value.
	Negate bool
	// Required makes a plain condition hold by itself: another condition
	// of its kind that holds does not make up for it (ADR 0038). It says
	// nothing more of a negated condition, which already has to hold.
	Required bool

	// compiled is what the value says, worked out once when the format is
	// built or restored: the pattern of a name, the bounds of a size.
	compiled *compiledValue
}

// compiledValue is a value of a condition, read once.
type compiledValue struct {
	pattern *regexp.Regexp
	// least and most bound a size, in bytes; most is 0 without an upper
	// bound.
	least, most int64
}

// CustomFormat names a set of conditions on a release; profiles give it a
// score (EF-12). Custom formats are shared by every media (EA-01).
type CustomFormat struct {
	ID         int64
	Name       string
	Conditions []Condition
	// LadderID is the ladder the format is a tier of, 0 for a format on its
	// own, and Position its place in that ladder, the first at 0 (ADR 0038).
	LadderID int64
	Position int
	// LadderName and PerEpisode repeat, for a tier, the name and the option
	// of its ladder, so that weighing a release needs the formats alone.
	LadderName string
	PerEpisode bool
	// InFilename tells to write the name of the format in the name of the
	// files of the releases that have it (the naming token "formats").
	InFilename bool
}

// FormatLadder is an ordered list of custom formats, its tiers, of which a
// release has at most one: the first that matches (ADR 0038). The tiers are
// the formats that name the ladder, in the order of their positions.
type FormatLadder struct {
	ID   int64
	Name string
	// PerEpisode tells to weigh a season pack, or a release of several
	// episodes, by the size of one episode: its size divided by the
	// episodes it holds, when that count is known.
	PerEpisode bool
}

// maxLadderTiers bounds the tiers of a ladder.
const maxLadderTiers = 50

// NewFormatLadder checks a ladder and its tiers, in order. A ladder whose
// tiers are all one bound of size is a scale: the bounds have to follow each
// other with no gap and no overlap, and the last one stays open.
func NewFormatLadder(name string, perEpisode bool, tiers []CustomFormat) (FormatLadder, error) {
	name = strings.TrimSpace(name)
	if length := utf8.RuneCountInString(name); length == 0 || length > maxFormatNameRunes {
		return FormatLadder{}, fmt.Errorf("%w: a ladder name is 1 to %d characters long", ErrInvalid, maxFormatNameRunes)
	}
	if len(tiers) == 0 || len(tiers) > maxLadderTiers {
		return FormatLadder{}, fmt.Errorf("%w: ladder %q needs 1 to %d tiers", ErrInvalid, name, maxLadderTiers)
	}

	sized := 0
	for _, tier := range tiers {
		if _, _, ok := tier.sizeBoundsOf(); ok {
			sized++
		}
	}
	if sized == len(tiers) {
		var previous int64
		for i, tier := range tiers {
			least, most, _ := tier.sizeBoundsOf()
			if i > 0 && least != previous {
				return FormatLadder{}, fmt.Errorf("%w: tier %q of ladder %q does not start where the one before it ends", ErrInvalid, tier.Name, name)
			}
			if last := i == len(tiers)-1; last != (most == 0) {
				return FormatLadder{}, fmt.Errorf("%w: in ladder %q only the last tier has no upper bound, see %q", ErrInvalid, name, tier.Name)
			}
			previous = most
		}
	}

	return FormatLadder{Name: name, PerEpisode: perEpisode}, nil
}

// sizeBoundsOf returns the bounds of a tier that is one plain size condition
// and nothing else, in bytes; ok is false for any other format.
func (f CustomFormat) sizeBoundsOf() (least, most int64, ok bool) {
	if len(f.Conditions) != 1 || f.Conditions[0].Kind != ConditionSize || f.Conditions[0].Negate {
		return 0, 0, false
	}

	return sizeBounds(f.Conditions[0].Value)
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
		if condition.Kind != ConditionName {
			condition.Value = strings.ToLower(condition.Value)
		}
		if err := condition.check(); err != nil {
			return CustomFormat{}, err
		}
		condition.compiled = condition.compile()
		checked = append(checked, condition)
	}

	return CustomFormat{Name: name, Conditions: checked}, nil
}

// RestoreCustomFormat rebuilds a custom format that was checked when it was
// made, as it is read back from where it is kept: its values are compiled,
// not checked again. A value that no longer reads holds for no release.
func RestoreCustomFormat(id int64, name string, conditions []Condition) CustomFormat {
	restored := make([]Condition, 0, len(conditions))
	for _, condition := range conditions {
		condition.compiled = condition.compile()
		restored = append(restored, condition)
	}

	return CustomFormat{ID: id, Name: name, Conditions: restored}
}

// check reports a value its kind does not take.
func (c Condition) check() error {
	switch c.Kind {
	case ConditionName:
		if _, err := compilePattern(c.Value); err != nil {
			return fmt.Errorf("%w: pattern %q: %w", ErrInvalid, c.Value, err)
		}
	case ConditionResolution, ConditionBitDepth:
		if number, err := strconv.Atoi(c.Value); err != nil || number <= 0 {
			return fmt.Errorf("%w: %s %q is not a number", ErrInvalid, c.Kind, c.Value)
		}
	case ConditionSize:
		if _, _, ok := sizeBounds(c.Value); !ok {
			return fmt.Errorf("%w: size %q is not \"least-most\" in gigabytes, one of them at least", ErrInvalid, c.Value)
		}
	case ConditionReleaseType:
		if !slices.Contains(releaseTypes, c.Value) {
			return fmt.Errorf("%w: a release type is %q or %q, not %q", ErrInvalid, releaseTypePack, releaseTypeEpisode, c.Value)
		}
	case ConditionFrenchVariant:
		if !slices.Contains(frenchVariants, c.Value) {
			return fmt.Errorf("%w: a French variant is one of %v, not %q", ErrInvalid, frenchVariants, c.Value)
		}
	case ConditionIndexerFlag:
		if !slices.Contains(indexerFlags, c.Value) {
			return fmt.Errorf("%w: an indexer flag is one of %v, not %q", ErrInvalid, indexerFlags, c.Value)
		}
	default:
	}

	return nil
}

// compile reads the value once, for the kinds that need it; nil otherwise.
func (c Condition) compile() *compiledValue {
	switch c.Kind {
	case ConditionName:
		pattern, err := compilePattern(c.Value)
		if err != nil {
			return &compiledValue{}
		}

		return &compiledValue{pattern: pattern}
	case ConditionSize:
		least, most, ok := sizeBounds(c.Value)
		if !ok {
			return &compiledValue{least: -1, most: -1}
		}

		return &compiledValue{least: least, most: most}
	default:
		return nil
	}
}

// compilePattern compiles a name pattern, matched whatever the case. The
// syntax has no backtracking: a pattern cannot be made to run for long.
func compilePattern(pattern string) (*regexp.Regexp, error) {
	return regexp.Compile("(?i)" + pattern)
}

// sizeBounds reads "least-most" in gigabytes, either side empty, into bytes;
// most is 0 without an upper bound.
func sizeBounds(value string) (least, most int64, ok bool) {
	lower, upper, found := strings.Cut(value, "-")
	lower, upper = strings.TrimSpace(lower), strings.TrimSpace(upper)
	if !found || lower == "" && upper == "" {
		return 0, 0, false
	}
	read := func(text string) (int64, bool) {
		if text == "" {
			return 0, true
		}
		gigabytes, err := strconv.ParseFloat(strings.ReplaceAll(text, ",", "."), 64)
		if err != nil || gigabytes < 0 || gigabytes > 100_000 {
			return 0, false
		}

		return int64(gigabytes * bytesPerGigabyte), true
	}
	least, lowerOK := read(lower)
	most, upperOK := read(upper)
	if !lowerOK || !upperOK || most > 0 && least > most || upper != "" && most == 0 {
		return 0, 0, false
	}

	return least, most, true
}

// Matches reports whether a release has the format. For each kind of
// condition, one of the plain conditions must hold when there is any, and
// none of the negated ones may; every kind must agree. A required condition
// has to hold whatever the others of its kind do.
func (f CustomFormat) Matches(release ReleaseInfo) bool {
	return f.matches(release, false)
}

// matches is Matches; openAbove leaves the upper bound of a size out, as the
// tiers of a ladder read it: a bound belongs to the tier it opens.
func (f CustomFormat) matches(release ReleaseInfo, openAbove bool) bool {
	// wanted lists the kinds a plain condition exists for, found those for
	// which one holds: a few kinds at most, no map needed.
	var wanted, found []ConditionKind
	for _, condition := range f.Conditions {
		holds := condition.holds(release, openAbove)
		switch {
		case condition.Negate:
			if holds {
				return false
			}
		case condition.Required:
			if !holds {
				return false
			}
		default:
			if !slices.Contains(wanted, condition.Kind) {
				wanted = append(wanted, condition.Kind)
			}
			if holds && !slices.Contains(found, condition.Kind) {
				found = append(found, condition.Kind)
			}
		}
	}

	return len(found) == len(wanted)
}

// holds reports whether the release has the value of the condition,
// whatever Negate says.
func (c Condition) holds(release ReleaseInfo, openAbove bool) bool {
	compiled := c.compiled
	if compiled == nil && (c.Kind == ConditionName || c.Kind == ConditionSize) {
		// A condition built by hand rather than by NewCustomFormat.
		compiled = c.compile()
	}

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
		return strings.EqualFold(release.Group, c.Value)
	case ConditionEdition:
		return release.Edition == c.Value
	case ConditionName:
		return compiled.pattern != nil && compiled.pattern.MatchString(release.Name)
	case ConditionSize:
		if release.Size <= 0 || compiled.least < 0 || release.Size < compiled.least {
			return false
		}
		if openAbove {
			return compiled.most == 0 || release.Size < compiled.most
		}

		return compiled.most == 0 || release.Size <= compiled.most
	case ConditionIndexer:
		return release.Indexer != "" && strings.EqualFold(release.Indexer, c.Value)
	case ConditionStreamingService:
		return release.StreamingService != "" && strings.EqualFold(release.StreamingService, c.Value)
	case ConditionBitDepth:
		return release.BitDepth > 0 && strconv.Itoa(release.BitDepth) == c.Value
	case ConditionReleaseType:
		if c.Value == releaseTypePack {
			return isSeasonPack(release)
		}

		return len(release.Episodes) > 0 || len(release.Absolute) > 0
	case ConditionFrenchVariant:
		return release.FrenchVariant != "" && strings.EqualFold(release.FrenchVariant, c.Value)
	case ConditionIndexerFlag:
		return slices.Contains(release.Flags, c.Value)
	default:
		return false
	}
}
