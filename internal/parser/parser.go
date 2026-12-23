package parser

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// How a name is read:
//
//  1. An episode marker (S01E02, 1x02, S01, Season 1) or, without one, the
//     year or the first technical word ends the title.
//  2. Technical words (source, resolution, codecs, languages…) are looked
//     for after that point only: a title may contain any of them.
//  3. The group is what follows the last hyphen, when that hyphen is not
//     part of a technical word and what follows it is not one either
//     (Bluray-2160p).

var (
	extension = regexp.MustCompile(`(?i)\.(?:mkv|mp4|m4v|avi|wmv|mov|ts|m2ts|mpg|mpeg|webm|flv|ogm|divx|nzb|torrent)$`)
	// trailingTag is a bracketed tag at the very end of a name.
	trailingTag = regexp.MustCompile(`\s*\[([^\[\]]*)\]$`)
	hyphenGroup = regexp.MustCompile(`-([A-Za-z0-9]+)$`)

	// Episode markers, the most specific first.
	episodesMarker = regexp.MustCompile(`(?i)\bS(\d{1,4})[. ]?(E\d{1,4}(?:[-. ]?E\d{1,4})*)\b`)
	seasonsMarker  = regexp.MustCompile(`(?i)\bS(\d{1,2})-S(\d{1,2})\b`)
	seasonMarker   = regexp.MustCompile(`(?i)\bS(\d{1,2})\b`)
	crossMarker    = regexp.MustCompile(`(?i)\b(\d{1,2})x(\d{2,3})\b`)
	// wordMarker is a season in words, and the episode that may follow it:
	// "Saison 1 Episode 5".
	wordMarker    = regexp.MustCompile(`(?i)\b(?:season|saison|staffel|temporada)[. ]?(\d{1,2})\b(?:[. -]*` + episodeWord + `[. ]?(\d{1,4})\b)?`)
	episodeNumber = regexp.MustCompile(`(?i)E(\d{1,4})`)
	// episodeRangeEnd is the last episode of a range named after the
	// marker of its first: "S01E01-03", "S02E62.a.77", "S01E05.to.E08".
	episodeRangeEnd = regexp.MustCompile(`(?i)^(?:-|[. ](?:a|à|au|to)[. ])E?(\d{1,4})\b`)

	// episodeAlone is an episode numbered without its season, as the files
	// of a season pack are: "Title.E05", "Title - Ep 05", "Title Episode 5".
	episodeAlone = regexp.MustCompile(`(?i)` + episodeWord + `[. ]?(\d{1,4})\b`)
	// bareNumber is a number of three or four digits standing alone
	// between separators, as French trackers number the episodes of long
	// series: "One.Piece.1089.VOSTFR".
	bareNumber = regexp.MustCompile(`[. ](\d{3,4})(?:v\d)?(?:[. ]|$)`)
	// leadingNumber is a number opening a name: "01 - Pilot", "12".
	leadingNumber = regexp.MustCompile(`^(\d{1,3})(?:$|\s*[-–]\s*[^\d\s])`)
	// countedNumber is a number opening a name that goes on with a title:
	// "0892 One Piece", but not "1923" alone.
	countedNumber = regexp.MustCompile(`^(\d{3,4})[ .]+(?:- )?[^\d\s.]`)
	// leadingEpisode is an episode marker opening a name inside a season
	// folder: "E01", "Episode 02 - Pilot", "Épisode 3".
	leadingEpisode = regexp.MustCompile(`(?i)^` + episodeWord + `[. ]?(\d{1,3})(?:$|[. -–])`)

	// absoluteMarker reads the numbering anime releases use, an episode
	// counted from the first of the series: "[Group] Title - 123 (1080p)".
	absoluteMarker = regexp.MustCompile(`(?i)^(?:\[([^\]]*)\]\s*)?(.+?)\s+-\s+(\d{1,4})(?:v\d)?(?:-(\d{1,4}))?(?:\s|\[|\(|$)`)

	year = regexp.MustCompile(`\b(?:19|20)\d{2}\b`)
	// yearEndingTitle is a year closing the title of a series.
	yearEndingTitle = regexp.MustCompile(`[. (]((?:19|20)\d{2})\)?[. -]*$`)

	resolutionLines = regexp.MustCompile(`(?i)\b(480|540|576|720|1080|2160|4320)[pi]\b`)
	resolutionSize  = regexp.MustCompile(`(?i)\b\d{3,4}x(480|540|576|720|1080|2160|4320)\b`)
	resolution4K    = regexp.MustCompile(`(?i)\b(?:4k|uhd)(?:[. -]?light)?\b`)

	remux    = regexp.MustCompile(`(?i)\b(?:bd|uhd)?[. -]?remux\b`)
	channels = regexp.MustCompile(`(?:^|[^0-9])(1\.0|2\.0|2\.1|5\.1|6\.1|7\.1)(?:$|[^0-9])`)
	atmos    = regexp.MustCompile(`(?i)\batmos\b`)
	proper   = regexp.MustCompile(`(?i)\bproper\b`)
	repack   = regexp.MustCompile(`(?i)\b(?:repack|rerip)(\d)?\b`)

	// light is a small re-encode of a disc, as French trackers name them.
	light = regexp.MustCompile(`(?i)\b(?:f?hd|4k|uhd)[. -]?light\b|\bmhd\b`)
	// hdRip is an encode of an HD source that does not say which one.
	hdRip = regexp.MustCompile(`(?i)\bhd[. -]?rip\b`)

	hdr10Plus = regexp.MustCompile(`(?i)\bhdr10(?:\+|plus\b)`)
	hdr10     = regexp.MustCompile(`(?i)\bhdr(?:10)?\b`)
	dolby     = regexp.MustCompile(`(?i)\b(?:dv|dovi|dolby[. ]?vision)\b`)
	hlg       = regexp.MustCompile(`(?i)\bhlg\b`)

	// germanDual is the German way to say "German and the original".
	germanDual = regexp.MustCompile(`(?i)\b(?:german|ger)[. ]dl\b`)

	// bracketTag is a tag in brackets anywhere in a name.
	bracketTag = regexp.MustCompile(`\[([^\[\]]+)\]`)
	// silentCode is a three-letter code a track may carry that names no
	// language: no speech, undetermined, several, or reserved for local use.
	silentCode = regexp.MustCompile(`^(?i:zxx|und|mis|mul|q[a-t][a-z])$`)
)

