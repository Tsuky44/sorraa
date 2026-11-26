package parser

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// neutralWords are the words of a name that say nothing the decision
// weighs: streaming services, bit depth, scene tags, sites. They are known,
// not unknown.
var neutralWords = []string{
	// Streaming services.
	"amzn", "atvp", "cr", "crav", "dcu", "dsnp", "hbo", "hmax", "hulu", "ip", "it", "itunes", "max", "mubi",
	"nf", "now", "pcok", "pmtp", "red", "sho", "stan", "vrv",
	// Encoding.
	"8bit", "10bit", "12bit", "hi10", "hi10p", "sdr", "hybrid", "ma", "ws", "fs",
	// Scene tags.
	"complete", "custom", "dirfix", "dubbed", "hc", "internal", "limited", "nfo", "nfofix", "readnfo", "real",
	"subbed", "subfix", "syncfix", "multiple", "subtitle", "subtitles", "subs",
	// Sites that tag what they relay, and their domains.
	"eztv", "ettv", "rarbg", "rartv", "tgx", "yts", "yify", "ag", "mx", "re", "to",
}

// checksum is the CRC32 anime releases carry in brackets: [ABCD1234].
var checksum = regexp.MustCompile(`^[0-9A-Fa-f]{8}$`)

// recognisedPatterns are the patterns of recognised, built once.
var recognisedPatterns = recognised()

// recognised lists every pattern a technical word is read by but the audio
// channels, which are read first.
func recognised() []*regexp.Regexp {
	patterns := []*regexp.Regexp{
		resolutionLines, resolutionSize, resolution4K, remux, atmos, proper, repack,
		hdr10Plus, hdr10, dolby, hlg, germanDual, multiSubtitles, year,
		episodesMarker, seasonsMarker, seasonMarker, crossMarker, wordMarker,
	}
	for _, known := range sources {
		patterns = append(patterns, known.pattern)
	}
	for _, known := range videoCodecs {
		patterns = append(patterns, known.pattern)
	}
	for _, known := range audioCodecs {
		patterns = append(patterns, known.pattern)
	}
	for _, known := range subtitles {
		patterns = append(patterns, known.pattern)
	}
	for _, known := range languages {
		patterns = append(patterns, known.pattern)
	}
	for _, known := range editions {
		patterns = append(patterns, known.pattern)
	}

	return patterns
}

// unknownWords returns, as written and once each, the words of the
// technical part of a name that nothing recognises. What comes before the
// first technical word is free text, an episode title often, and the group
// is known.
func unknownWords(words, group string) []string {
	masked := []byte(words)
	first := len(words)
	mask := func(start, end int) {
		first = min(first, start)
		for i := start; i < end; i++ {
			masked[i] = ' '
		}
	}
	// The channels first, alone: their pattern takes the letter before
	// them, and an audio codec glued to them (DDP5.1) would hide them.
	for _, found := range channels.FindAllStringSubmatchIndex(words, -1) {
		mask(found[2], found[3])
	}
	for _, pattern := range recognisedPatterns {
		for _, found := range pattern.FindAllStringIndex(string(masked), -1) {
			mask(found[0], found[1])
		}
	}
	for _, found := range bracketTag.FindAllStringSubmatchIndex(words, -1) {
		if _, listed := readBracketLanguages(words[found[2]:found[3]]); listed {
			mask(found[0], found[1])
		}
	}

	var unknown []string
	fields := strings.FieldsFunc(string(masked[first:]), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	for _, word := range fields {
		lower := strings.ToLower(word)
		if strings.EqualFold(word, group) || slices.Contains(neutralWords, lower) || checksum.MatchString(word) || slices.Contains(unknown, word) {
			continue
		}
		unknown = append(unknown, word)
	}

	return unknown
}
