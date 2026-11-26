package core

import "strings"

// Tracks are the audio and subtitle languages found in a media file, as
// ISO 639-1 codes, each once, in the order of the file. A track whose
// language the file does not tell is left out.
type Tracks struct {
	Audio     []string
	Subtitles []string
	// Media is everything the probe read in the file (ADR 0044).
	Media MediaInfo
}

// Known tells that the file says the language of at least one audio track:
// without it, the tracks say nothing the release name does not.
func (t Tracks) Known() bool {
	return len(t.Audio) > 0
}

// iso639Alpha3 maps the three-letter codes a media file carries to ISO
// 639-1. Both the bibliographic and the terminological codes are listed.
var iso639Alpha3 = map[string]string{
	"fra": "fr", "fre": "fr", "eng": "en", "deu": "de", "ger": "de", "spa": "es", "ita": "it", "nld": "nl", "dut": "nl",
	"por": "pt", "jpn": "ja", "kor": "ko", "zho": "zh", "chi": "zh", "rus": "ru", "pol": "pl", "swe": "sv", "dan": "da",
	"nor": "no", "nob": "no", "fin": "fi", "hin": "hi", "tur": "tr", "ces": "cs", "cze": "cs", "ara": "ar", "heb": "he",
	"hun": "hu", "ell": "el", "gre": "el", "ukr": "uk", "tha": "th", "vie": "vi", "ron": "ro", "rum": "ro",
}

// LanguageFromTag turns the language tag of a track (a three-letter code,
// a two-letter one, with or without a region) into an ISO 639-1 code. It
// returns false for a tag that tells nothing (und, mis, zxx) or that is
// not known.
func LanguageFromTag(tag string) (string, bool) {
	tag = strings.ToLower(strings.TrimSpace(tag))
	if i := strings.IndexAny(tag, "-_"); i >= 0 {
		tag = tag[:i]
	}
	switch len(tag) {
	case 2:
		if tag[0] >= 'a' && tag[0] <= 'z' && tag[1] >= 'a' && tag[1] <= 'z' {
			return tag, true
		}
	case 3:
		code, found := iso639Alpha3[tag]

		return code, found
	}

	return "", false
}