// episodeWord is how a name says "episode" before its number. The accented
// form has no \b: Go reads a word boundary in ASCII.
const episodeWord = `(?:\b(?:e|ep|episode|episodio|folge)|épisode)`

// sources are tried in order: the first that matches is the source.
var sources = []struct {
	pattern *regexp.Regexp
	source  Source
	// strong tells a word that a title is unlikely to contain.
	strong bool
	// belowHD, when set, is the source instead when the name states no
	// resolution of 720 lines or more.
	belowHD Source
}{
	{remux, SourceBluray, true, ""},
	{light, SourceBluray, true, ""},
	{regexp.MustCompile(`(?i)\b(?:blu[. -]?ray|bd[. -]?rip|br[. -]?rip|bdmv|bd25|bd50|bd66|bd100)\b`), SourceBluray, true, ""},
	{regexp.MustCompile(`(?i)\bweb[. -]?dl\b`), SourceWebDL, true, ""},
	{regexp.MustCompile(`(?i)\bweb[. -]?rip\b`), SourceWebRip, true, ""},
	// HDRip says HD and nothing of where it was taken: an HD encode is
	// most often of a web or TV stream, which WEBRip names best; without
	// an HD resolution, it is a standard definition rip, as a DVD rip is.
	{hdRip, SourceWebRip, true, SourceDVD},
	{regexp.MustCompile(`(?i)\b(?:dvdscr|bdscr|screener|scr)\b`), SourceScreener, false, ""},
	{regexp.MustCompile(`(?i)\b(?:telecine|hdtc|tc)\b`), SourceTelecine, false, ""},
	{regexp.MustCompile(`(?i)\b(?:telesync|hdts|ts|pdvd)\b`), SourceTelesync, false, ""},
	{regexp.MustCompile(`(?i)\b(?:hd)?cam(?:[. -]?rip)?\b`), SourceCam, false, ""},
	{regexp.MustCompile(`(?i)\b(?:hdtv|pdtv|sdtv|dsr|dsrip|tvrip|satrip)\b`), SourceTV, true, ""},
	{regexp.MustCompile(`(?i)\bdvd(?:[. -]?rip|r|5|9)?\b`), SourceDVD, true, ""},
	// A bare WEB is an untouched download in scene names.
	{regexp.MustCompile(`(?i)\bweb\b`), SourceWebDL, false, ""},
}

