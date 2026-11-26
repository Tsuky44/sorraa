package core

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"
)

// Source is where the video of a release or of a file was taken from.
type Source string

// The sources of a video.
const (
	SourceCam      Source = "cam"
	SourceTelesync Source = "telesync"
	SourceTelecine Source = "telecine"
	SourceScreener Source = "screener"
	SourceDVD      Source = "dvd"
	SourceTV       Source = "tv"
	SourceWebRip   Source = "webrip"
	SourceWebDL    Source = "webdl"
	SourceBluray   Source = "bluray"
)

// Quality names how good a video is: its source and its resolution together.
// Profiles order and accept qualities (EF-11).
type Quality string

// The qualities.
const (
	QualityUnknown     Quality = "unknown"
	QualityCam         Quality = "cam"
	QualityTelesync    Quality = "telesync"
	QualityTelecine    Quality = "telecine"
	QualityScreener    Quality = "screener"
	QualitySDTV        Quality = "sdtv"
	QualityDVD         Quality = "dvd"
	QualityWebRip480p  Quality = "webrip-480p"
	QualityWebDL480p   Quality = "webdl-480p"
	QualityBluray480p  Quality = "bluray-480p"
	QualityHDTV720p    Quality = "hdtv-720p"
	QualityWebRip720p  Quality = "webrip-720p"
	QualityWebDL720p   Quality = "webdl-720p"
	QualityBluray720p  Quality = "bluray-720p"
	QualityHDTV1080p   Quality = "hdtv-1080p"
	QualityWebRip1080p Quality = "webrip-1080p"
	QualityWebDL1080p  Quality = "webdl-1080p"
	QualityBluray1080p Quality = "bluray-1080p"
	QualityRemux1080p  Quality = "remux-1080p"
	QualityHDTV2160p   Quality = "hdtv-2160p"
	QualityWebRip2160p Quality = "webrip-2160p"
	QualityWebDL2160p  Quality = "webdl-2160p"
	QualityBluray2160p Quality = "bluray-2160p"
	QualityRemux2160p  Quality = "remux-2160p"
)

// maxProfileNameRunes bounds the name of a profile.
const maxProfileNameRunes = 100

// QualityDefinition describes one quality.
type QualityDefinition struct {
	Quality Quality
	// Name is how the quality is written for people.
	Name string
	// Resolution is the number of lines the quality stands for, or 0 when
	// it does not say.
	Resolution int
}

// qualityDefinitions lists every quality, the best first: the order a
// profile is offered in before the user changes it.
var qualityDefinitions = []QualityDefinition{
	{QualityRemux2160p, "Remux 2160p", 2160},
	{QualityBluray2160p, "Bluray 2160p", 2160},
	{QualityWebDL2160p, "WEB-DL 2160p", 2160},
	{QualityWebRip2160p, "WEBRip 2160p", 2160},
	{QualityHDTV2160p, "HDTV 2160p", 2160},
	{QualityRemux1080p, "Remux 1080p", 1080},
	{QualityBluray1080p, "Bluray 1080p", 1080},
	{QualityWebDL1080p, "WEB-DL 1080p", 1080},
	{QualityWebRip1080p, "WEBRip 1080p", 1080},
	{QualityHDTV1080p, "HDTV 1080p", 1080},
	{QualityBluray720p, "Bluray 720p", 720},
	{QualityWebDL720p, "WEB-DL 720p", 720},
	{QualityWebRip720p, "WEBRip 720p", 720},
	{QualityHDTV720p, "HDTV 720p", 720},
	{QualityBluray480p, "Bluray 480p", 480},
	{QualityWebDL480p, "WEB-DL 480p", 480},
	{QualityWebRip480p, "WEBRip 480p", 480},
	{QualityDVD, "DVD", 480},
	{QualitySDTV, "SDTV", 480},
	{QualityScreener, "Screener", 0},
	{QualityTelecine, "Telecine", 0},
	{QualityTelesync, "Telesync", 0},
	{QualityCam, "Cam", 0},
	{QualityUnknown, "Unknown", 0},
}

// QualityDefinitions returns every quality, the best first.
func QualityDefinitions() []QualityDefinition {
	return slices.Clone(qualityDefinitions)
}

// Valid reports whether q is a quality the library knows.
func (q Quality) Valid() bool {
	return slices.ContainsFunc(qualityDefinitions, func(definition QualityDefinition) bool { return definition.Quality == q })
}

