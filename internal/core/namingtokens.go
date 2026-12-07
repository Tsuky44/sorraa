package core

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// NamingOptions is how the files of one kind of media are named, beside
// their templates (ADR 0042). The zero value is the behaviour of a new
// installation: files renamed, a colon replaced by a space and a dash.
type NamingOptions struct {
	// KeepNames leaves an imported file under the name it came with
	// (FileFacts.KeptName); its folders still follow their templates.
	KeepNames bool
	// DropIllegal removes what a file name cannot hold instead of
	// replacing it.
	DropIllegal bool
	// Colon is what becomes of a colon when DropIllegal is off.
	Colon ColonReplacement
}

// ColonReplacement is what a colon of a value becomes.
type ColonReplacement string

// The colon replacements; "" is ColonSpaceDash.
const (
	ColonDelete         ColonReplacement = "delete"
	ColonDash           ColonReplacement = "dash"
	ColonSpaceDash      ColonReplacement = "space_dash"
	ColonSpaceDashSpace ColonReplacement = "space_dash_space"
	// ColonSmart writes " - " for a colon followed by a space, "-"
	// otherwise.
	ColonSmart ColonReplacement = "smart"
)

// Valid tells a replacement sorraa knows, "" included.
func (c ColonReplacement) Valid() bool {
	return c == "" || slices.Contains([]ColonReplacement{ColonDelete, ColonDash, ColonSpaceDash, ColonSpaceDashSpace, ColonSmart}, c)
}

// MultiEpisodeStyle is how a file of several episodes writes their numbers.
type MultiEpisodeStyle string

// The multi-episode styles, on S01E01 to S01E03; "" is MultiEpisodeScene.
const (
	MultiEpisodeExtend        MultiEpisodeStyle = "extend"         // S01E01-02-03
	MultiEpisodeDuplicate     MultiEpisodeStyle = "duplicate"      // S01E01.S01E02.S01E03
	MultiEpisodeRepeat        MultiEpisodeStyle = "repeat"         // S01E01E02E03
	MultiEpisodeScene         MultiEpisodeStyle = "scene"          // S01E01-E02-E03
	MultiEpisodeRange         MultiEpisodeStyle = "range"          // S01E01-03
	MultiEpisodePrefixedRange MultiEpisodeStyle = "prefixed_range" // S01E01-E03
)

// Valid tells a style sorraa knows, "" included.
func (s MultiEpisodeStyle) Valid() bool {
	return s == "" || slices.Contains([]MultiEpisodeStyle{
		MultiEpisodeExtend, MultiEpisodeDuplicate, MultiEpisodeRepeat, MultiEpisodeScene, MultiEpisodeRange, MultiEpisodePrefixedRange,
	}, s)
}

// NamingTarget is one template of NamingTemplates.
type NamingTarget string

// The templates a token may be listed for.
const (
	NamingTargetMovieFile    NamingTarget = "movie_file"
	NamingTargetMovieFolder  NamingTarget = "movie_folder"
	NamingTargetSeriesFolder NamingTarget = "series_folder"
	NamingTargetSeasonFolder NamingTarget = "season_folder"
	NamingTargetEpisodeFile  NamingTarget = "episode_file"
)

// NamingTokenGroup is where a token is listed.
type NamingTokenGroup string

// The groups of tokens, in the order they are listed.
const (
	TokenGroupMovie        NamingTokenGroup = "movie"
	TokenGroupSeries       NamingTokenGroup = "series"
	TokenGroupIDs          NamingTokenGroup = "ids"
	TokenGroupSeason       NamingTokenGroup = "season"
	TokenGroupEpisode      NamingTokenGroup = "episode"
	TokenGroupAirDate      NamingTokenGroup = "air_date"
	TokenGroupEpisodeTitle NamingTokenGroup = "episode_title"
	TokenGroupQuality      NamingTokenGroup = "quality"
	TokenGroupMediaInfo    NamingTokenGroup = "media_info"
	TokenGroupOther        NamingTokenGroup = "other"
	TokenGroupOriginal     NamingTokenGroup = "original"
	// TokenGroupShort holds sorraa's own tokens: {title}, {season:00}…
	TokenGroupShort NamingTokenGroup = "short"
)

// NamingCase is the case a token asks of its value.
type NamingCase string

// The cases of a token: as the value is, in capitals, in lower case.
const (
	NamingCaseDefault NamingCase = "default"
	NamingCaseUpper   NamingCase = "upper"
	NamingCaseLower   NamingCase = "lower"
)

// NamingTokenInfo is one token as the list of tokens shows it.
type NamingTokenInfo struct {
	// Token is the token as it is put in a template, braces included.
	Token   string
	Group   NamingTokenGroup
	Targets []NamingTarget
	// Known is false for a token sorraa has no value for yet: it writes
	// nothing.
	Known bool
}

// NamingPreset is a ready format for one template.
type NamingPreset struct {
	Target   NamingTarget
	Template string
}

