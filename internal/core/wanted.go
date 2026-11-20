package core

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

// Wanted is what a release is looked for: a title and, for a series, the
// part of it. An indexer answers a search with whatever resembles it; this
// is what tells the releases that are something else.
type Wanted struct {
	Kind MediaKind
	// Titles lists the names the title goes by: its title, its original
	// one.
	Titles []string
	// Year is the year the title was released, or 0 when unknown.
	Year int
	// Season and Episode name the part of a series that is wanted; nil
	// means any.
	Season  *int
	Episode *int
	// Absolute is the number of the wanted episode counted from the first
	// of the series; nil when it has none. Anime releases carry it alone.
	Absolute *int
	// Homonyms tells, for a film, that another film goes by one of its
	// titles (see HasHomonym): a release that gives no year may be that
	// one.
	Homonyms bool
}

// yearTolerance is how far the year of a film release may be from the year
// of the film: release dates differ by country.
const yearTolerance = 1

// rejections lists the reasons a release is not what is wanted.
func (w Wanted) rejections(release ReleaseInfo) []Rejection {
	var rejections []Rejection

	if !w.named(release.Title) {
		rejections = append(rejections, Rejection{Reason: RejectWrongTitle})
	}
	if w.Kind == MediaKindMovie && w.Year != 0 && release.Year != 0 &&
		(release.Year < w.Year-yearTolerance || release.Year > w.Year+yearTolerance) {
		rejections = append(rejections, Rejection{Reason: RejectWrongYear})
	}
	if w.Kind == MediaKindMovie && release.Year == 0 && w.Homonyms {
		rejections = append(rejections, Rejection{Reason: RejectYearUnknown})
	}
	if !w.holds(release) {
		rejections = append(rejections, Rejection{Reason: RejectWrongUnit})
	}

	return rejections
}

// HasHomonym tells whether, among the titles a metadata source found for
// the titles of a film, another film goes by one of them, however it is
// punctuated. A series has none to fear: its releases name their seasons.
func HasHomonym(media Media, found []TitleMetadata) bool {
	if media.Kind != MediaKindMovie {
		return false
	}
	keys := map[string]bool{}
	for _, title := range media.Titles() {
		if key := titleKey(title); key != "" {
			keys[key] = true
		}
	}
	for _, other := range found {
		if other.Kind != MediaKindMovie || other.TMDBID == media.TMDBID {
			continue
		}
		if keys[titleKey(other.Title)] || keys[titleKey(other.OriginalTitle)] {
			return true
		}
	}

	return false
}

// named tells whether a title read in a release name is one of the wanted
// ones, however it is punctuated; a series is often followed by its year.
func (w Wanted) named(title string) bool {
	key := titleKey(title)
	if key == "" {
		return false
	}
	for _, wanted := range w.Titles {
		wantedKey := titleKey(wanted)
		if wantedKey == "" {
			continue
		}
		if key == wantedKey || w.Year != 0 && key == wantedKey+strconv.Itoa(w.Year) {
			return true
		}
	}

	return false
}

// holds tells whether a release holds the wanted part of the title: a film
// is not cut in episodes, nor numbered as one; a release for a series names a season, the wanted
// one when one is, and the wanted episode unless it is the whole season.
func (w Wanted) holds(release ReleaseInfo) bool {
	if w.Kind == MediaKindMovie {
		return len(release.Seasons) == 0 && len(release.Episodes) == 0 && len(release.Absolute) == 0
	}
	if len(release.Seasons) == 0 {
		// Numbered from the first episode of the series.
		if len(release.Absolute) == 0 {
			return false
		}

		return w.Episode == nil || w.Absolute != nil && slices.Contains(release.Absolute, *w.Absolute)
	}
	if w.Season != nil && !slices.Contains(release.Seasons, *w.Season) {
		return false
	}
	if w.Season != nil && w.Episode != nil && len(release.Episodes) > 0 && !slices.Contains(release.Episodes, *w.Episode) {
		return false
	}

	return true
}

// folded maps the accented Latin letters, in lower case, to what release
// names write instead.
var folded = map[rune]string{
	'à': "a", 'á': "a", 'â': "a", 'ã': "a", 'ä': "a", 'å': "a", 'æ': "ae",
	'ç': "c",
	'è': "e", 'é': "e", 'ê': "e", 'ë': "e",
	'ì': "i", 'í': "i", 'î': "i", 'ï': "i",
	'ñ': "n",
	'ò': "o", 'ó': "o", 'ô': "o", 'õ': "o", 'ö': "o", 'ø': "o", 'œ': "oe",
	'ù': "u", 'ú': "u", 'û': "u", 'ü': "u",
	'ý': "y", 'ÿ': "y",
	'ß': "ss",
}

// plain writes a title the way release names do: without accents, "and"
// for "&", no apostrophes, and one space for any other punctuation. Case is
// kept.
func plain(title string) string {
	var out strings.Builder
	spaced := false
	for _, r := range title {
		switch {
		case r == '&':
			if out.Len() > 0 {
				out.WriteByte(' ')
			}
			out.WriteString("and")
			spaced = true

			continue
		case r == '\'' || r == '’':
			continue
		case !unicode.IsLetter(r) && !unicode.IsDigit(r):
			spaced = out.Len() > 0

			continue
		}

		if spaced {
			out.WriteByte(' ')
			spaced = false
		}
		lower := unicode.ToLower(r)
		replacement, accented := folded[lower]
		switch {
		case !accented:
			out.WriteRune(r)
		case lower == r:
			out.WriteString(replacement)
		default:
			out.WriteString(strings.ToUpper(replacement[:1]) + replacement[1:])
		}
	}

	return out.String()
}

// SearchText returns the text to ask an indexer for a title.
func SearchText(title string) string {
	return plain(title)
}

// titleKey reduces a title to what two spellings of it have in common.
func titleKey(title string) string {
	return strings.ToLower(strings.ReplaceAll(plain(title), " ", ""))
}

// CompareDecisions orders decisions, the release to prefer first: the
// accepted ones, then those in a wanted language, those with several audio
// tracks first, of the most wanted quality, with the best score of custom formats, of the latest revision.
func CompareDecisions(a, b Decision) int {
	first := func(yes bool) int {
		if yes {
			return 0
		}

		return 1
	}
	// A quality the profile does not accept has no rank: it comes last.
	rank := func(d Decision) int {
		if d.QualityRank == 0 {
			return d.QualityCount + 1
		}

		return d.QualityRank
	}

	return cmp.Or(
		cmp.Compare(first(a.Accepted), first(b.Accepted)),
		cmp.Compare(first(a.Language != LanguageOther), first(b.Language != LanguageOther)),
		cmp.Compare(first(a.Multilingual), first(b.Multilingual)),
		cmp.Compare(rank(a), rank(b)),
		cmp.Compare(b.FormatScore, a.FormatScore),
		cmp.Compare(b.Revision, a.Revision),
	)
}