var videoCodecs = []struct {
	pattern *regexp.Regexp
	codec   VideoCodec
}{
	{regexp.MustCompile(`(?i)\b(?:[xh][. ]?265|hevc)\b`), VideoH265},
	{regexp.MustCompile(`(?i)\b(?:[xh][. ]?264|avc)\b`), VideoH264},
	{regexp.MustCompile(`(?i)\bav1\b`), VideoAV1},
	{regexp.MustCompile(`(?i)\bvp9\b`), VideoVP9},
	{regexp.MustCompile(`(?i)\b(?:xvid|divx)\b`), VideoXviD},
	{regexp.MustCompile(`(?i)\bmpeg[-. ]?2\b`), VideoMPEG2},
	{regexp.MustCompile(`(?i)\bvc[-. ]?1\b`), VideoVC1},
}

// audioCodecs are tried in order: DTS-HD before DTS, DDP before DD. A codec
// may be glued to its channels (DDP5.1, AAC2.0).
var audioCodecs = []struct {
	pattern *regexp.Regexp
	codec   AudioCodec
}{
	{regexp.MustCompile(`(?i)\btrue[-. ]?hd\b`), AudioTrueHD},
	{regexp.MustCompile(`(?i)\bdts[-. :]?x\b`), AudioDTSX},
	{regexp.MustCompile(`(?i)\bdts[-. ]?(?:hd|ma)\b`), AudioDTSHD},
	{regexp.MustCompile(`(?i)\bdts\b`), AudioDTS},
	{regexp.MustCompile(`(?i)\b(?:ddp|ddplus|e-?ac-?3)(?:\b|\d)|\bdd\+`), AudioEAC3},
	{regexp.MustCompile(`(?i)\b(?:dd|ac-?3)(?:\b|\d)`), AudioAC3},
	{regexp.MustCompile(`(?i)\baac(?:\b|\d)`), AudioAAC},
	{regexp.MustCompile(`(?i)\bflac(?:\b|\d)`), AudioFLAC},
	{regexp.MustCompile(`(?i)\bopus(?:\b|\d)`), AudioOpus},
	{regexp.MustCompile(`(?i)\bmp3\b`), AudioMP3},
	{regexp.MustCompile(`(?i)\bl?pcm\b`), AudioPCM},
}

// language is how a name states an audio language, and its code.
type language struct {
	pattern *regexp.Regexp
	code    string
}

var languages = []language{
	{regexp.MustCompile(`(?i)\b(?:multi|dual[. -]?audio)\b`), LanguageMulti},
	{germanDual, LanguageOriginal},
	{regexp.MustCompile(`(?i)\b(?:french|truefrench|vff|vfq|vfi|vf2|vf|vof)\b`), "fr"},
	{regexp.MustCompile(`(?i)\b(?:german|deutsch|ger)\b`), "de"},
	{regexp.MustCompile(`(?i)\b(?:english|eng)\b`), "en"},
	{regexp.MustCompile(`(?i)\b(?:spanish|castellano|espanol|latino)\b`), "es"},
	{regexp.MustCompile(`(?i)\b(?:italian|ita)\b`), "it"},
	{regexp.MustCompile(`(?i)\b(?:dutch|flemish)\b`), "nl"},
	{regexp.MustCompile(`(?i)\b(?:portuguese|dublado)\b`), "pt"},
	{regexp.MustCompile(`(?i)\b(?:japanese|jpn)\b`), "ja"},
	{regexp.MustCompile(`(?i)\b(?:korean|kor)\b`), "ko"},
	{regexp.MustCompile(`(?i)\b(?:chinese|mandarin|cantonese)\b`), "zh"},
	{regexp.MustCompile(`(?i)\b(?:russian|rus)\b`), "ru"},
	{regexp.MustCompile(`(?i)\bpolish\b`), "pl"},
	{regexp.MustCompile(`(?i)\bswedish\b`), "sv"},
	{regexp.MustCompile(`(?i)\bdanish\b`), "da"},
	{regexp.MustCompile(`(?i)\bnorwegian\b`), "no"},
	{regexp.MustCompile(`(?i)\bfinnish\b`), "fi"},
	{regexp.MustCompile(`(?i)\bhindi\b`), "hi"},
	{regexp.MustCompile(`(?i)\bturkish\b`), "tr"},
	{regexp.MustCompile(`(?i)\bczech\b`), "cs"},
	{regexp.MustCompile(`(?i)\bhungarian\b`), "hu"},
	{regexp.MustCompile(`(?i)\bgreek\b`), "el"},
	{regexp.MustCompile(`(?i)\bukrainian\b`), "uk"},
	{regexp.MustCompile(`(?i)\barabic\b`), "ar"},
	{regexp.MustCompile(`(?i)\bhebrew\b`), "he"},
}

