package core

import (
	"fmt"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// NamingTemplates says what the files of the library are called (EF-31).
// A template is text with tokens between braces: sorraa's own, those of
// NamingTokens ({title}, {season:00}, {quality}...), and those of Sonarr
// and Radarr ({Movie Title}, {Quality Full}..., ADR 0042). A number can be
// padded: {season:00}. A token whose value is unknown leaves nothing.
type NamingTemplates struct {
	// MovieFolder is the folder of a film in its root folder; MovieFile
	// the name of its file, without extension.
	MovieFolder string
	MovieFile   string
	// SeriesFolder is the folder of a series in its root folder,
	// SeasonFolder the folder of a season in it, SpecialsFolder the folder
	// of season 0, EpisodeFile the name of the file of an episode, without
	// extension.
	SeriesFolder   string
	SeasonFolder   string
	SpecialsFolder string
	EpisodeFile    string
	// Movies and Series are how the files of each kind are named beside
	// their templates; MultiEpisode how a file of several episodes writes
	// their numbers.
	Movies       NamingOptions
	Series       NamingOptions
	MultiEpisode MultiEpisodeStyle
}

// DefaultNaming returns the templates of a new installation.
func DefaultNaming() NamingTemplates {
	return NamingTemplates{
		MovieFolder:    "",
		MovieFile:      "{title} ({year}) {quality}",
		SeriesFolder:   "{title} ({year})",
		SeasonFolder:   "Season {season:00}",
		SpecialsFolder: DefaultSpecialsFolder,
		EpisodeFile:    "{title} - S{season:00}E{episode:00} - {episode_title} {quality}",
		Movies:         NamingOptions{Colon: ColonSpaceDash},
		Series:         NamingOptions{Colon: ColonSpaceDash},
		MultiEpisode:   MultiEpisodeScene,
	}
}

// FileFacts is what is known of a file that takes part in its name.
type FileFacts struct {
	Quality Quality
	// Proper and Repack tell a second release of the same file.
	Proper  bool
	Repack  bool
	Group   string
	Edition string
	// Source, Resolution, VideoCodec, AudioCodec, AudioChannels, HDR,
	// BitDepth and Languages are what the name of the file or of its
	// release states, as in ReleaseInfo; each is empty when it does not.
	Source        Source
	Resolution    int
	VideoCodec    string
	AudioCodec    string
	AudioChannels string
	HDR           []string
	BitDepth      int
	Languages     []string
	// SubtitleLanguages lists the languages of the subtitles of the file.
	SubtitleLanguages []string
	// Formats names the custom formats of the file that ask to be written
	// in its name (ADR 0038).
	Formats []string
	// ReleaseName is the name of the release the file came from.
	ReleaseName string
	// OriginalName is the name of the file as it came, without extension.
	OriginalName string
	// KeptName is the name the file keeps, without extension, when its
	// kind of media is not renamed (NamingOptions.KeepNames); empty to
	// name it by its template all the same.
	KeptName string
	// Extension is the extension of the file, with or without its dot.
	Extension string
}

// FileFactsFrom builds FileFacts for an existing library file by merging what
// the library stored (quality, languages, release name) with what parsing the
// filename or release name found.
func FileFactsFrom(file MediaFile, parsed ReleaseInfo, extension string) FileFacts {
	quality := file.Quality
	if quality == "" || quality == QualityUnknown {
		quality = parsed.Quality()
	}
	source, resolution := parsed.Source, parsed.Resolution
	if (source == "" || resolution == 0) && quality != "" && quality != QualityUnknown {
		qSource, qRes, _ := quality.SourceAndResolution()
		if source == "" {
			source = qSource
		}
		if resolution == 0 {
			resolution = qRes
		}
	}
	languages := file.Languages
	if len(languages) == 0 {
		languages = parsed.Languages
	}
	subtitles := file.SubtitleLanguages
	if len(subtitles) == 0 {
		subtitles = parsed.SubtitleLanguages
	}

	return FileFacts{
		Quality:           quality,
		Proper:            parsed.Proper,
		Repack:            parsed.Repack,
		Group:             parsed.Group,
		Edition:           parsed.Edition,
		Source:            source,
		Resolution:        resolution,
		VideoCodec:        parsed.VideoCodec,
		AudioCodec:        parsed.AudioCodec,
		AudioChannels:     parsed.AudioChannels,
		HDR:               slices.Clone(parsed.HDR),
		BitDepth:          parsed.BitDepth,
		Languages:         slices.Clone(languages),
		SubtitleLanguages: slices.Clone(subtitles),
		ReleaseName:       file.ReleaseName,
		OriginalName:      strings.TrimSuffix(path.Base(file.Path), path.Ext(file.Path)),
		Extension:         extension,
	}
}

const (
	maxTemplateLength = 255
	// maxNameBytes bounds a folder or file name, under the 255 bytes most
	// file systems allow.
	maxNameBytes = 200
	// DefaultSpecialsFolder is the folder of season 0 of a new
	// installation.
	DefaultSpecialsFolder = "Specials"
)

// namingTokens lists sorraa's own tokens.
var namingTokens = []string{
	"title", "original_title", "year", "tmdb_id",
	"season", "episode", "episode_title", "air_date",
	"quality", "source", "resolution", "hdr", "video_codec", "audio_codec", "audio_channels", "languages", "formats",
	"group", "edition", "release",
}

// NamingTokens lists sorraa's own tokens, in the order they are shown: the
// media, the episode, then the file. NamingTokenCatalog lists all of them.
func NamingTokens() []string {
	return slices.Clone(namingTokens)
}

// Validate checks the templates and the options. It returns an error
// wrapping ErrInvalid.
func (n NamingTemplates) Validate() error {
	templates := []struct {
		what, text string
		kind       MediaKind
		needs      string
		optional   bool
	}{
		{"the folder of a film", n.MovieFolder, MediaKindMovie, "", true},
		{"the file of a film", n.MovieFile, MediaKindMovie, "title", false},
		{"the folder of a series", n.SeriesFolder, MediaKindSeries, "", false},
		{"the folder of a season", n.SeasonFolder, MediaKindSeries, "", false},
		{"the folder of the specials", n.SpecialsFolder, MediaKindSeries, "", false},
		{"the file of an episode", n.EpisodeFile, MediaKindSeries, "episode", false},
	}
	for _, template := range templates {
		text := strings.TrimSpace(template.text)
		if text == "" {
			if template.optional {
				continue
			}

			return fmt.Errorf("%w: %s needs a template of at most %d characters", ErrInvalid, template.what, maxTemplateLength)
		}
		if len(text) > maxTemplateLength {
			return fmt.Errorf("%w: %s needs a template of at most %d characters", ErrInvalid, template.what, maxTemplateLength)
		}
		if strings.ContainsAny(text, `/\`) {
			return fmt.Errorf("%w: %s names one folder or file: no / nor \\", ErrInvalid, template.what)
		}
		parts, err := parseTemplate(text)
		if err != nil {
			return fmt.Errorf("%s: %w", template.what, err)
		}
		if err := checkTokens(template.what, template.kind, template.needs, tokensOf(parts)); err != nil {
			return err
		}
	}
	for _, options := range []NamingOptions{n.Movies, n.Series} {
		if !options.Colon.Valid() {
			return fmt.Errorf("%w: unknown colon replacement %q", ErrInvalid, options.Colon)
		}
	}
	if !n.MultiEpisode.Valid() {
		return fmt.Errorf("%w: unknown multi-episode style %q", ErrInvalid, n.MultiEpisode)
	}

	return nil
}

// checkTokens refuses a token of the other kind of media, and a template of
// a file without what it needs: a title for a film, a season and an episode
// for an episode.
func checkTokens(what string, kind MediaKind, needs string, tokens []*placedToken) error {
	scope := scopeMovie
	if kind == MediaKindSeries {
		scope = scopeSeries
	}
	var title, season, episode bool
	for _, token := range tokens {
		switch {
		case token.legacy != "":
			title = title || token.legacy == "title"
			season = season || token.legacy == "season"
			episode = episode || token.legacy == "episode"
		case token.arr != nil:
			if token.arr.scope&scope == 0 {
				return fmt.Errorf("%w: %s uses %s, a token of the other kind of media", ErrInvalid, what, token.text)
			}
			title = title || token.arr.titles
			season = season || token.arr.number == "season"
			episode = episode || token.arr.number == "episode"
		}
	}
	switch {
	case needs == "title" && !title:
		return fmt.Errorf("%w: %s needs a title token, such as {Movie Title} or {title}", ErrInvalid, what)
	case needs == "episode" && (!season || !episode):
		return fmt.Errorf("%w: %s needs {season:00} and {episode:00}", ErrInvalid, what)
	}

	return nil
}

// MoviePath returns where the file of a film goes, from its root folder:
// its file name directly in the root folder when MovieFolder is empty, or
// its folder and file name separated by a slash.
func (n NamingTemplates) MoviePath(media Media, facts FileFacts) string {
	c := n.context(media, nil, facts, n.Movies)
	file := c.fileName(n.MovieFile)
	if strings.TrimSpace(n.MovieFolder) == "" {
		return file
	}

	return c.name(n.MovieFolder, "") + "/" + file
}

// EpisodePath returns where the file of one or several episodes of the
// same season goes, from the root folder of the series: the folder of the
// series, the folder of the season and the file name, separated by slashes.
// Seasons and episodes are numbered in the order the series follows: its
// episode group when one is chosen, the aired order otherwise (ADR 0069).
// It returns "" without episodes.
func (n NamingTemplates) EpisodePath(media Media, episodes []Unit, facts FileFacts) string {
	if len(episodes) == 0 {
		return ""
	}
	c := n.context(media, episodes, facts, n.Series)
	season := n.SeasonFolder
	if c.episodes[0].SeasonNumber == 0 {
		season = n.SpecialsFolder
	}

	return c.name(n.SeriesFolder, "") + "/" + c.name(season, "") + "/" + c.fileName(n.EpisodeFile)
}

// RenderTemplate writes one template on a media, its episodes for a series,
// and a file, tidied, without extension: "" when nothing has a value.
func (n NamingTemplates) RenderTemplate(template string, media Media, episodes []Unit, facts FileFacts) string {
	options := n.Movies
	if media.Kind == MediaKindSeries {
		options = n.Series
	}
	parts, err := parseTemplate(strings.TrimSpace(template))
	if err != nil {
		return ""
	}

	return tidy(n.context(media, episodes, facts, options).render(parts))
}

// context gathers what the tokens stand for. The episodes are numbered in
// the order the media follows; aired keeps their numbers of the aired order.
func (n NamingTemplates) context(media Media, episodes []Unit, facts FileFacts, options NamingOptions) *renderContext {
	c := &renderContext{
		media: media, episodes: media.inOrder(episodes), aired: episodes, facts: facts, options: options, style: n.MultiEpisode, legacy: facts.values(media),
	}
	if len(episodes) > 0 {
		titles := make([]string, 0, len(episodes))
		for _, episode := range c.episodes {
			// Each title is tidied on its own: "Bag..." then "...And"
			// would otherwise meet as dots around the plus.
			titles = append(titles, safe(episode.NamingTitle(), options))
		}
		c.legacy.texts["episode_title"] = strings.Join(titles, " + ")
		if aired := episodes[0].ReleaseDate; !aired.IsZero() {
			c.legacy.texts["air_date"] = aired.Format("2006-01-02")
		}
	}

	return c
}

// fileName names a file by its template, or keeps the name it came with
// when its kind of media is not renamed.
func (c *renderContext) fileName(template string) string {
	if kept := strings.TrimSpace(c.facts.KeptName); c.options.KeepNames && kept != "" {
		return finish(safe(kept, c.options), c.facts.Extension)
	}

	return c.name(template, c.facts.Extension)
}

// name renders a template into one folder or file name a file system
// accepts, with the extension given.
func (c *renderContext) name(template string, extension string) string {
	parts, err := parseTemplate(strings.TrimSpace(template))
	if err != nil {
		// Templates are checked when they are saved: one that does not
		// read is written as text, its braces dropped.
		parts = []templatePart{{literal: strings.NewReplacer("{", "", "}", "").Replace(template)}}
	}

	return finish(tidy(c.render(parts)), extension)
}

// finish makes a name fit a file system, with the extension given.
func finish(base, extension string) string {
	extension = cleanExtension(extension)
	base = truncate(base, maxNameBytes-len(extension))
	if base == "" {
		base = "_"
	}
	if reservedName(base) {
		base = "_" + base
	}

	return base + extension
}

// placeholderTitle matches what a metadata source writes for an episode it
// has no name for yet: "TBA", "Episode 4", "Épisode 4".
var placeholderTitle = regexp.MustCompile(`(?i)^\s*(tba|tbd|to be announced|to be determined|à déterminer|a determiner|(episode|épisode|ep\.?)\s*#?\d+)\s*$`)

// HasTitle tells whether the source has given the episode a name of its own.
func (u Unit) HasTitle() bool {
	return strings.TrimSpace(u.Title) != "" && !placeholderTitle.MatchString(u.Title)
}

// NamingTitle is the title an episode takes in a file name: its own, or
// "Episode 4" while the source has none, so that an import never waits for
// a name (EF-31).
func (u Unit) NamingTitle() string {
	if u.HasTitle() {
		return u.Title
	}

	return "Episode " + strconv.Itoa(u.EpisodeNumber)
}

// RenamedEpisodePath returns the path of the file at current once the
// titles of its episodes went from before to after, and whether it changed.
// Only a name that carries the provisional title of every episode is
// renamed: a file the user named otherwise, or whose template has no
// {episode_title}, stays as it is. Folders are never touched. The
// provisional title is read in the order media follows.
func RenamedEpisodePath(current string, media Media, before, after []Unit) (string, bool) {
	if len(before) == 0 || len(before) != len(after) {
		return "", false
	}
	before, after = media.inOrder(before), media.inOrder(after)
	var old, fresh []string
	for i := range before {
		if before[i].HasTitle() || !after[i].HasTitle() {
			return "", false
		}
		old = append(old, safe(before[i].NamingTitle(), NamingOptions{}))
		fresh = append(fresh, safe(after[i].NamingTitle(), NamingOptions{}))
	}
	oldTitle, newTitle := strings.Join(old, " + "), strings.Join(fresh, " + ")

	cut := strings.LastIndex(current, "/") + 1
	folder, file := current[:cut], current[cut:]
	if !strings.Contains(file, oldTitle) {
		return "", false
	}
	file = tidy(strings.Replace(file, oldTitle, newTitle, 1))
	// The extension went through tidy with the rest: it stays as it was.
	renamed := folder + truncate(file, maxNameBytes)
	if ext := cleanExtension(path.Ext(current)); ext != "" && !strings.HasSuffix(renamed, ext) {
		return "", false
	}

	return renamed, renamed != current
}

// namingValues is what the tokens of a template stand for.
type namingValues struct {
	texts map[string]string
	// numbers holds the tokens that can be padded; several numbers are
	// several episodes in one file.
	numbers map[string][]int
}

func (f FileFacts) values(media Media) namingValues {
	values := namingValues{
		texts: map[string]string{
			"title":          media.Title,
			"original_title": media.OriginalTitle,
			"group":          f.Group,
			"edition":        f.Edition,
			"release":        f.ReleaseName,
			"source":         sourceNames[f.Source],
			"video_codec":    codecName(f.VideoCodec),
			"audio_codec":    codecName(f.AudioCodec),
			"audio_channels": f.AudioChannels,
			"hdr":            strings.ToUpper(strings.Join(f.HDR, " ")),
			"languages":      strings.ToUpper(strings.Join(f.Languages, "+")),
			"formats":        strings.Join(f.Formats, " "),
		},
		numbers: map[string][]int{},
	}
	if media.Year != 0 {
		values.numbers["year"] = []int{media.Year}
	}
	if media.TMDBID != 0 {
		values.numbers["tmdb_id"] = []int{int(media.TMDBID)}
	}
	if f.Resolution > 0 {
		values.texts["resolution"] = strconv.Itoa(f.Resolution) + "p"
	}
	for _, definition := range qualityDefinitions {
		if definition.Quality == f.Quality && f.Quality != QualityUnknown {
			values.texts["quality"] = strings.ReplaceAll(definition.Name, " ", "-")
		}
	}

	return values
}

// sourceNames is how a source is written in a name.
var sourceNames = map[Source]string{
	SourceCam: "CAM", SourceTelesync: "TS", SourceTelecine: "TC", SourceScreener: "SCR", SourceDVD: "DVD",
	SourceTV: "HDTV", SourceWebRip: "WEBRip", SourceWebDL: "WEB-DL", SourceBluray: "Bluray",
}

// codecNames is how the codecs that are not plain capitals are written.
var codecNames = map[string]string{
	"truehd": "TrueHD", "dts-x": "DTS-X", "dts-hd": "DTS-HD", "xvid": "XviD", "opus": "Opus",
}

// codecName writes a codec the way release names do: H265, TrueHD.
func codecName(codec string) string {
	if written, found := codecNames[codec]; found {
		return written
	}

	return strings.ToUpper(codec)
}

// render writes one of sorraa's own tokens other than the season and the
// episode, which the multi-episode style writes.
func (v namingValues) render(tokenName string, padding int, options NamingOptions) string {
	numbers, isNumber := v.numbers[tokenName]
	if !isNumber {
		return safe(v.texts[tokenName], options)
	}

	parts := make([]string, 0, len(numbers))
	for _, number := range numbers {
		text := strconv.Itoa(number)
		if missing := padding - len(text); missing > 0 {
			text = strings.Repeat("0", missing) + text
		}
		parts = append(parts, text)
	}

	return strings.Join(parts, "-")
}

// forbidden lists what a file name cannot hold on Windows, the strictest
// of the systems sorraa runs on.
const forbidden = `<>"|?*`

// safe makes a value fit for a file name: a colon becomes what the options
// ask, a slash a dash, what a file system refuses is dropped, and it
// neither ends with a dot nor climbs out of its folder. With DropIllegal,
// colons and slashes are dropped too.
func safe(value string, options NamingOptions) string {
	var out strings.Builder
	for i, r := range value {
		switch {
		case r == ':' && options.DropIllegal, (r == '/' || r == '\\') && options.DropIllegal:
		case r == ':':
			out.WriteString(colonFor(options.Colon, strings.HasPrefix(value[i+1:], " ")))
		case r == '/' || r == '\\':
			out.WriteString(" - ")
		case unicode.IsControl(r) || strings.ContainsRune(forbidden, r):
		default:
			out.WriteRune(r)
		}
	}

	return strings.Trim(tidy(out.String()), " -._")
}

// colonFor is what a colon becomes; spaced tells one followed by a space.
func colonFor(colon ColonReplacement, spaced bool) string {
	switch colon {
	case ColonDelete:
		return ""
	case ColonDash:
		return "-"
	case ColonSpaceDashSpace:
		return " - "
	case ColonSmart:
		if spaced {
			return " -"
		}

		return "-"
	case ColonSpaceDash, "":
		return " -"
	default:
		return " -"
	}
}

var (
	emptyBrackets = regexp.MustCompile(`\(\s*\)|\[\s*\]`)
	spaces        = regexp.MustCompile(`\s+`)
	dots          = regexp.MustCompile(`\.{2,}`)
	dashes        = regexp.MustCompile(`( - )+`)
)

// tidy removes what missing values leave behind: empty brackets, doubled
// separators, and anything dangling at either end.
func tidy(text string) string {
	text = emptyBrackets.ReplaceAllString(text, "")
	text = dots.ReplaceAllString(text, ".")
	text = spaces.ReplaceAllString(text, " ")
	text = dashes.ReplaceAllString(text, " - ")

	return strings.Trim(text, " -._")
}

// cleanExtension returns an extension as ".mkv": lower case, letters and
// digits only, or "" when there is none.
func cleanExtension(extension string) string {
	var out strings.Builder
	for _, r := range strings.ToLower(extension) {
		if (r >= 'a' && r <= 'z' || r >= '0' && r <= '9') && out.Len() < 10 {
			out.WriteRune(r)
		}
	}
	if out.Len() == 0 {
		return ""
	}

	return "." + out.String()
}

// truncate cuts text to at most limit bytes, between two characters.
func truncate(text string, limit int) string {
	if len(text) <= limit {
		return text
	}
	cut := limit
	for cut > 0 && !utf8.RuneStart(text[cut]) {
		cut--
	}

	return strings.TrimRight(text[:cut], " -._")
}

// reservedName tells the names Windows keeps for its devices.
func reservedName(base string) bool {
	upper := strings.ToUpper(base)
	if dot := strings.IndexByte(upper, '.'); dot >= 0 {
		upper = upper[:dot]
	}
	switch upper {
	case "CON", "PRN", "AUX", "NUL":
		return true
	}

	return len(upper) == 4 && (strings.HasPrefix(upper, "COM") || strings.HasPrefix(upper, "LPT")) && upper[3] >= '1' && upper[3] <= '9'
}