// NamingPresets returns the ready formats, a few per template.
func NamingPresets() []NamingPreset {
	return []NamingPreset{
		{NamingTargetMovieFile, "{Movie Title} ({Release Year}) - {Edition Tags }{[Custom Formats]}{[Quality Full]}{-Release Group}"},
		{NamingTargetMovieFile, "{Movie CleanTitle} {Release Year} - {Edition Tags }{[Custom Formats]}{[Quality Full]}{-Release Group}"},
		{NamingTargetMovieFile, "{Movie.CleanTitle}{.Release.Year}{.Edition.Tags}{.Custom.Formats}{.Quality.Full}{-Release Group}"},
		{NamingTargetMovieFolder, "{Movie Title} ({Release Year})"},
		{NamingTargetMovieFolder, "{Movie CleanTitle} ({Release Year}) {imdb-{ImdbId}}"},
		{NamingTargetMovieFolder, "{Movie CleanTitle} ({Release Year}) [tmdbid-{TmdbId}]"},
		{NamingTargetEpisodeFile, "{Series TitleYear} - S{season:00}E{episode:00} - {Episode CleanTitle} {Quality Full}"},
		{NamingTargetEpisodeFile, "{Series TitleYear} - {season:0}x{episode:00} - {Episode CleanTitle} {Quality Full}"},
		{NamingTargetEpisodeFile, "{Series.CleanTitleYear}.S{season:00}E{episode:00}.{Episode.CleanTitle}.{Quality.Full}"},
		{NamingTargetSeriesFolder, "{Series TitleYear}"},
		{NamingTargetSeriesFolder, "{Series TitleYear} [imdb-{ImdbId}]"},
		{NamingTargetSeriesFolder, "{Series TitleYear} [tvdbid-{TvdbId}]"},
		{NamingTargetSeasonFolder, "Season {season:00}"},
		{NamingTargetSeasonFolder, "Saison {season:00}"},
		{NamingTargetSeasonFolder, "S{season:00}"},
	}
}

// tokenScope says which kinds of media a token names.
type tokenScope uint8

const (
	scopeMovie tokenScope = 1 << iota
	scopeSeries
	scopeBoth = scopeMovie | scopeSeries
)

// arrToken is one of the tokens of Sonarr and Radarr.
type arrToken struct {
	// name is the token as they list it: "Movie Title".
	name  string
	group NamingTokenGroup
	scope tokenScope
	// targets lists the templates the token is shown for; nil for an
	// alias, understood but not shown.
	targets []NamingTarget
	// known is false for a token sorraa has no value for yet.
	known bool
	// titles tells a token that names the media: the file of a film
	// needs one.
	titles bool
	// number is "season", "episode" or "absolute" for a numbered token.
	number string
	// language tells a token whose modifier filters languages.
	language bool
	// formatName tells a token whose modifier is the rest of the token.
	formatName bool
	value      func(c *renderContext, modifier string) string
	pattern    *regexp.Regexp
}

var (
	filmTargets    = []NamingTarget{NamingTargetMovieFile, NamingTargetMovieFolder}
	seriesTargets  = []NamingTarget{NamingTargetEpisodeFile, NamingTargetSeriesFolder}
	idTargets      = []NamingTarget{NamingTargetMovieFile, NamingTargetMovieFolder, NamingTargetEpisodeFile, NamingTargetSeriesFolder}
	seasonTargets  = []NamingTarget{NamingTargetEpisodeFile, NamingTargetSeasonFolder}
	episodeTargets = []NamingTarget{NamingTargetEpisodeFile}
	fileTargets    = []NamingTarget{NamingTargetMovieFile, NamingTargetEpisodeFile}
	filmFile       = []NamingTarget{NamingTargetMovieFile}
)