var editions = []struct {
	pattern *regexp.Regexp
	edition string
}{
	{regexp.MustCompile(`(?i)\bdirector'?s[. ]cut\b`), "director's cut"},
	{regexp.MustCompile(`(?i)\bfinal[. ]cut\b`), "final cut"},
	{regexp.MustCompile(`(?i)\bextended\b`), "extended"},
	{regexp.MustCompile(`(?i)\bunrated\b`), "unrated"},
	{regexp.MustCompile(`(?i)\buncut\b`), "uncut"},
	{regexp.MustCompile(`(?i)\btheatrical\b`), "theatrical"},
	{regexp.MustCompile(`(?i)\bimax\b`), "imax"},
	{regexp.MustCompile(`(?i)\bremastered\b`), "remastered"},
	{regexp.MustCompile(`(?i)\bcriterion\b`), "criterion"},
	{regexp.MustCompile(`(?i)\bspecial[. ]edition\b`), "special edition"},
	{regexp.MustCompile(`(?i)\bopen[. ]matte\b`), "open matte"},
}

// Parse reads what the name of a release says. It never fails: what it does
// not recognise is left empty, and a name it does not understand at all
// comes back as a title.
func Parse(name string) Release {
	name = strings.ToValidUTF8(strings.TrimSpace(name), "")
	name = extension.ReplaceAllString(name, "")
	name = strings.ReplaceAll(name, "_", " ")

	release := Release{Revision: 1}

	// details is where technical words are looked for: after the title.
	var titleEnd, details int
	// endTitle ends the title where an episode marker starts, before the
	// year that may close it.
	endTitle := func(start, end int) {
		titleEnd, details = start, end
		if found := yearEndingTitle.FindStringSubmatchIndex(name[:start]); found != nil && found[0] > 0 {
			release.Year, _ = strconv.Atoi(name[found[2]:found[3]])
			titleEnd = found[0]
		}
	}
	start, end, marked := readMarker(name, &release)
	if marked && len(release.Episodes) == 0 && taggedNumberBefore(name, start) {
		// "One Piece 062 MULTI Title (Saison 02)": the number is the
		// episode, the season only places it.
		release.Seasons, marked = nil, false
	}
	if marked {
		endTitle(start, end)
		if found := countedNumber.FindStringSubmatch(name[:start]); found != nil && len(release.Episodes) == 1 {
			release.Counted = atoi(found[1])
		}
	} else if found := absoluteMarker.FindStringSubmatchIndex(name); found != nil && readAbsolute(name, found, &release) {
		titleEnd, details = found[5], found[1]
		release.Title = cleanTitle(name[found[4]:found[5]])
		if found[2] >= 0 {
			release.Group = name[found[2]:found[3]]
		}
	} else if found := findEpisodeAlone(name); found != nil {
		release.Absolute = []int{atoi(name[found[2]:found[3]])}
		endTitle(found[0], found[1])
	} else if found := findBareNumber(name); found != nil {
		release.Absolute = []int{atoi(name[found[2]:found[3]])}
		titleEnd, details = found[0], found[3]
	} else {
		strong := firstStrongWord(name)
		titleEnd = withoutTags(name, strong)
		details = titleEnd
		for _, found := range year.FindAllStringIndex(name, -1) {
			// A year opening the name is the title itself (2012, 1917).
			if found[0] > 0 && found[0] < strong {
				release.Year, _ = strconv.Atoi(name[found[0]:found[1]])
				titleEnd, details = found[0], found[1]
			}
		}
		if found := leadingNumber.FindStringSubmatch(name); found != nil {
			release.Leading = atoi(found[1])
		} else if found := leadingEpisode.FindStringSubmatch(name); found != nil {
			release.Leading = atoi(found[1])
		}
	}
	if release.Title == "" {
		release.Title = cleanTitle(name[:titleEnd])
	}

	words := name[details:]
	readVideo(words, &release)
	readAudio(words, &release)
	readLanguages(words, &release)
	readOrigin(words, &release)
	readVersion(words, &release)
	if release.Group == "" {
		release.Group = readGroup(name, details)
	}
	release.Unknown = unknownWords(name[details:], release.Group)

	return release
}