// QualityOf names the quality of a video from its source, its number of
// lines (0 when unknown) and whether it is an untouched copy of a disc. A
// source that states no resolution counts as standard definition; without a
// source the quality is unknown.
func QualityOf(source Source, resolution int, remux bool) Quality {
	// tier picks among the standard, 720p, 1080p and 2160p qualities.
	tier := func(sd, hd, fullHD, ultraHD Quality) Quality {
		switch {
		case resolution >= 2160:
			return ultraHD
		case resolution >= 1080:
			return fullHD
		case resolution >= 720:
			return hd
		default:
			return sd
		}
	}

	switch source {
	case SourceCam:
		return QualityCam
	case SourceTelesync:
		return QualityTelesync
	case SourceTelecine:
		return QualityTelecine
	case SourceScreener:
		return QualityScreener
	case SourceDVD:
		return QualityDVD
	case SourceTV:
		return tier(QualitySDTV, QualityHDTV720p, QualityHDTV1080p, QualityHDTV2160p)
	case SourceWebRip:
		return tier(QualityWebRip480p, QualityWebRip720p, QualityWebRip1080p, QualityWebRip2160p)
	case SourceWebDL:
		return tier(QualityWebDL480p, QualityWebDL720p, QualityWebDL1080p, QualityWebDL2160p)
	case SourceBluray:
		if remux {
			// A disc is at least 1080p.
			return tier(QualityRemux1080p, QualityRemux1080p, QualityRemux1080p, QualityRemux2160p)
		}

		return tier(QualityBluray480p, QualityBluray720p, QualityBluray1080p, QualityBluray2160p)
	default:
		return QualityUnknown
	}
}

// SourceAndResolution returns the source, resolution in lines, and whether the
// quality is an untouched disc remux. Unknown returns empty values.
func (q Quality) SourceAndResolution() (Source, int, bool) {
	switch q {
	case QualityCam:
		return SourceCam, 0, false
	case QualityTelesync:
		return SourceTelesync, 0, false
	case QualityTelecine:
		return SourceTelecine, 0, false
	case QualityScreener:
		return SourceScreener, 0, false
	case QualitySDTV:
		return SourceTV, 480, false
	case QualityDVD:
		return SourceDVD, 480, false
	case QualityWebRip480p:
		return SourceWebRip, 480, false
	case QualityWebDL480p:
		return SourceWebDL, 480, false
	case QualityBluray480p:
		return SourceBluray, 480, false
	case QualityHDTV720p:
		return SourceTV, 720, false
	case QualityWebRip720p:
		return SourceWebRip, 720, false
	case QualityWebDL720p:
		return SourceWebDL, 720, false
	case QualityBluray720p:
		return SourceBluray, 720, false
	case QualityHDTV1080p:
		return SourceTV, 1080, false
	case QualityWebRip1080p:
		return SourceWebRip, 1080, false
	case QualityWebDL1080p:
		return SourceWebDL, 1080, false
	case QualityBluray1080p:
		return SourceBluray, 1080, false
	case QualityRemux1080p:
		return SourceBluray, 1080, true
	case QualityHDTV2160p:
		return SourceTV, 2160, false
	case QualityWebRip2160p:
		return SourceWebRip, 2160, false
	case QualityWebDL2160p:
		return SourceWebDL, 2160, false
	case QualityBluray2160p:
		return SourceBluray, 2160, false
	case QualityRemux2160p:
		return SourceBluray, 2160, true
	default:
		return "", 0, false
	}
}