// arrTokens lists the tokens of Sonarr and Radarr, in the order they are
// shown, as their documentation describes them.
var arrTokens = func() []*arrToken {
	text := func(f func(c *renderContext) string) func(*renderContext, string) string {
		return func(c *renderContext, _ string) string { return f(c) }
	}
	title := func(f func(title string, year int) string) func(*renderContext, string) string {
		return func(c *renderContext, _ string) string { return f(c.media.Title, c.media.Year) }
	}
	none := text(func(*renderContext) string { return "" })
	tokens := []*arrToken{
		{name: "Movie Title", group: TokenGroupMovie, scope: scopeMovie, targets: filmTargets, titles: true, value: title(func(t string, _ int) string { return t })},
		{name: "Movie CleanTitle", group: TokenGroupMovie, scope: scopeMovie, targets: filmTargets, titles: true, value: title(func(t string, _ int) string { return cleanTitle(t) })},
		{name: "Movie TitleThe", group: TokenGroupMovie, scope: scopeMovie, targets: filmTargets, titles: true, value: title(func(t string, _ int) string { return titleThe(t) })},
		{name: "Movie CleanTitleThe", group: TokenGroupMovie, scope: scopeMovie, targets: filmTargets, titles: true, value: title(func(t string, _ int) string { return titleThe(cleanTitle(t)) })},
		{name: "Movie OriginalTitle", group: TokenGroupMovie, scope: scopeMovie, targets: filmTargets, titles: true, value: text(func(c *renderContext) string { return c.media.OriginalTitle })},
		{name: "Movie CleanOriginalTitle", group: TokenGroupMovie, scope: scopeMovie, targets: filmTargets, titles: true, value: text(func(c *renderContext) string { return cleanTitle(c.media.OriginalTitle) })},
		{name: "Movie TitleFirstCharacter", group: TokenGroupMovie, scope: scopeMovie, targets: filmTargets, value: title(func(t string, _ int) string { return firstCharacter(t) })},
		{name: "Movie Collection", group: TokenGroupMovie, scope: scopeMovie, targets: filmTargets, value: none},
		{name: "Movie CollectionThe", group: TokenGroupMovie, scope: scopeMovie, targets: filmTargets, value: none},
		{name: "Movie CleanCollectionThe", group: TokenGroupMovie, scope: scopeMovie, targets: filmTargets, value: none},
		{name: "Movie Certification", group: TokenGroupMovie, scope: scopeMovie, targets: filmTargets, value: none},
		{name: "Release Year", group: TokenGroupMovie, scope: scopeMovie, targets: filmTargets, value: text(func(c *renderContext) string { return positive(c.media.Year) })},

		{name: "Series Title", group: TokenGroupSeries, scope: scopeSeries, targets: seriesTargets, value: title(func(t string, _ int) string { return t })},
		{name: "Series CleanTitle", group: TokenGroupSeries, scope: scopeSeries, targets: seriesTargets, value: title(func(t string, _ int) string { return cleanTitle(t) })},
		{name: "Series TitleYear", group: TokenGroupSeries, scope: scopeSeries, targets: seriesTargets, value: title(withYear)},
		{name: "Series CleanTitleYear", group: TokenGroupSeries, scope: scopeSeries, targets: seriesTargets, value: title(func(t string, y int) string { return joinYear(cleanTitle(withoutYear(t, y)), y) })},
		{name: "Series TitleWithoutYear", group: TokenGroupSeries, scope: scopeSeries, targets: seriesTargets, value: title(withoutYear)},
		{name: "Series CleanTitleWithoutYear", group: TokenGroupSeries, scope: scopeSeries, targets: seriesTargets, value: title(func(t string, y int) string { return cleanTitle(withoutYear(t, y)) })},
		{name: "Series TitleThe", group: TokenGroupSeries, scope: scopeSeries, targets: seriesTargets, value: title(func(t string, _ int) string { return titleThe(t) })},
		{name: "Series CleanTitleThe", group: TokenGroupSeries, scope: scopeSeries, targets: seriesTargets, value: title(func(t string, _ int) string { return titleThe(cleanTitle(t)) })},
		{name: "Series TitleTheYear", group: TokenGroupSeries, scope: scopeSeries, targets: seriesTargets, value: title(func(t string, y int) string { return withYear(titleThe(withoutYear(t, y)), y) })},
		{name: "Series CleanTitleTheYear", group: TokenGroupSeries, scope: scopeSeries, targets: seriesTargets, value: title(func(t string, y int) string { return joinYear(titleThe(cleanTitle(withoutYear(t, y))), y) })},
		{name: "Series TitleTheWithoutYear", group: TokenGroupSeries, scope: scopeSeries, targets: seriesTargets, value: title(func(t string, y int) string { return titleThe(withoutYear(t, y)) })},
		{name: "Series CleanTitleTheWithoutYear", group: TokenGroupSeries, scope: scopeSeries, targets: seriesTargets, value: title(func(t string, y int) string { return titleThe(cleanTitle(withoutYear(t, y))) })},
		{name: "Series TitleFirstCharacter", group: TokenGroupSeries, scope: scopeSeries, targets: seriesTargets, value: title(func(t string, _ int) string { return firstCharacter(t) })},
		{name: "Series Year", group: TokenGroupSeries, scope: scopeSeries, targets: seriesTargets, value: text(func(c *renderContext) string { return positive(c.media.Year) })},

		{name: "ImdbId", group: TokenGroupIDs, scope: scopeBoth, targets: idTargets, value: text(func(c *renderContext) string { return c.media.IMDBID })},
		{name: "TmdbId", group: TokenGroupIDs, scope: scopeBoth, targets: idTargets, value: text(func(c *renderContext) string { return positive(int(c.media.TMDBID)) })},
		{name: "TvdbId", group: TokenGroupIDs, scope: scopeSeries, targets: seriesTargets, value: text(func(c *renderContext) string { return positive(int(c.media.TVDBID)) })},
		{name: "TvMazeId", group: TokenGroupIDs, scope: scopeSeries, targets: seriesTargets, value: none},

		{name: "season", group: TokenGroupSeason, scope: scopeSeries, targets: seasonTargets, number: "season"},
		{name: "episode", group: TokenGroupEpisode, scope: scopeSeries, targets: episodeTargets, number: "episode"},
		{name: "absolute", group: TokenGroupEpisode, scope: scopeSeries, targets: episodeTargets, number: "absolute"},
		{name: "Air-Date", group: TokenGroupAirDate, scope: scopeSeries, targets: episodeTargets, value: text(airDate)},
		{name: "Air Date", group: TokenGroupAirDate, scope: scopeSeries, targets: episodeTargets, value: text(airDate)},
		{name: "Episode Title", group: TokenGroupEpisodeTitle, scope: scopeSeries, targets: episodeTargets, value: text(func(c *renderContext) string { return c.episodeTitles(false) })},
		{name: "Episode CleanTitle", group: TokenGroupEpisodeTitle, scope: scopeSeries, targets: episodeTargets, value: text(func(c *renderContext) string { return c.episodeTitles(true) })},

		{name: "Quality Full", group: TokenGroupQuality, scope: scopeBoth, targets: fileTargets, value: text(func(c *renderContext) string {
			return strings.TrimSpace(arrQualityTitle(c.facts.Quality, c.media.Kind) + " " + revisionName(c.facts))
		})},
		{name: "Quality Title", group: TokenGroupQuality, scope: scopeBoth, targets: fileTargets, value: text(func(c *renderContext) string { return arrQualityTitle(c.facts.Quality, c.media.Kind) })},
		{name: "Quality Proper", group: TokenGroupQuality, scope: scopeBoth, targets: fileTargets, value: text(func(c *renderContext) string { return revisionName(c.facts) })},
		{name: "Quality Real", group: TokenGroupQuality, scope: scopeBoth, targets: fileTargets, value: none},

		{name: "MediaInfo Simple", group: TokenGroupMediaInfo, scope: scopeBoth, targets: fileTargets, value: text(func(c *renderContext) string { return c.simpleMediaInfo() })},
		{name: "MediaInfo Full", group: TokenGroupMediaInfo, scope: scopeBoth, targets: fileTargets, language: true, value: func(c *renderContext, modifier string) string {
			return strings.TrimSpace(c.simpleMediaInfo() + " " + bracketLanguages(audioLanguages(c.facts.Languages, false), modifier))
		}},
		{name: "MediaInfo AudioCodec", group: TokenGroupMediaInfo, scope: scopeBoth, targets: fileTargets, value: text(func(c *renderContext) string { return codecName(c.facts.AudioCodec) })},
		{name: "MediaInfo Audio", group: TokenGroupMediaInfo, scope: scopeBoth, value: text(func(c *renderContext) string { return codecName(c.facts.AudioCodec) })},
		{name: "MediaInfo AudioChannels", group: TokenGroupMediaInfo, scope: scopeBoth, targets: fileTargets, value: text(func(c *renderContext) string { return c.facts.AudioChannels })},
		{name: "MediaInfo AudioLanguages", group: TokenGroupMediaInfo, scope: scopeBoth, targets: fileTargets, language: true, value: func(c *renderContext, modifier string) string {
			return bracketLanguages(audioLanguages(c.facts.Languages, false), modifier)
		}},
		{name: "MediaInfo AudioLanguagesAll", group: TokenGroupMediaInfo, scope: scopeBoth, targets: fileTargets, language: true, value: func(c *renderContext, modifier string) string {
			return bracketLanguages(audioLanguages(c.facts.Languages, true), modifier)
		}},
		{name: "MediaInfo SubtitleLanguages", group: TokenGroupMediaInfo, scope: scopeBoth, targets: fileTargets, language: true, value: func(c *renderContext, modifier string) string {
			return bracketLanguages(audioLanguages(c.facts.SubtitleLanguages, true), modifier)
		}},
		{name: "MediaInfo SubtitleLanguagesAll", group: TokenGroupMediaInfo, scope: scopeBoth, targets: fileTargets, language: true, value: func(c *renderContext, modifier string) string {
			return bracketLanguages(audioLanguages(c.facts.SubtitleLanguages, true), modifier)
		}},
		{name: "MediaInfo VideoCodec", group: TokenGroupMediaInfo, scope: scopeBoth, targets: fileTargets, value: text(func(c *renderContext) string { return videoCodecName(c.facts.VideoCodec) })},
		{name: "MediaInfo Video", group: TokenGroupMediaInfo, scope: scopeBoth, value: text(func(c *renderContext) string { return videoCodecName(c.facts.VideoCodec) })},
		{name: "MediaInfo VideoBitDepth", group: TokenGroupMediaInfo, scope: scopeBoth, targets: fileTargets, value: text(func(c *renderContext) string { return positive(c.facts.BitDepth) })},
		{name: "MediaInfo VideoDynamicRange", group: TokenGroupMediaInfo, scope: scopeBoth, targets: fileTargets, value: text(func(c *renderContext) string {
			if len(c.facts.HDR) == 0 {
				return ""
			}

			return "HDR"
		})},
		{name: "MediaInfo VideoDynamicRangeType", group: TokenGroupMediaInfo, scope: scopeBoth, targets: fileTargets, value: text(func(c *renderContext) string { return dynamicRangeType(c.facts.HDR) })},
		{name: "MediaInfo 3D", group: TokenGroupMediaInfo, scope: scopeBoth, targets: filmFile, value: none},

		{name: "Release Group", group: TokenGroupOther, scope: scopeBoth, targets: fileTargets, value: text(func(c *renderContext) string { return c.facts.Group })},
		{name: "Edition Tags", group: TokenGroupOther, scope: scopeBoth, targets: filmFile, value: text(func(c *renderContext) string { return editionTags(c.facts.Edition) })},
		{name: "Custom Formats", group: TokenGroupOther, scope: scopeBoth, targets: fileTargets, formatName: true, value: func(c *renderContext, modifier string) string {
			return strings.Join(filterFormats(c.facts.Formats, modifier), " ")
		}},
		{name: "Custom Format", group: TokenGroupOther, scope: scopeBoth, targets: fileTargets, formatName: true, value: func(c *renderContext, modifier string) string {
			for _, format := range c.facts.Formats {
				if modifier != "" && strings.EqualFold(format, modifier) {
					return format
				}
			}

			return ""
		}},
		{name: "Release Hash", group: TokenGroupOther, scope: scopeBoth, targets: fileTargets, value: none},
		{name: "Original Title", group: TokenGroupOriginal, scope: scopeBoth, targets: fileTargets, titles: true, value: text(func(c *renderContext) string {
			return cmp.Or(c.facts.ReleaseName, c.facts.OriginalName)
		})},
		{name: "Original Filename", group: TokenGroupOriginal, scope: scopeBoth, targets: fileTargets, titles: true, value: text(func(c *renderContext) string { return c.facts.OriginalName })},
	}
	unknown := []string{"Movie Collection", "Movie CollectionThe", "Movie CleanCollectionThe", "Movie Certification", "TvMazeId", "Quality Real", "MediaInfo 3D", "Release Hash"}
	for _, token := range tokens {
		token.known = !slices.Contains(unknown, token.name)
		words := strings.FieldsFunc(token.name, func(r rune) bool { return strings.ContainsRune(" -", r) })
		for i, word := range words {
			words[i] = regexp.QuoteMeta(word)
		}
		token.pattern = regexp.MustCompile(`(?i)(?:^|[^a-z0-9])(` + strings.Join(words, `[ ._-]?`) + `)(?:[^a-z0-9]|$)`)
	}

	return tokens
}()

