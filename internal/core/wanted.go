package core

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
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
	// IMDBID, TMDBID and TVDBID are the numbers of the title, when known: a
	// release an indexer says has one of them is for it, whatever its name.
	IMDBID string
	TMDBID int64
	TVDBID int64
}

// yearTolerance is how far the year of a release may be from the year of
// its film or series: release dates differ by country.
const yearTolerance = 1

// rejections lists the reasons a release is not what is wanted.
func (w Wanted) rejections(release ReleaseInfo) []Rejection {
	var rejections []Rejection

	identified := w.identified(release)
	if !identified && !w.named(release.Title) {
		rejections = append(rejections, Rejection{Reason: RejectWrongTitle})
	}
	// A series is named with the year it began when another goes by its
	// title (One Piece 1999 and 2023): a release of the other year is for
	// the other one, unless the indexer numbers it as the wanted one.
	if w.Year != 0 && release.Year != 0 && (release.Year < w.Year-yearTolerance || release.Year > w.Year+yearTolerance) &&
		(w.Kind == MediaKindMovie || !identified) {
		rejections = append(rejections, Rejection{Reason: RejectWrongYear})
	}
	// A film the indexer identifies by its numbers is not its homonym.
	if w.Kind == MediaKindMovie && release.Year == 0 && w.Homonyms && !identified {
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

// identified tells whether the indexer says a release is for the wanted
// title: one of its numbers is the title's. A number that differs says
// nothing: indexers mislabel too, and the name is read then.
func (w Wanted) identified(release ReleaseInfo) bool {
	return sameIDs(w.IMDBID, w.TMDBID, w.TVDBID, release.IMDBID, release.TMDBID, release.TVDBID)
}

// sameIDs tells whether two titles share a number they both have.
func sameIDs(imdbA string, tmdbA, tvdbA int64, imdbB string, tmdbB, tvdbB int64) bool {
	return imdbA != "" && strings.EqualFold(imdbA, imdbB) || tmdbA != 0 && tmdbA == tmdbB || tvdbA != 0 && tvdbA == tvdbB
}

// named tells whether a title read in a release name is one of the wanted
// ones, however it is spelled; a series is often followed by its year. Left
// without its article, a title is still the wanted one.
func (w Wanted) named(title string) bool {
	return w.namedBy(title, titleKey) || w.namedBy(title, bareKey)
}

func (w Wanted) namedBy(title string, key func(string) string) bool {
	read := key(title)
	if read == "" {
		return false
	}
	for _, wanted := range w.Titles {
		wantedKey := key(wanted)
		if wantedKey == "" {
			continue
		}
		if read == wantedKey || w.Year != 0 && read == wantedKey+strconv.Itoa(w.Year) {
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

// foldedLetters lists, by the letter release names write instead, the
// accented Latin letters in lower case: Latin-1, Latin Extended-A and B, and
// Latin Extended Additional (Vietnamese among others). A letter outside it is
// kept as it is.
var foldedLetters = map[string]string{
	"a":  "àáâãäåāăąǎǟǡǻȁȃȧạảấầẩẫậắằẳẵặḁẚ",
	"b":  "ḃḅḇƀ",
	"c":  "çćĉċčḉƈ",
	"d":  "ďđḋḍḏḑḓɗð",
	"e":  "èéêëēĕėęěȅȇȩḕḗḙḛḝẹẻẽếềểễệ",
	"f":  "ḟƒ",
	"g":  "ĝğġģǧǵḡǥ",
	"h":  "ĥħḣḥḧḩḫȟẖ",
	"i":  "ìíîïĩīĭįıǐȉȋḭḯỉị",
	"j":  "ĵǰ",
	"k":  "ķĸǩḱḳḵ",
	"l":  "ĺļľŀłḷḹḻḽ",
	"m":  "ḿṁṃ",
	"n":  "ñńņňŉŋǹṅṇṉṋ",
	"o":  "òóôõöøōŏőơǒǫǭǿȍȏȫȭȯȱṍṏṑṓọỏốồổỗộớờởỡợ",
	"p":  "ṕṗ",
	"r":  "ŕŗřȑȓṙṛṝṟ",
	"s":  "śŝşšſșṡṣṥṧṩ",
	"t":  "ţťŧțṫṭṯṱẗ",
	"u":  "ùúûüũūŭůűųưǔǖǘǚǜȕȗṳṵṷṹṻụủứừửữự",
	"v":  "ṽṿ",
	"w":  "ŵẁẃẅẇẉẘ",
	"x":  "ẋẍ",
	"y":  "ýÿŷȳẏẙỳỵỷỹ",
	"z":  "źżžẑẓẕƶ",
	"ae": "æǣǽ",
	"oe": "œ",
	"ss": "ß",
	"ij": "ĳ",
	"th": "þ",
}

// folded maps each letter of foldedLetters to what release names write
// instead.
var folded = func() map[rune]string {
	byLetter := map[rune]string{}
	for plain, letters := range foldedLetters {
		for _, letter := range letters {
			byLetter[letter] = plain
		}
	}

	return byLetter
}()

// plain writes a title the way release names do: without accents, "and"
// for "&", no apostrophes, and one space for any other punctuation. Case is
// kept. An accent written apart from its letter, as a combining mark, is
// dropped.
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
		case r == '\'' || r == '’' || unicode.Is(unicode.Mn, r):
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

// titleKey reduces a title to what two spellings of it have in common: no
// case, no punctuation, a numeral in Arabic figures, "and" however it is
// written.
func titleKey(title string) string {
	return strings.Join(keyWords(title), "")
}

// bareKey is titleKey without the article that opens a title, the last
// resort of a name that leaves it out ("Office" for "The Office"). A title
// that is an article alone keeps it.
func bareKey(title string) string {
	words := keyWords(title)
	if len(words) > 1 && slices.Contains(articles, words[0]) {
		words = words[1:]
	}

	return strings.Join(words, "")
}

// articles are the definite articles a title may open with and a release
// name leave out.
var articles = []string{"the", "le", "la", "les"}

// keyWords returns the words of a title as titleKey compares them. A letter
// among initials ("S H I E L D") is no numeral.
func keyWords(title string) []string {
	words := strings.Fields(strings.ToLower(plain(title)))
	initial := func(i int) bool { return i >= 0 && i < len(words) && utf8.RuneCountInString(words[i]) == 1 }
	numbers := make([]string, len(words))
	for i, word := range words {
		switch {
		case word == "et":
			numbers[i] = "and"
		case romanValue(word) > 0 && (!initial(i) || !initial(i-1) && !initial(i+1)):
			numbers[i] = strconv.Itoa(romanValue(word))
		default:
			numbers[i] = word
		}
	}

	return numbers
}

// romanValue reads a numeral of I, V and X up to 39 written in lower case,
// the way sequels are numbered ("ii", "xiv"), or returns 0. Only the
// canonical spelling counts: "iiii" is a word. A lone "i" or "v" reads as a
// numeral too, which is harmless: both sides of a comparison read it alike.
func romanValue(word string) int {
	if word == "" || len(word) > 6 || strings.Trim(word, "ivx") != "" {
		return 0
	}
	value := 0
	for i := 0; i < len(word); i++ {
		digit := romanDigit(word[i])
		if i+1 < len(word) && digit < romanDigit(word[i+1]) {
			value -= digit
		} else {
			value += digit
		}
	}
	if value <= 0 || value > 39 || roman(value) != word {
		return 0
	}

	return value
}

func romanDigit(letter byte) int {
	switch letter {
	case 'x':
		return 10
	case 'v':
		return 5
	default:
		return 1
	}
}

// roman writes a number from 1 to 39 in lower-case Roman numerals.
func roman(value int) string {
	units := []string{"", "i", "ii", "iii", "iv", "v", "vi", "vii", "viii", "ix"}

	return strings.Repeat("x", value/10) + units[value%10]
}

// CompareDecisions orders decisions, the release to prefer first (ADR 0034):
// the accepted ones, then those in a wanted language, those with several
// audio tracks first, a season pack the profile ranks after the episodes
// last, then the most wanted quality. Within a quality: the healthiest
// torrents, the best score of custom formats, the latest revision, a size
// near the ideal of the quality, the indexer asked first, the protocol the
// profile prefers.
func CompareDecisions(a, b Decision) int {
	order, _ := compareDecisions(a, b)

	return order
}

// RankedBy names the criterion that sets a before or after b, or
// RankedEqual when the engine ranks them alike (ADR 0039).
func RankedBy(a, b Decision) RankCriterion {
	_, criterion := compareDecisions(a, b)

	return criterion
}

// compareDecisions is CompareDecisions with the criterion that settled it.
func compareDecisions(a, b Decision) (int, RankCriterion) {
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

	for _, criterion := range [...]struct {
		name  RankCriterion
		order int
	}{
		{RankedByAcceptance, cmp.Compare(first(a.Accepted), first(b.Accepted))},
		{RankedByLanguage, cmp.Compare(first(a.Language != LanguageOther), first(b.Language != LanguageOther))},
		{RankedByTracks, cmp.Compare(first(a.Multilingual), first(b.Multilingual))},
		{RankedByPack, cmp.Compare(first(!a.AfterEpisodes), first(!b.AfterEpisodes))},
		{RankedByQuality, cmp.Compare(rank(a), rank(b))},
		{RankedByHealth, cmp.Compare(healthPlace(a.Health), healthPlace(b.Health))},
		{RankedByFormatScore, cmp.Compare(b.FormatScore, a.FormatScore)},
		{RankedByRevision, cmp.Compare(b.Revision, a.Revision)},
		{RankedBySize, cmp.Compare(sizePlace(a.SizeFit), sizePlace(b.SizeFit))},
		{RankedByIndexer, cmp.Compare(indexerPlace(a.IndexerPriority), indexerPlace(b.IndexerPriority))},
		{RankedByProtocol, cmp.Compare(first(a.ProtocolPreferred), first(b.ProtocolPreferred))},
	} {
		if criterion.order != 0 {
			return criterion.order, criterion.name
		}
	}

	return 0, RankedEqual
}
