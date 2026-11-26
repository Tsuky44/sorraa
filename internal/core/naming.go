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
// A template is text with tokens between braces, those of NamingTokens:
// {title}, {year}, {season}, {episode}, {quality}... A number can be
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
	}
}

// FileFacts is what is known of a file that takes part in its name.
type FileFacts struct {
	Quality Quality
	Group   string
	Edition string
	// Source, Resolution, VideoCodec, AudioCodec, AudioChannels, HDR and
	// Languages are what the name of the file or of its release states, as
	// in ReleaseInfo; each is empty when it does not.
	Source        Source
	Resolution    int
	VideoCodec    string
	AudioCodec    string
	AudioChannels string
	HDR           []string
	Languages     []string
	// Formats names the custom formats of the file that ask to be written
	// in its name (ADR 0038).
	Formats []string
	// ReleaseName is the name of the release the file came from.
	ReleaseName string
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

	return FileFacts{
		Quality:       quality,
		Group:         parsed.Group,
		Edition:       parsed.Edition,
		Source:        source,
		Resolution:    resolution,
		VideoCodec:    parsed.VideoCodec,
		AudioCodec:    parsed.AudioCodec,
		AudioChannels: parsed.AudioChannels,
		HDR:           slices.Clone(parsed.HDR),
		Languages:     slices.Clone(languages),
		ReleaseName:   file.ReleaseName,
		Extension:     extension,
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

// namingTokens lists the tokens a template may use.
var namingTokens = []string{
	"title", "original_title", "year", "tmdb_id",
	"season", "episode", "episode_title", "air_date",
	"quality", "source", "resolution", "hdr", "video_codec", "audio_codec", "audio_channels", "languages", "formats",
	"group", "edition", "release",
}

// NamingTokens lists the tokens a template may use, in the order they are
// shown: the media, the episode, then the file.
func NamingTokens() []string {
	return slices.Clone(namingTokens)
}

// token is one {name} or {name:000} of a template.
var token = regexp.MustCompile(`\{([a-z_]+)(?::(0+))?\}`)

// Validate checks the templates. It returns an error wrapping ErrInvalid.
func (n NamingTemplates) Validate() error {
	templates := []struct {
		what, text string
		needs      []string
		optional   bool
	}{
		{"the folder of a film", n.MovieFolder, nil, true},
		{"the file of a film", n.MovieFile, []string{"title"}, false},
		{"the folder of a series", n.SeriesFolder, nil, false},
		{"the folder of a season", n.SeasonFolder, nil, false},
		{"the folder of the specials", n.SpecialsFolder, nil, false},
		{"the file of an episode", n.EpisodeFile, []string{"season", "episode"}, false},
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
		used := map[string]bool{}
		for _, match := range token.FindAllStringSubmatch(text, -1) {
			used[match[1]] = true
		}
		// What is left once the tokens are out holds no brace: every one
		// was opened, closed, and well written.
		if strings.ContainsAny(token.ReplaceAllString(text, ""), "{}") {
			return fmt.Errorf("%w: %s has a brace that is not a token like {title} or {season:00}", ErrInvalid, template.what)
		}
		for name := range used {
			if !slices.Contains(namingTokens, name) {
				return fmt.Errorf("%w: %s uses the unknown token {%s}", ErrInvalid, template.what, name)
			}
		}
		for _, needed := range template.needs {
			if !used[needed] {
				return fmt.Errorf("%w: %s needs the token {%s}", ErrInvalid, template.what, needed)
			}
		}
	}

	return nil
}

// MoviePath returns where the file of a film goes, from its root folder:
// its file name directly in the root folder when MovieFolder is empty, or
// its folder and file name separated by a slash.
func (n NamingTemplates) MoviePath(media Media, facts FileFacts) string {
	values := facts.values(media)
	file := name(n.MovieFile, values, facts.Extension)
	if strings.TrimSpace(n.MovieFolder) == "" {
		return file
	}

	return name(n.MovieFolder, values, "") + "/" + file
}

// EpisodePath returns where the file of one or several episodes of the
// same season goes, from the root folder of the series: the folder of the
// series, the folder of the season and the file name, separated by slashes.
// It returns "" without episodes.
func (n NamingTemplates) EpisodePath(media Media, episodes []Unit, facts FileFacts) string {
	if len(episodes) == 0 {
		return ""
	}
	values := facts.values(media)
	values.numbers["season"] = []int{episodes[0].SeasonNumber}
	titles := make([]string, 0, len(episodes))
	for _, episode := range episodes {
		values.numbers["episode"] = append(values.numbers["episode"], episode.EpisodeNumber)
		// Each title is tidied on its own: "Bag..." then "...And" would
		// otherwise meet as dots around the plus.
		titles = append(titles, safe(episode.NamingTitle()))
	}
	values.texts["episode_title"] = strings.Join(titles, " + ")

	if aired := episodes[0].ReleaseDate; !aired.IsZero() {
		values.texts["air_date"] = aired.Format("2006-01-02")
	}

	season := name(n.SeasonFolder, values, "")
	if episodes[0].SeasonNumber == 0 {
		season = name(n.SpecialsFolder, values, "")
	}

	return name(n.SeriesFolder, values, "") + "/" + season + "/" + name(n.EpisodeFile, values, facts.Extension)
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
// {episode_title}, stays as it is. Folders are never touched.
func RenamedEpisodePath(current string, before, after []Unit) (string, bool) {
	if len(before) == 0 || len(before) != len(after) {
		return "", false
	}
	var old, fresh []string
	for i := range before {
		if before[i].HasTitle() || !after[i].HasTitle() {
			return "", false
		}
		old = append(old, safe(before[i].NamingTitle()))
		fresh = append(fresh, safe(after[i].NamingTitle()))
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

// name renders a template into one folder or file name a file system
// accepts, with the extension given.
func name(template string, values namingValues, extension string) string {
	var out strings.Builder
	rest := strings.TrimSpace(template)
	for {
		at := token.FindStringSubmatchIndex(rest)
		if at == nil {
			out.WriteString(rest)

			break
		}
		out.WriteString(rest[:at[0]])
		padding := 0
		if at[4] >= 0 {
			padding = at[5] - at[4]
		}
		value := values.render(rest[at[2]:at[3]], padding)
		if value == "" {
			// What led to a value that is not there goes with it:
			// "Title - " before a missing episode title.
			kept := strings.TrimRight(out.String(), " -._")
			out.Reset()
			out.WriteString(kept)
		}
		out.WriteString(value)
		rest = rest[at[1]:]
	}

	base := tidy(out.String())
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

func (v namingValues) render(tokenName string, padding int) string {
	numbers, isNumber := v.numbers[tokenName]
	if !isNumber {
		return safe(v.texts[tokenName])
	}

	parts := make([]string, 0, len(numbers))
	for _, number := range numbers {
		text := strconv.Itoa(number)
		if missing := padding - len(text); missing > 0 {
			text = strings.Repeat("0", missing) + text
		}
		parts = append(parts, text)
	}

	// Several episodes in one file: S02E12-E13.
	return strings.Join(parts, "-E")
}

// forbidden lists what a file name cannot hold on Windows, the strictest
// of the systems sorraa runs on.
const forbidden = `<>"|?*`

// safe makes a value fit for a file name: a colon and a slash become
// dashes, what a file system refuses is dropped, and it neither ends with a
// dot nor climbs out of its folder.
func safe(value string) string {
	var out strings.Builder
	for _, r := range value {
		switch {
		case r == ':':
			out.WriteString(" -")
		case r == '/' || r == '\\':
			out.WriteString(" - ")
		case unicode.IsControl(r) || strings.ContainsRune(forbidden, r):
		default:
			out.WriteRune(r)
		}
	}

	return strings.Trim(tidy(out.String()), " -._")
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