// arrTokensByLength lists arrTokens the longest name first, for the most
// precise to be found first.
var arrTokensByLength = func() []*arrToken {
	sorted := slices.Clone(arrTokens)
	slices.SortStableFunc(sorted, func(a, b *arrToken) int { return cmp.Compare(len(b.name), len(a.name)) })

	return sorted
}()

// shortTokenTargets says where sorraa's own tokens are listed.
var shortTokenTargets = map[string][]NamingTarget{
	"title": idTargets, "original_title": idTargets, "year": idTargets, "tmdb_id": idTargets,
	"season": seasonTargets, "episode": episodeTargets, "episode_title": episodeTargets, "air_date": episodeTargets,
}

// NamingTokenCatalog lists the tokens a template may use, theirs first and
// sorraa's own last, each written with the separator (" ", ".", "-" or
// "_") and the case asked, as a click puts it in a template.
func NamingTokenCatalog(separator string, casing NamingCase) []NamingTokenInfo {
	if separator != "." && separator != "-" && separator != "_" {
		separator = " "
	}
	var list []NamingTokenInfo
	for _, token := range arrTokens {
		if token.targets == nil {
			continue
		}
		switch token.number {
		case "season":
			list = append(list, NamingTokenInfo{"{season:0}", token.group, token.targets, true}, NamingTokenInfo{"{season:00}", token.group, token.targets, true})
		case "episode":
			list = append(list, NamingTokenInfo{"{episode:0}", token.group, token.targets, true}, NamingTokenInfo{"{episode:00}", token.group, token.targets, true})
		case "absolute":
			list = append(list, NamingTokenInfo{"{absolute:000}", token.group, token.targets, true})
		default:
			written := token.name
			if token.name == "Custom Format" {
				written += ":FormatName"
			}
			written = strings.ReplaceAll(written, " ", separator)
			switch casing {
			case NamingCaseUpper:
				written = strings.ToUpper(written)
			case NamingCaseLower:
				written = strings.ToLower(written)
			}
			list = append(list, NamingTokenInfo{"{" + written + "}", token.group, token.targets, token.known})
		}
	}
	for _, name := range namingTokens {
		targets, found := shortTokenTargets[name]
		if !found {
			targets = fileTargets
		}
		written := "{" + name + "}"
		if name == "season" || name == "episode" {
			written = "{" + name + ":00}"
		}
		list = append(list, NamingTokenInfo{written, TokenGroupShort, targets, true})
	}

	return list
}