// QualityProfile says which qualities are accepted for a version of a media
// and how far to go (EF-11). Profiles are shared by every media (EA-01).
type QualityProfile struct {
	ID   int64
	Name string
	// Qualities lists the accepted qualities, the most wanted first.
	Qualities []Quality
	// Cutoff is the quality to reach: once a version holds it, or one more
	// wanted, nothing better is looked for. It is one of Qualities.
	Cutoff Quality
	// UpgradesAllowed tells whether a held file may be replaced by a more
	// wanted quality while the cutoff is not reached.
	UpgradesAllowed bool
	// Languages lists the wanted audio languages, as ISO 639-1 codes; empty
	// when the profile does not look at languages. A file in none of them
	// is replaced as soon as a release in one of them, or with several
	// audio tracks, comes out.
	Languages []string
	// LanguageRequired tells to wait for a wanted language: a release in
	// none of them is not taken at all, even when nothing is held. It is
	// false for a profile without a wanted language.
	LanguageRequired bool
	// SubtitleLanguages lists the wanted subtitle languages, as ISO 639-1
	// codes; empty when the profile does not look at subtitles. With
	// Languages too, a file needs both the audio and the subtitles.
	SubtitleLanguages []string
	// FormatScores gives, by identifier, the score of each custom format
	// the profile counts (EF-12); a format without a score is ignored.
	FormatScores map[int64]int
	// MinFormatScore is the least the custom formats of a release must
	// add up to for it to be taken.
	MinFormatScore int
	// FormatScoreCutoff is the score at which a held file is good enough:
	// once it reaches it, a better score no longer replaces it at the same
	// quality. 0 means none (ADR 0038).
	FormatScoreCutoff int
	// MinFormatScoreGain is by how much the score of a release has to pass
	// the one of the held file to replace it at the same quality; 0 reads
	// as 1, any better score.
	MinFormatScoreGain int
	// ForbiddenFormats lists, sorted, the custom formats a release may not
	// have: one that has any of them is not taken, whatever its score.
	ForbiddenFormats []int64
	// Rules are the rules about the size and the health of releases, and
	// about how an upgrade is handled.
	Rules ReleaseRules
	// DelayHours is how long to wait, counted from the first release
	// accepted for a unit (ADR 0035), for a wanted language or a better
	// quality before taking one; 0 takes at once. A release that reaches the cutoff in a
	// wanted language is never waited for.
	DelayHours int
	// DefaultFor lists, sorted, the kinds of media that use this profile
	// when they are given none.
	DefaultFor []MediaKind
}

// maxProfileLanguages bounds the wanted languages of a profile.
const maxProfileLanguages = 10

// LanguageMulti stands, among the languages of a release or of a file, for
// several audio tracks whose languages are not listed. Alone, it guarantees
// none: what it holds depends on the indexer (ADR 0032).
const LanguageMulti = "multi"

// LanguageOriginal stands, among the languages of a release or of a file,
// for the original language of the title, which the name does not say
// (German DL: German and the original). The decision engine replaces it by
// the original language when it knows it.
const LanguageOriginal = "original"

// NormalizeLanguages checks a list of ISO 639-1 codes and returns it in
// lower case, each code kept once, in the order given; never nil. what
// names the list in an error.
func NormalizeLanguages(what string, languages []string) ([]string, error) {
	kept := []string{}
	for _, language := range languages {
		language = strings.ToLower(strings.TrimSpace(language))
		if len(language) != 2 || language[0] < 'a' || language[0] > 'z' || language[1] < 'a' || language[1] > 'z' {
			return nil, fmt.Errorf("%w: %q is not a two-letter language code", ErrInvalid, language)
		}
		if !slices.Contains(kept, language) {
			kept = append(kept, language)
		}
	}
	if len(kept) > maxProfileLanguages {
		return nil, fmt.Errorf("%w: %s holds at most %d languages", ErrInvalid, what, maxProfileLanguages)
	}

	return kept, nil
}

// withOriginal returns the languages to judge audio on: those stated, the
// original language standing for LanguageOriginal when known, or, when none
// is stated, the original language alone.
func withOriginal(stated []string, original string) []string {
	if len(stated) == 0 {
		if original != "" {
			return []string{original}
		}

		return stated
	}
	if original == "" || !slices.Contains(stated, LanguageOriginal) {
		return stated
	}
	spoken := make([]string, 0, len(stated))
	for _, language := range stated {
		if language == LanguageOriginal {
			language = original
		}
		if !slices.Contains(spoken, language) {
			spoken = append(spoken, language)
		}
	}

	return spoken
}

// WithLanguages returns the profile wanting the given audio languages, ISO
// 639-1 codes, each kept once, in the order given. With required, a release
// in none of them is never taken.
func (p QualityProfile) WithLanguages(languages []string, required bool) (QualityProfile, error) {
	wanted, err := NormalizeLanguages("a quality profile", languages)
	if err != nil {
		return QualityProfile{}, err
	}
	if required && len(wanted) == 0 {
		return QualityProfile{}, fmt.Errorf("%w: a language can only be required once one is wanted", ErrInvalid)
	}
	p.Languages = wanted
	p.LanguageRequired = required

	return p, nil
}

// WithSubtitleLanguages returns the profile wanting subtitles in the given
// languages, ISO 639-1 codes, each kept once. A language required by the
// profile is then one of the audio and of these subtitles together.
func (p QualityProfile) WithSubtitleLanguages(languages []string) (QualityProfile, error) {
	wanted, err := NormalizeLanguages("the subtitles of a quality profile", languages)
	if err != nil {
		return QualityProfile{}, err
	}
	p.SubtitleLanguages = wanted

	return p, nil
}