// readMarker finds the first episode marker of name and records the seasons
// and episodes it gives. It returns where the marker starts and ends.
func readMarker(name string, release *Release) (start, end int, ok bool) {
	start = len(name)
	take := func(found []int, seasons, episodes []int) {
		// The earliest marker wins; of two at the same place, the first tried.
		if found != nil && found[0] < start {
			start, end, ok = found[0], found[1], true
			release.Seasons, release.Episodes = seasons, episodes
		}
	}

	if found := episodesMarker.FindStringSubmatchIndex(name); found != nil {
		season, episodes := atoi(name[found[2]:found[3]]), readEpisodes(name[found[4]:found[5]])
		if last := episodeRangeEnd.FindStringSubmatchIndex(name[found[1]:]); last != nil && len(episodes) == 1 {
			if to := atoi(name[found[1]+last[2] : found[1]+last[3]]); to > episodes[0] {
				episodes = span(episodes[0], to)
				found = []int{found[0], found[1] + last[1]}
			}
		}
		take(found, []int{season}, episodes)
	}
	if found := seasonsMarker.FindStringSubmatchIndex(name); found != nil {
		if first, last := atoi(name[found[2]:found[3]]), atoi(name[found[4]:found[5]]); first < last {
			take(found, span(first, last), nil)
		}
	}
	if found := seasonMarker.FindStringSubmatchIndex(name); found != nil {
		take(found, []int{atoi(name[found[2]:found[3]])}, nil)
	}
	if found := crossMarker.FindStringSubmatchIndex(name); found != nil {
		take(found, []int{atoi(name[found[2]:found[3]])}, []int{atoi(name[found[4]:found[5]])})
	}
	if found := wordMarker.FindStringSubmatchIndex(name); found != nil {
		var episodes []int
		if found[4] >= 0 {
			episodes = []int{atoi(name[found[4]:found[5]])}
		}
		take(found, []int{atoi(name[found[2]:found[3]])}, episodes)
	}

	return start, end, ok
}

// findEpisodeAlone returns the submatches of the episode a name numbers
// without its season, or nil. The marker must follow a title and come
// before the technical words; a year after it makes it a film of a saga
// ("Star.Wars.Episode.1…1999").
func findEpisodeAlone(name string) []int {
	found := episodeAlone.FindStringSubmatchIndex(name)
	if found == nil || found[0] == 0 || found[0] > firstStrongWord(name) || year.MatchString(name[found[1]:]) {
		return nil
	}
	if atoi(name[found[2]:found[3]]) == 0 {
		return nil
	}

	return found
}

// findBareNumber returns the submatches of the episode a name numbers from
// the first of the series with a bare number, or nil. The number has three
// or four digits, follows a title, comes before the technical words, does
// not read as a year and has no year after it: a film keeps its number
// (Apollo 13, Fahrenheit 451 1966), and a title that is a number opens the
// name (300, 1917).
func findBareNumber(name string) []int {
	strong := firstStrongWord(name)
	var (
		last   []int
		tagged bool
	)
	for _, found := range bareNumber.FindAllStringSubmatchIndex(name, -1) {
		if found[0] == 0 || found[2] >= strong {
			break
		}
		last = found
		if tagged = isTaggedNumber(name, found); tagged {
			break
		}
	}
	if last == nil {
		return nil
	}
	if number := atoi(name[last[2]:last[3]]); number == 0 || number >= 1900 && number <= 2099 || !tagged && year.MatchString(name[last[3]:]) {
		return nil
	}

	return last
}

// isTaggedNumber reports whether a language tag follows the bare number
// found: "One Piece 062 MULTI Title … 2001". The tag closes the title,
// so the number is the episode whatever comes after it, a year included.
// Multi is the tag in any case there: no title goes on with that word after
// a number.
func isTaggedNumber(name string, found []int) bool {
	rest := strings.TrimLeft(name[found[3]:], " .")
	if end := strings.IndexAny(rest, " ."); end >= 0 {
		rest = rest[:end]
	}

	return rest != "" && (strings.EqualFold(rest, "multi") || isLanguageTag(rest))
}

// taggedNumberBefore reports whether name numbers its episode with a bare
// number that a language tag follows, before end.
func taggedNumberBefore(name string, end int) bool {
	found := findBareNumber(name)

	return found != nil && found[3] <= end && isTaggedNumber(name, found)
}

// withoutTags returns where the title of a name ends when the technical
// words start at end: before the language tags that come just ahead of
// them ("Dune.FRENCH.1080p"). A tag written as a word of a title, with a
// capital and lower case letters ("French"), stays in it, and so does the
// first word of the name.
func withoutTags(name string, end int) int {
	for {
		head := strings.TrimRight(name[:end], " .-")
		start := strings.LastIndexAny(head, " .") + 1
		if start == 0 || !isLanguageTag(head[start:]) {
			return end
		}
		end = start
	}
}