// templatePart is a piece of a template: text written as it is, or a token.
type templatePart struct {
	literal string
	token   *placedToken
}

// placedToken is one token of a template, as it is written there.
type placedToken struct {
	// text is the token as written, braces included.
	text string
	// legacy is the name of one of sorraa's own tokens, or "".
	legacy  string
	padding int
	arr     *arrToken
	// prefix and suffix are the text inside the braces around the name of
	// the token, written only with a value: {-Release Group}.
	prefix, suffix string
	modifier       string
	separator      string
	casing         NamingCase
	// inner is the token inside braces of their own, {imdb-{ImdbId}};
	// before and after are the text around it.
	inner         *placedToken
	before, after string
}

// legacyToken is one of sorraa's own tokens: {name} or {name:000}.
var legacyToken = regexp.MustCompile(`^([a-z_]+)(?::(0+))?$`)

// parseTemplate cuts a template into text and tokens. It returns an error
// wrapping ErrInvalid for a brace that opens no token, a token it does not
// know, or braces more than two deep.
func parseTemplate(text string) ([]templatePart, error) {
	var parts []templatePart
	var literal strings.Builder
	for i := 0; i < len(text); i++ {
		switch text[i] {
		case '}':
			return nil, fmt.Errorf("%w: a brace closes no token", ErrInvalid)
		case '{':
			end, err := closingBrace(text, i)
			if err != nil {
				return nil, err
			}
			token, err := parseToken(text[i : end+1])
			if err != nil {
				return nil, err
			}
			if literal.Len() > 0 {
				parts = append(parts, templatePart{literal: literal.String()})
				literal.Reset()
			}
			parts = append(parts, templatePart{token: token})
			i = end
		default:
			literal.WriteByte(text[i])
		}
	}
	if literal.Len() > 0 {
		parts = append(parts, templatePart{literal: literal.String()})
	}

	return parts, nil
}

// closingBrace returns where the token opened at start closes.
func closingBrace(text string, start int) (int, error) {
	depth := 0
	for i := start; i < len(text); i++ {
		switch text[i] {
		case '{':
			depth++
			if depth > 2 {
				return 0, fmt.Errorf("%w: a brace opens a token inside a token inside a token", ErrInvalid)
			}
		case '}':
			depth--
			if depth == 0 {
				return i, nil
			}
		}
	}

	return 0, fmt.Errorf("%w: a brace opens a token that is not closed", ErrInvalid)
}

// parseToken reads one token, its braces included.
func parseToken(text string) (*placedToken, error) {
	body := text[1 : len(text)-1]
	if open := strings.IndexByte(body, '{'); open >= 0 {
		end := strings.LastIndexByte(body, '}')
		before, inner, after := body[:open], body[open:end+1], body[end+1:]
		if strings.ContainsAny(before+after, "{}") || strings.Count(inner, "{") != 1 {
			return nil, fmt.Errorf("%w: %s holds more than one token", ErrInvalid, text)
		}
		token, err := parseToken(inner)
		if err != nil {
			return nil, err
		}

		return &placedToken{text: text, inner: token, before: before, after: after}, nil
	}

	if match := legacyToken.FindStringSubmatch(body); match != nil && slices.Contains(namingTokens, match[1]) {
		return &placedToken{text: text, legacy: match[1], padding: len(match[2])}, nil
	}

	for _, token := range arrTokensByLength {
		at := token.pattern.FindStringSubmatchIndex(body)
		if at == nil {
			continue
		}
		name := body[at[2]:at[3]]
		placed := &placedToken{text: text, arr: token, prefix: body[:at[2]], separator: " ", casing: NamingCaseDefault}
		if cut := strings.IndexAny(name, " ._-"); cut >= 0 {
			placed.separator = name[cut : cut+1]
		}
		if letters := strings.Map(func(r rune) rune {
			if unicode.IsLetter(r) {
				return r
			}

			return -1
		}, name); token.number == "" && letters != "" {
			switch letters {
			case strings.ToUpper(letters):
				placed.casing = NamingCaseUpper
			case strings.ToLower(letters):
				placed.casing = NamingCaseLower
			}
		}
		rest := body[at[3]:]
		if strings.HasPrefix(rest, ":") {
			placed.modifier, placed.suffix = modifierOf(token, rest[1:])
		} else {
			placed.suffix = rest
		}
		// Text inside the braces is punctuation: a word beside the name
		// is a token misspelled, {Episode Titel}, not a number with text.
		if strings.ContainsFunc(placed.prefix+placed.suffix, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }) {
			continue
		}
		if token.number != "" {
			if strings.Trim(placed.modifier, "0") != "" {
				return nil, fmt.Errorf("%w: %s pads with zeros only, like {season:00}", ErrInvalid, text)
			}
			placed.padding = len(placed.modifier)
		}

		return placed, nil
	}

	return nil, fmt.Errorf("%w: the unknown token %s", ErrInvalid, text)
}