// MaxFormatScore bounds, in absolute value, the score of a custom format
// and the least score of a profile.
const MaxFormatScore = 1_000_000

// WithFormatScores returns the profile scoring the given custom formats, by
// identifier, and taking only releases whose formats add up to minimum or
// more. Whether the formats exist is for the caller to check.
func (p QualityProfile) WithFormatScores(scores map[int64]int, minimum int) (QualityProfile, error) {
	if minimum < -MaxFormatScore || minimum > MaxFormatScore {
		return QualityProfile{}, fmt.Errorf("%w: a minimum format score is between -%d and %d", ErrInvalid, MaxFormatScore, MaxFormatScore)
	}
	kept := make(map[int64]int, len(scores))
	for id, score := range scores {
		if id <= 0 || score < -MaxFormatScore || score > MaxFormatScore {
			return QualityProfile{}, fmt.Errorf("%w: score %d of custom format %d", ErrInvalid, score, id)
		}
		kept[id] = score
	}
	p.FormatScores = kept
	p.MinFormatScore = minimum

	return p, nil
}

// WithFormatThresholds returns the profile with a score at which it stops
// replacing (0 for none), the least gain a replacement has to bring (0 for
// any) and the custom formats it forbids. A format is scored or forbidden,
// not both: forbidding it drops its score.
func (p QualityProfile) WithFormatThresholds(cutoff, gain int, forbidden []int64) (QualityProfile, error) {
	if cutoff < 0 || cutoff > MaxFormatScore {
		return QualityProfile{}, fmt.Errorf("%w: a format score cutoff is between 0 and %d", ErrInvalid, MaxFormatScore)
	}
	if gain < 0 || gain > MaxFormatScore {
		return QualityProfile{}, fmt.Errorf("%w: a minimum format score gain is between 0 and %d", ErrInvalid, MaxFormatScore)
	}
	kept := make([]int64, 0, len(forbidden))
	for _, id := range forbidden {
		if id <= 0 {
			return QualityProfile{}, fmt.Errorf("%w: forbidden custom format %d", ErrInvalid, id)
		}
		if !slices.Contains(kept, id) {
			kept = append(kept, id)
		}
	}
	slices.Sort(kept)

	scores := make(map[int64]int, len(p.FormatScores))
	for id, score := range p.FormatScores {
		if !slices.Contains(kept, id) {
			scores[id] = score
		}
	}
	p.FormatScores = scores
	p.FormatScoreCutoff = cutoff
	p.MinFormatScoreGain = gain
	p.ForbiddenFormats = kept

	return p, nil
}

// formatGain is the least a score has to pass the held one by.
func (p QualityProfile) formatGain() int {
	return max(p.MinFormatScoreGain, 1)
}

// wantsSubtitles reports whether subtitles in the given languages are what
// the profile wants: one of its subtitle languages. A profile without a
// wanted subtitle language is content with anything. Subtitles are judged
// apart from the audio: a profile that wants both needs both.
func (p QualityProfile) wantsSubtitles(languages []string) bool {
	if len(p.SubtitleLanguages) == 0 {
		return true
	}

	return slices.ContainsFunc(languages, func(language string) bool { return slices.Contains(p.SubtitleLanguages, language) })
}

// wantsLanguages reports whether audio in the given languages is what the
// profile wants: one of its languages. Several tracks whose languages are
// not named (MULTi alone) guarantee none. A profile without a wanted
// language is content with anything.
func (p QualityProfile) wantsLanguages(languages []string) bool {
	if len(p.Languages) == 0 {
		return true
	}

	return slices.ContainsFunc(languages, func(language string) bool { return slices.Contains(p.Languages, language) })
}

// severalTracks reports whether audio in the given languages holds several
// tracks, the wanted language among them: the tag of the release says so, or
// the tracks are named. A profile without a wanted language does not look at
// tracks.
func (p QualityProfile) severalTracks(languages []string) bool {
	if len(p.Languages) == 0 || !p.wantsLanguages(languages) {
		return false
	}
	if slices.Contains(languages, LanguageMulti) {
		// A tag that names languages names the tracks: the wanted one has to be
		// among them.
		named := slices.DeleteFunc(slices.Clone(languages), func(language string) bool { return language == LanguageMulti })

		return len(named) == 0 || slices.ContainsFunc(named, func(language string) bool { return slices.Contains(p.Languages, language) })
	}

	return len(slices.Compact(slices.Sorted(slices.Values(languages)))) >= 2
}