// isLanguageTag reports whether a word of a name is a language tag, for
// the audio or the subtitles, rather than a word of the title.
func isLanguageTag(word string) bool {
	if found := bracketTag.FindStringSubmatch(word); found != nil && found[0] == word {
		_, listed := readBracketLanguages(found[1])

		return listed
	}
	if r, size := utf8.DecodeRuneInString(word); unicode.IsUpper(r) && strings.ToLower(word[size:]) == word[size:] && size < len(word) {
		return false
	}
	for _, known := range languages {
		if matchesWhole(known.pattern, word) {
			return true
		}
	}
	for _, known := range subtitles {
		if matchesWhole(known.pattern, word) {
			return true
		}
	}

	return false
}

// matchesWhole reports whether pattern matches the whole of word.
func matchesWhole(pattern *regexp.Regexp, word string) bool {
	found := pattern.FindStringIndex(word)

	return found != nil && found[0] == 0 && found[1] == len(word)
}

// readBracketLanguages reads the audio languages a tag in brackets lists the
// way the names of files write them, [FR+EN]: two-letter codes, or
// languages named in full with or without a region (English (US)), joined
// by +. It reports false for a tag that is no such list. A tag of a single
// code is one only when the code is a language read by name as well: [DV]
// is Dolby Vision.
func readBracketLanguages(tag string) ([]string, bool) {
	elements := strings.Split(tag, "+")
	var codes []string
	for _, element := range elements {
		element = strings.TrimSpace(element)
		if open := strings.IndexByte(element, '('); open > 0 && strings.HasSuffix(element, ")") {
			element = strings.TrimSpace(element[:open])
		}
		switch named := namedLanguage(element); {
		case element == "--":
			// What a language filter of the name left out.
		case len(element) == 2 && isASCIILetters(element):
			codes = append(codes, strings.ToLower(element))
		case named != "":
			codes = append(codes, named)
		case silentCode.MatchString(element):
		default:
			return nil, false
		}
	}
	if len(elements) == 1 && strings.TrimSpace(tag) != "--" && (len(codes) != 1 || !knownLanguage(codes[0])) {
		return nil, false
	}

	return codes, true
}

// namedLanguage returns the code of the language a word names in full
// (French, ITA), or "".
func namedLanguage(word string) string {
	for _, known := range languages {
		if matchesWhole(known.pattern, word) {
			return known.code
		}
	}

	return ""
}

// knownLanguage reports whether a code is one of a language read by name.
func knownLanguage(code string) bool {
	return slices.ContainsFunc(languages, func(known language) bool { return known.code == code })
}

func isASCIILetters(word string) bool {
	for _, r := range word {
		if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') {
			return false
		}
	}

	return word != ""
}

// readAbsolute records the absolute numbers an anime name gives, from the
// submatches of absoluteMarker. A number that reads as a year is not one.
func readAbsolute(name string, found []int, release *Release) bool {
	first := atoi(name[found[6]:found[7]])
	if first == 0 || first >= 1900 && first <= 2099 {
		return false
	}
	last := first
	if found[8] >= 0 {
		last = atoi(name[found[8]:found[9]])
	}
	if last < first || last-first > 200 {
		return false
	}
	release.Absolute = span(first, last)

	return true
}

// readEpisodes reads E01, E01E02 or the range E01-E03.
func readEpisodes(marker string) []int {
	var episodes []int
	for _, found := range episodeNumber.FindAllStringSubmatch(marker, -1) {
		episodes = append(episodes, atoi(found[1]))
	}
	if len(episodes) == 2 && strings.Contains(marker, "-") && episodes[0] < episodes[1] {
		return span(episodes[0], episodes[1])
	}

	// A chain such as E02E00 is read in order, each episode once.
	slices.Sort(episodes)

	return slices.Compact(episodes)
}

// firstStrongWord returns where the first technical word that a title is
// unlikely to contain starts, or the length of name.
func firstStrongWord(name string) int {
	first := len(name)
	try := func(pattern *regexp.Regexp) {
		// A name that opens with such a word has it for a title.
		for _, found := range pattern.FindAllStringIndex(name, 2) {
			if found[0] > 0 && found[0] < first {
				first = found[0]
			}
		}
	}

	try(resolutionLines)
	try(resolutionSize)
	for _, known := range sources {
		if known.strong {
			try(known.pattern)
		}
	}
	for _, known := range videoCodecs {
		try(known.pattern)
	}

	return first
}