// modifierOf cuts what follows the colon of a token into its modifier and
// the text written after the value.
func modifierOf(token *arrToken, rest string) (modifier, suffix string) {
	if token.formatName {
		// The name of a format may hold spaces: the modifier runs to the
		// end, but what closes a bracket around the token is text.
		trimmed := strings.TrimRight(rest, "])} ")

		return strings.TrimSpace(trimmed), rest[len(trimmed):]
	}
	end := strings.IndexFunc(rest, func(r rune) bool { return !modifierRune(r) })
	if end < 0 {
		end = len(rest)
	}

	return rest[:end], rest[end:]
}

// modifierRune tells what a modifier is written with: letters, digits,
// "+", "," and "-" (:30, :-30, :FR+EN, :-EN).
func modifierRune(r rune) bool {
	return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("+,-", r)
}

// tokens returns every token of the parts, those inside braces of their own
// included.
func tokensOf(parts []templatePart) []*placedToken {
	var tokens []*placedToken
	for _, part := range parts {
		for token := part.token; token != nil; token = token.inner {
			tokens = append(tokens, token)
		}
	}

	return tokens
}

// renderContext is what the tokens of a template stand for.
type renderContext struct {
	media Media
	// episodes are numbered in the order the media follows, aired in the
	// aired order.
	episodes []Unit
	aired    []Unit
	facts    FileFacts
	options  NamingOptions
	style    MultiEpisodeStyle
	legacy   namingValues
	// season is the season number as written, with the letters written
	// before it: what the duplicate style repeats.
	season string
}

// render writes the parts of a template, before it is tidied.
func (c *renderContext) render(parts []templatePart) string {
	var out strings.Builder
	for i, part := range parts {
		if part.token == nil {
			out.WriteString(part.literal)

			continue
		}
		before := ""
		if i > 0 && parts[i-1].token == nil {
			before = parts[i-1].literal
		}
		value := c.token(part.token, before)
		if value == "" && part.token.legacy != "" {
			// What led to a value that is not there goes with it:
			// "Title - " before a missing episode title.
			kept := strings.TrimRight(out.String(), " -._")
			out.Reset()
			out.WriteString(kept)
		}
		out.WriteString(value)
	}

	return out.String()
}

// token writes one token; before is the text written just before it.
func (c *renderContext) token(token *placedToken, before string) string {
	switch {
	case token.inner != nil:
		value := c.token(token.inner, "")
		if value == "" {
			return ""
		}

		return "{" + token.before + value + token.after + "}"
	case token.legacy == "season" || token.arr != nil && token.arr.number == "season":
		if len(c.episodes) == 0 {
			return ""
		}
		value := c.numbers([]int{c.episodes[0].SeasonNumber}, token.padding, before)
		c.season = trailingLetters(before) + value

		return wrap(token, value)
	case token.legacy == "episode" || token.arr != nil && token.arr.number == "episode":
		numbers := make([]int, 0, len(c.episodes))
		for _, episode := range c.episodes {
			numbers = append(numbers, episode.EpisodeNumber)
		}

		return wrap(token, c.numbers(numbers, token.padding, before))
	case token.arr != nil && token.arr.number == "absolute":
		return wrap(token, c.numbers(c.absoluteNumbers(), token.padding, before))
	case token.legacy != "":
		return c.legacy.render(token.legacy, token.padding, c.options)
	}

	value := safe(token.arr.value(c, token.modifier), c.options)
	if limit, err := strconv.Atoi(token.modifier); err == nil && limit != 0 && !token.arr.language && !token.arr.formatName {
		value = truncateValue(value, limit)
	}
	if token.separator != " " {
		value = strings.ReplaceAll(value, " ", token.separator)
	}
	switch token.casing {
	case NamingCaseUpper:
		value = strings.ToUpper(value)
	case NamingCaseLower:
		value = strings.ToLower(value)
	case NamingCaseDefault:
	}

	return wrap(token, value)
}

// wrap writes the text a token holds around its value, or nothing.
func wrap(token *placedToken, value string) string {
	if value == "" {
		return ""
	}

	return token.prefix + value + token.suffix
}

