package core

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// NamingTemplates says what the files of the library are called (EF-31).
// A template is text with tokens between braces: {title}, {year},
// {season}, {episode}, {episode_title}, {quality}, {group}, {edition} and
// {release}. A number can be padded: {season:00}.
type NamingTemplates struct {
	// MovieFolder is the folder of a film in its root folder; MovieFile
	// the name of its file, without extension.
	MovieFolder string
	MovieFile   string
	// SeriesFolder is the folder of a series in its root folder,
	// SeasonFolder the folder of a season in it, EpisodeFile the name of
	// the file of an episode, without extension.
	SeriesFolder string
	SeasonFolder string
	EpisodeFile  string
}

// DefaultNaming returns the templates of a new installation.
func DefaultNaming() NamingTemplates {
	return NamingTemplates{
		MovieFolder:  "{title} ({year})",
		MovieFile:    "{title} ({year}) {quality}",
		SeriesFolder: "{title} ({year})",
		SeasonFolder: "Season {season:00}",
		EpisodeFile:  "{title} - S{season:00}E{episode:00} - {episode_title} {quality}",
	}
}

// FileFacts is what is known of a file that takes part in its name.
type FileFacts struct {
	Quality Quality
	Group   string
	Edition string
	// ReleaseName is the name of the release the file came from.
	ReleaseName string
	// Extension is the extension of the file, with or without its dot.
	Extension string
}

const (
	maxTemplateLength = 255
	// maxNameBytes bounds a folder or file name, under the 255 bytes most
	// file systems allow.
	maxNameBytes = 200
	// specialsFolder is the folder of season 0, whatever the template.
	specialsFolder = "Specials"
)

// namingTokens lists the tokens a template may use.
var namingTokens = []string{"title", "year", "season", "episode", "episode_title", "quality", "group", "edition", "release"}

// token is one {name} or {name:000} of a template.
var token = regexp.MustCompile(`\{([a-z_]+)(?::(0+))?\}`)

// Validate checks the templates. It returns an error wrapping ErrInvalid.
func (n NamingTemplates) Validate() error {
	templates := []struct {
		what, text string
		needs      []string
	}{
		{"the folder of a film", n.MovieFolder, nil},
		{"the file of a film", n.MovieFile, []string{"title"}},
		{"the folder of a series", n.SeriesFolder, nil},
		{"the folder of a season", n.SeasonFolder, nil},
		{"the file of an episode", n.EpisodeFile, []string{"season", "episode"}},
	}
	for _, template := range templates {
		text := strings.TrimSpace(template.text)
		if text == "" || len(text) > maxTemplateLength {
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
// its folder and its file name, separated by a slash.
func (n NamingTemplates) MoviePath(media Media, facts FileFacts) string {
	values := facts.values(media)

	return name(n.MovieFolder, values, "") + "/" + name(n.MovieFile, values, facts.Extension)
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
		if title := safe(episode.Title); title != "" {
			titles = append(titles, title)
		}
	}
	values.texts["episode_title"] = strings.Join(titles, " + ")

	season := specialsFolder
	if episodes[0].SeasonNumber != 0 {
		season = name(n.SeasonFolder, values, "")
	}

	return name(n.SeriesFolder, values, "") + "/" + season + "/" + name(n.EpisodeFile, values, facts.Extension)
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
			"title":   media.Title,
			"group":   f.Group,
			"edition": f.Edition,
			"release": f.ReleaseName,
		},
		numbers: map[string][]int{},
	}
	if media.Year != 0 {
		values.numbers["year"] = []int{media.Year}
	}
	for _, definition := range qualityDefinitions {
		if definition.Quality == f.Quality && f.Quality != QualityUnknown {
			values.texts["quality"] = strings.ReplaceAll(definition.Name, " ", "-")
		}
	}

	return values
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