func readVideo(words string, release *Release) {
	var belowHD Source
	for _, known := range sources {
		if known.pattern.MatchString(words) {
			release.Source, belowHD = known.source, known.belowHD

			break
		}
	}
	release.Remux = remux.MatchString(words)
	release.Light = !release.Remux && light.MatchString(words)

	switch {
	case resolutionLines.MatchString(words):
		release.Resolution = atoi(resolutionLines.FindStringSubmatch(words)[1])
	case resolutionSize.MatchString(words):
		release.Resolution = atoi(resolutionSize.FindStringSubmatch(words)[1])
	case resolution4K.MatchString(words):
		release.Resolution = 2160
	}
	if belowHD != "" && release.Resolution < 720 {
		release.Source = belowHD
	}

	for _, known := range videoCodecs {
		if known.pattern.MatchString(words) {
			release.VideoCodec = known.codec

			break
		}
	}

	if dolby.MatchString(words) {
		release.HDR = append(release.HDR, HDRDolbyVision)
	}
	switch {
	case hdr10Plus.MatchString(words):
		release.HDR = append(release.HDR, HDR10Plus)
	case hdr10.MatchString(words):
		release.HDR = append(release.HDR, HDR10)
	}
	if hlg.MatchString(words) {
		release.HDR = append(release.HDR, HDRHLG)
	}
}

func readAudio(words string, release *Release) {
	for _, known := range audioCodecs {
		if known.pattern.MatchString(words) {
			release.AudioCodec = known.codec

			break
		}
	}
	if found := channels.FindStringSubmatch(words); found != nil {
		release.AudioChannels = found[1]
	}
	release.Atmos = atmos.MatchString(words)
}

// subtitles tells subtitles in a language, as VOSTFR does for French:
// the audio is the original one, only the subtitles are French. They are
// cut out of the name before the audio languages are read, so that
// SUBFRENCH does not pass for French audio.
var subtitles = []struct {
	pattern *regexp.Regexp
	code    string
}{
	{regexp.MustCompile(`(?i)\b(?:vostfr|vost[. -]?fr|vostf|sub[. -]?fr(?:ench)?|st[. -]?fr)\b`), "fr"},
}

// multiSubtitles tells subtitles in several languages: it says nothing of the
// audio, MULTi does.
var multiSubtitles = regexp.MustCompile(`(?i)\bmulti[. -]?sub(?:s|titles?)?\b`)

func readLanguages(words string, release *Release) {
	words = multiSubtitles.ReplaceAllString(words, " ")
	for _, known := range subtitles {
		if known.pattern.MatchString(words) {
			release.SubtitleLanguages = append(release.SubtitleLanguages, known.code)
			words = known.pattern.ReplaceAllString(words, " ")
		}
	}
	slices.Sort(release.SubtitleLanguages)
	for _, known := range languages {
		if known.pattern.MatchString(words) && !slices.Contains(release.Languages, known.code) {
			release.Languages = append(release.Languages, known.code)
		}
	}
	// Only the first list in brackets is read: a second may list the
	// subtitles, which the names of files write the same way.
	for _, found := range bracketTag.FindAllStringSubmatch(words, -1) {
		if codes, listed := readBracketLanguages(found[1]); listed {
			for _, code := range codes {
				if !slices.Contains(release.Languages, code) {
					release.Languages = append(release.Languages, code)
				}
			}

			break
		}
	}
	slices.Sort(release.Languages)
}

// streamingService is a streaming service the way names write it: a short
// tag right before WEB ("1080p.AMZN.WEB-DL"). Only there: elsewhere, the
// same letters may be a word of an episode title.
var streamingService = regexp.MustCompile(`(?i)\b(amzn|nf|dsnp|atvp|hmax|max|hulu|pcok|pmtp|cr|adn|stan|crav|ip|roku|vudu)[. -]web`) //nolint:misspell // ADN is the name of a streaming service

// bitDepth is the bits per colour: 10bit, 10-bit, Hi10P.
var bitDepth = regexp.MustCompile(`(?i)\b(?:(10|12)[. -]?bits?|hi(10)p?)\b`)

// frenchVariants tell which French dub a name states; the language itself
// is read with the others.
var frenchVariants = []struct {
	pattern *regexp.Regexp
	variant string
}{
	{regexp.MustCompile(`(?i)\b(?:vff|truefrench)\b`), "vff"},
	{regexp.MustCompile(`(?i)\bvfq\b`), "vfq"},
	{regexp.MustCompile(`(?i)\bvfi\b`), "vfi"},
	{regexp.MustCompile(`(?i)\bvf2\b`), "vf2"},
}