// numbers writes the numbers of a token, padded, in the multi-episode
// style: what the style repeats before a number is the text written before
// the token.
func (c *renderContext) numbers(numbers []int, padding int, before string) string {
	if len(numbers) == 0 {
		return ""
	}
	written := make([]string, 0, len(numbers))
	for _, number := range numbers {
		text := strconv.Itoa(number)
		if missing := padding - len(text); missing > 0 {
			text = strings.Repeat("0", missing) + text
		}
		written = append(written, text)
	}
	first, rest, last := written[0], written[1:], written[len(written)-1]
	if len(rest) == 0 {
		return first
	}

	var out strings.Builder
	out.WriteString(first)
	switch c.style {
	case MultiEpisodeExtend:
		for _, number := range rest {
			out.WriteString("-" + number)
		}
	case MultiEpisodeDuplicate:
		for _, number := range rest {
			out.WriteString("." + c.season + before + number)
		}
	case MultiEpisodeRepeat:
		for _, number := range rest {
			out.WriteString(before + number)
		}
	case MultiEpisodeRange:
		out.WriteString("-" + last)
	case MultiEpisodePrefixedRange:
		out.WriteString("-" + before + last)
	case MultiEpisodeScene:
		fallthrough
	default:
		for _, number := range rest {
			out.WriteString("-" + before + number)
		}
	}

	return out.String()
}

// absoluteNumbers counts each episode from the first of the series, the
// specials aside; none when one of them is not among the units of the
// media.
func (c *renderContext) absoluteNumbers() []int {
	var all []Unit
	for _, unit := range c.media.Units {
		if unit.Kind == UnitKindEpisode && unit.SeasonNumber > 0 {
			all = append(all, unit)
		}
	}
	slices.SortFunc(all, func(a, b Unit) int {
		return cmp.Or(cmp.Compare(a.SeasonNumber, b.SeasonNumber), cmp.Compare(a.EpisodeNumber, b.EpisodeNumber))
	})
	numbers := make([]int, 0, len(c.aired))
	for _, episode := range c.aired {
		at := slices.IndexFunc(all, func(unit Unit) bool {
			return unit.SeasonNumber == episode.SeasonNumber && unit.EpisodeNumber == episode.EpisodeNumber
		})
		if at < 0 {
			return nil
		}
		numbers = append(numbers, at+1)
	}

	return numbers
}

// episodeTitles joins the titles of the episodes of a file, each made
// fit for a name on its own.
func (c *renderContext) episodeTitles(clean bool) string {
	titles := make([]string, 0, len(c.episodes))
	for _, episode := range c.episodes {
		title := episode.NamingTitle()
		if clean {
			title = cleanTitle(title)
		}
		titles = append(titles, safe(title, c.options))
	}

	return strings.Join(titles, " + ")
}

func (c *renderContext) simpleMediaInfo() string {
	return strings.TrimSpace(videoCodecName(c.facts.VideoCodec) + " " + codecName(c.facts.AudioCodec))
}

func airDate(c *renderContext) string {
	if len(c.episodes) == 0 || c.episodes[0].ReleaseDate.IsZero() {
		return ""
	}

	return c.episodes[0].ReleaseDate.Format("2006 01 02")
}

// trailingLetters returns the letters text ends with: "S" of " - S".
func trailingLetters(text string) string {
	cut := len(text)
	for cut > 0 {
		r, size := utf8.DecodeLastRuneInString(text[:cut])
		if !unicode.IsLetter(r) {
			break
		}
		cut -= size
	}

	return text[cut:]
}

// truncateValue keeps at most limit bytes of a value, its ellipsis
// included: the start for a positive limit, the end for a negative one.
func truncateValue(value string, limit int) string {
	const ellipsis = "…"
	size := limit
	if size < 0 {
		size = -size
	}
	if len(value) <= size {
		return value
	}
	keep := size - len(ellipsis)
	if keep <= 0 {
		return ""
	}
	if limit > 0 {
		cut := keep
		for cut > 0 && !utf8.RuneStart(value[cut]) {
			cut--
		}

		return strings.TrimRight(value[:cut], " ") + ellipsis
	}
	cut := len(value) - keep
	for cut < len(value) && !utf8.RuneStart(value[cut]) {
		cut++
	}

	return ellipsis + strings.TrimLeft(value[cut:], " ")
}

func positive(number int) string {
	if number <= 0 {
		return ""
	}

	return strconv.Itoa(number)
}

// leadingArticles are what TitleThe moves to the end of a title.
var leadingArticles = []string{"The", "A", "An"}

// titleThe moves the article a title opens with to its end: "Matrix, The".
func titleThe(title string) string {
	for _, article := range leadingArticles {
		if len(title) > len(article)+1 && strings.EqualFold(title[:len(article)], article) && title[len(article)] == ' ' {
			return strings.TrimSpace(title[len(article)+1:]) + ", " + title[:len(article)]
		}
	}

	return title
}

// cleanTitle drops from a title the punctuation a clean name leaves out:
// brackets, an apostrophe before an s, a colon, question mark or comma
// ending a word, a sign standing alone between spaces; "&" becomes "and".
func cleanTitle(title string) string {
	text := strings.NewReplacer("&", "and", "/", " ", `\`, " ").Replace(title)
	text = strings.Map(func(r rune) rune {
		if strings.ContainsRune("()[]{}", r) {
			return -1
		}

		return r
	}, text)
	words := strings.Fields(text)
	kept := make([]string, 0, len(words))
	for _, word := range words {
		if utf8.RuneCountInString(word) == 1 && strings.ContainsAny(word, ",<>;:'\"|`~!?@$%^*-_=") {
			continue
		}
		var out strings.Builder
		for i, r := range word {
			if strings.ContainsRune(`':?,’`, r) {
				if rest := word[i+utf8.RuneLen(r):]; rest == "" || rest == "s" || rest == "m" {
					continue
				}
			}
			out.WriteRune(r)
		}
		if out.Len() > 0 {
			kept = append(kept, out.String())
		}
	}

	return strings.Join(kept, " ")
}

// withoutYear takes off a title the year it ends with: "Doctor Who (2005)".
func withoutYear(title string, year int) string {
	if year == 0 {
		return title
	}

	return strings.TrimSpace(strings.TrimSuffix(title, "("+strconv.Itoa(year)+")"))
}