// The places a release or a file can have among the languages a profile
// wants, from the worst to the best.
const (
	// tierOtherLanguage: not in a wanted language, or without the wanted
	// subtitles.
	tierOtherLanguage = iota
	// tierWantedLanguage: in a wanted language.
	tierWantedLanguage
	// tierSeveralTracks: in a wanted language and with other tracks, the
	// original audio among them.
	tierSeveralTracks
)

// languageTier says where audio and subtitles in the given languages stand
// among what the profile wants.
func (p QualityProfile) languageTier(audio, subtitles []string) int {
	switch {
	case !p.wantsLanguages(audio) || !p.wantsSubtitles(subtitles):
		return tierOtherLanguage
	case p.severalTracks(audio):
		return tierSeveralTracks
	}

	return tierWantedLanguage
}

// SameLanguages reports whether two lists of languages name the same ones,
// whatever their order.
func SameLanguages(a, b []string) bool {
	return slices.Equal(slices.Compact(slices.Sorted(slices.Values(a))), slices.Compact(slices.Sorted(slices.Values(b))))
}

// LanguageUpgradable reports whether a better file than the one held could
// still come for its languages alone: it is in another language than the wanted
// one, or in it without several tracks. original is the language of the title,
// which a file that states none is taken to be in. A profile that looks at no
// language has nothing to wait for.
func (p QualityProfile) LanguageUpgradable(held HeldFile, original string) bool {
	best := tierOtherLanguage
	if len(p.SubtitleLanguages) > 0 {
		best = tierWantedLanguage
	}
	if len(p.Languages) > 0 {
		best = tierSeveralTracks
	}
	return p.languageTier(withOriginal(held.Languages, original), held.SubtitleLanguages) < best
}

// NewQualityProfile builds a profile from its accepted qualities, the most
// wanted first. An empty cutoff means the most wanted quality.
func NewQualityProfile(name string, qualities []Quality, cutoff Quality, upgradesAllowed bool, defaultFor []MediaKind) (QualityProfile, error) {
	name = strings.TrimSpace(name)
	if length := utf8.RuneCountInString(name); length == 0 || length > maxProfileNameRunes {
		return QualityProfile{}, fmt.Errorf("%w: a quality profile name is 1 to %d characters long", ErrInvalid, maxProfileNameRunes)
	}
	if len(qualities) == 0 {
		return QualityProfile{}, fmt.Errorf("%w: quality profile %q accepts no quality", ErrInvalid, name)
	}
	for i, quality := range qualities {
		if !quality.Valid() {
			return QualityProfile{}, fmt.Errorf("%w: unknown quality %q", ErrInvalid, quality)
		}
		if slices.Contains(qualities[:i], quality) {
			return QualityProfile{}, fmt.Errorf("%w: quality %q is listed twice", ErrInvalid, quality)
		}
	}
	if cutoff == "" {
		cutoff = qualities[0]
	}
	if !slices.Contains(qualities, cutoff) {
		return QualityProfile{}, fmt.Errorf("%w: cutoff %q is not an accepted quality", ErrInvalid, cutoff)
	}
	kinds, err := NormalizeKinds(defaultFor)
	if err != nil {
		return QualityProfile{}, err
	}

	return QualityProfile{
		Name:              name,
		Qualities:         slices.Clone(qualities),
		Cutoff:            cutoff,
		UpgradesAllowed:   upgradesAllowed,
		Languages:         []string{},
		SubtitleLanguages: []string{},
		FormatScores:      map[int64]int{},
		Rules:             DefaultReleaseRules(),
		DefaultFor:        kinds,
	}, nil
}

// Accepts reports whether the profile accepts a quality.
func (p QualityProfile) Accepts(quality Quality) bool {
	return slices.Contains(p.Qualities, quality)
}

// rank is the place of a quality in the profile, 0 for the most wanted; a
// quality that is not accepted comes after all the others.
func (p QualityProfile) rank(quality Quality) int {
	if i := slices.Index(p.Qualities, quality); i >= 0 {
		return i
	}

	return len(p.Qualities)
}

// CutoffMet reports whether a held quality is the cutoff or more wanted.
func (p QualityProfile) CutoffMet(held Quality) bool {
	return p.rank(held) <= p.rank(p.Cutoff)
}

// WantsUpgrade reports whether a candidate quality should replace the held
// one: it is accepted and more wanted, upgrades are allowed and the cutoff
// is not reached yet.
func (p QualityProfile) WantsUpgrade(held, candidate Quality) bool {
	return p.UpgradesAllowed && p.Accepts(candidate) && !p.CutoffMet(held) && p.rank(candidate) < p.rank(held)
}