// readOrigin reads where the video comes from beyond its source: the
// streaming service, the bits per colour, the French dub.
func readOrigin(words string, release *Release) {
	if found := streamingService.FindStringSubmatch(words); found != nil {
		release.StreamingService = strings.ToLower(found[1])
	}
	if found := bitDepth.FindStringSubmatch(words); found != nil {
		release.BitDepth = atoi(found[1] + found[2])
	}
	var variants []string
	for _, known := range frenchVariants {
		if known.pattern.MatchString(words) {
			variants = append(variants, known.variant)
		}
	}
	switch {
	case len(variants) == 1:
		release.FrenchVariant = variants[0]
	case slices.Contains(variants, "vf2") || slices.Contains(variants, "vff") && slices.Contains(variants, "vfq"):
		// France and Quebec both.
		release.FrenchVariant = "vf2"
	case len(variants) > 1:
		release.FrenchVariant = variants[0]
	}
}

func readVersion(words string, release *Release) {
	for _, known := range editions {
		if known.pattern.MatchString(words) {
			release.Edition = known.edition

			break
		}
	}
	if proper.MatchString(words) {
		release.Proper = true
		release.Revision++
	}
	if found := repack.FindStringSubmatch(words); found != nil {
		release.Repack = true
		release.Revision += max(1, atoi(found[1]))
	}
}

// readGroup returns the group that signed name: what follows the last
// hyphen of the technical words or, without one, the last bracketed tag.
// A technical word or a list of languages is no group: the names of files
// end with their quality (Bluray-2160p) or their languages ([FR+EN]).
func readGroup(name string, details int) string {
	if details >= len(name) {
		return ""
	}

	signed, lastTag := name, ""
	for {
		found := trailingTag.FindStringSubmatchIndex(signed)
		if found == nil || found[0] < details {
			break
		}
		if lastTag == "" {
			lastTag = signed[found[2]:found[3]]
		}
		signed = signed[:found[0]]
	}

	if found := hyphenGroup.FindStringSubmatchIndex(signed); found != nil && found[0] >= details {
		if hyphen, signer := found[0]-details, signed[found[2]:found[3]]; !insideWord(signed[details:], hyphen) && !isTechnical(signer) {
			return signer
		}

		return ""
	}
	if _, listed := readBracketLanguages(lastTag); lastTag != "" && !isTechnical(lastTag) && !listed {
		return lastTag
	}

	return ""
}

// insideWord reports whether the character at index of words belongs to a
// technical word, like the hyphen of WEB-DL or DTS-HD.
func insideWord(words string, index int) bool {
	inside := func(pattern *regexp.Regexp) bool {
		for _, found := range pattern.FindAllStringIndex(words, -1) {
			if found[0] <= index && index < found[1] {
				return true
			}
		}

		return false
	}

	for _, known := range sources {
		if inside(known.pattern) {
			return true
		}
	}
	for _, known := range videoCodecs {
		if inside(known.pattern) {
			return true
		}
	}
	for _, known := range audioCodecs {
		if inside(known.pattern) {
			return true
		}
	}

	return false
}

// isTechnical reports whether a bracketed tag states a technical fact
// rather than a group.
func isTechnical(tag string) bool {
	var probe Release
	readVideo(tag, &probe)
	readAudio(tag, &probe)

	return probe.Source != "" || probe.Resolution != 0 || probe.VideoCodec != "" || probe.AudioCodec != "" ||
		probe.AudioChannels != "" || len(probe.HDR) > 0
}

// cleanTitle turns the part of a name that holds the title into the title:
// separators become spaces, and what wrapped it is dropped.
func cleanTitle(raw string) string {
	const wrapping = " .-([{"

	raw = strings.Trim(raw, wrapping)
	if strings.Contains(raw, " ") {
		// Written with spaces: dots belong to the title (Mr. Robot).
		return strings.Join(strings.Fields(raw), " ")
	}

	parts := strings.FieldsFunc(raw, func(r rune) bool { return r == '.' })
	var words []string
	for i := 0; i < len(parts); i++ {
		// Letters standing alone in a row are initials: S.H.I.E.L.D.
		run := i
		for run < len(parts) && isInitial(parts[run]) {
			run++
		}
		if run-i >= 2 {
			words = append(words, strings.Join(parts[i:run], ".")+".")
			i = run - 1

			continue
		}
		words = append(words, parts[i])
	}

	return strings.Join(words, " ")
}

func isInitial(word string) bool {
	r, size := utf8.DecodeRuneInString(word)

	return size == len(word) && unicode.IsLetter(r)
}

// span returns the integers from first to last, both included.
func span(first, last int) []int {
	values := make([]int, 0, last-first+1)
	for value := first; value <= last; value++ {
		values = append(values, value)
	}

	return values
}

// atoi reads digits a pattern already matched; anything else reads as 0.
func atoi(digits string) int {
	value, err := strconv.Atoi(digits)
	if err != nil {
		return 0
	}

	return value
}