// withYear writes a title with its year between brackets, once.
func withYear(title string, year int) string {
	if year == 0 {
		return title
	}

	return withoutYear(title, year) + " (" + strconv.Itoa(year) + ")"
}

// joinYear writes a year after a clean title.
func joinYear(title string, year int) string {
	return strings.TrimSpace(title + " " + positive(year))
}

func firstCharacter(title string) string {
	for _, r := range titleThe(title) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return strings.ToUpper(string(r))
		}
	}

	return ""
}

// arrQualityNames is how Radarr and Sonarr write a quality.
var arrQualityNames = map[Quality]string{
	QualityBluray2160p: "Bluray-2160p", QualityWebDL2160p: "WEBDL-2160p", QualityWebRip2160p: "WEBRip-2160p", QualityHDTV2160p: "HDTV-2160p",
	QualityBluray1080p: "Bluray-1080p", QualityWebDL1080p: "WEBDL-1080p", QualityWebRip1080p: "WEBRip-1080p", QualityHDTV1080p: "HDTV-1080p",
	QualityBluray720p: "Bluray-720p", QualityWebDL720p: "WEBDL-720p", QualityWebRip720p: "WEBRip-720p", QualityHDTV720p: "HDTV-720p",
	QualityBluray480p: "Bluray-480p", QualityWebDL480p: "WEBDL-480p", QualityWebRip480p: "WEBRip-480p",
	QualityDVD: "DVD", QualitySDTV: "SDTV", QualityScreener: "DVDSCR", QualityTelecine: "TELECINE", QualityTelesync: "TELESYNC", QualityCam: "CAM",
}

// arrQualityTitle writes a quality as Radarr does for a film and Sonarr
// for an episode: they write a remux differently.
func arrQualityTitle(quality Quality, kind MediaKind) string {
	switch quality {
	case QualityRemux2160p, QualityRemux1080p:
		resolution := strings.TrimPrefix(string(quality), "remux-")
		if kind == MediaKindSeries {
			return "Bluray-" + resolution + " Remux"
		}

		return "Remux-" + resolution
	default:
		return arrQualityNames[quality]
	}
}

// revisionName names a second release of the same file: Proper or Repack.
func revisionName(facts FileFacts) string {
	switch {
	case facts.Repack:
		return "Repack"
	case facts.Proper:
		return "Proper"
	default:
		return ""
	}
}

// videoCodecName writes a video codec as media info does: x264, h265, AV1.
func videoCodecName(codec string) string {
	switch codec {
	case "x264", "x265", "h264", "h265":
		return codec
	default:
		return codecName(codec)
	}
}

// dynamicRanges is how each HDR format is written, in the order written.
var dynamicRanges = []struct{ format, name string }{
	{"dv", "DV"}, {"hdr10", "HDR10"}, {"hdr10plus", "HDR10Plus"}, {"hlg", "HLG"},
}

func dynamicRangeType(formats []string) string {
	var names []string
	for _, known := range dynamicRanges {
		if slices.Contains(formats, known.format) {
			names = append(names, known.name)
		}
	}

	return strings.Join(names, " ")
}

// editionTags writes an edition with capitals: "Director's Cut", "IMAX".
func editionTags(edition string) string {
	words := strings.Fields(edition)
	for i, word := range words {
		if strings.EqualFold(word, "imax") {
			words[i] = "IMAX"

			continue
		}
		r, size := utf8.DecodeRuneInString(word)
		words[i] = string(unicode.ToUpper(r)) + word[size:]
	}

	return strings.Join(words, " ")
}

// audioLanguages returns the languages of a file as written in a name, in
// capitals; all is false for AudioLanguages, which leaves out English
// alone.
func audioLanguages(languages []string, all bool) []string {
	codes := make([]string, 0, len(languages))
	for _, language := range languages {
		if language == LanguageMulti || language == LanguageOriginal || language == "" {
			continue
		}
		code := strings.ToUpper(language)
		if !slices.Contains(codes, code) {
			codes = append(codes, code)
		}
	}
	if !all && len(codes) == 1 && codes[0] == "EN" {
		return nil
	}

	return codes
}

// bracketLanguages writes languages as [FR+EN], filtered by a modifier:
// FR+EN keeps those, -EN leaves them out, and a final + writes "--" for
// what was left out.
func bracketLanguages(codes []string, modifier string) string {
	if len(codes) == 0 {
		return ""
	}
	marked := strings.HasSuffix(modifier, "+")
	modifier = strings.TrimSuffix(modifier, "+")
	kept := codes
	if modifier != "" {
		exclude := strings.HasPrefix(modifier, "-")
		listed := strings.Split(strings.ToUpper(strings.TrimPrefix(modifier, "-")), "+")
		kept = slices.DeleteFunc(slices.Clone(codes), func(code string) bool { return slices.Contains(listed, code) == exclude })
	}
	switch {
	case marked && len(kept) == 0:
		return "[--]"
	case marked && len(kept) < len(codes):
		return "[" + strings.Join(kept, "+") + "+--]"
	case len(kept) == 0:
		return ""
	default:
		return "[" + strings.Join(kept, "+") + "]"
	}
}

// filterFormats keeps the formats a modifier names, A,B, or leaves out
// those it names after a dash, -A,B.
func filterFormats(formats []string, modifier string) []string {
	if modifier == "" {
		return formats
	}
	exclude := strings.HasPrefix(modifier, "-")
	listed := strings.Split(strings.TrimPrefix(modifier, "-"), ",")

	return slices.DeleteFunc(slices.Clone(formats), func(format string) bool {
		named := slices.ContainsFunc(listed, func(name string) bool { return strings.EqualFold(strings.TrimSpace(name), format) })

		return named == exclude
	})
}
