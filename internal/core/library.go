package core

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// LibraryState says where a media stands, from its films and episodes out,
// specials aside. A media can be in several states at once (ADR 0040).
type LibraryState string

// The states of a media in the library.
const (
	// LibraryStateComplete is a media of which every film or episode out
	// is held, at least one being out.
	LibraryStateComplete LibraryState = "complete"
	// LibraryStateIncomplete is a media of which a film or episode is out
	// and not held.
	LibraryStateIncomplete LibraryState = "incomplete"
	// LibraryStateNoFile is a media of which no file is held at all.
	LibraryStateNoFile LibraryState = "no_file"
	// LibraryStateUpcoming is a media of which a film or episode is not
	// out yet, or has no known date.
	LibraryStateUpcoming LibraryState = "upcoming"
	// LibraryStateCutoffUnmet is a media of which a film or episode is held
	// in a quality below the cutoff of the profile of its version.
	LibraryStateCutoffUnmet LibraryState = "cutoff_unmet"
)

// Valid reports whether s is a state the library knows.
func (s LibraryState) Valid() bool {
	switch s {
	case LibraryStateComplete, LibraryStateIncomplete, LibraryStateNoFile, LibraryStateUpcoming, LibraryStateCutoffUnmet:
		return true
	}

	return false
}

// VersionSummary is a version of a media as the library listing sees it.
type VersionSummary struct {
	ID           int64
	Name         string
	RootFolderID int64
	// QualityProfileID is the profile the version was given, 0 when it
	// follows the default of its kind; EffectiveQualityProfileID is the one
	// that applies, set by MediaSummary.WithProfiles.
	QualityProfileID          int64
	EffectiveQualityProfileID int64
}

// FileGroup is what a version of a media holds in one quality.
type FileGroup struct {
	VersionID int64
	Quality   Quality
	// Units counts the films and episodes held, specials included.
	Units int
	// Files counts the files on disk; a file holding several episodes is
	// one file.
	Files int
	Size  int64
}

// QualityCount is how many films or episodes a media holds in a quality.
type QualityCount struct {
	Quality Quality
	Units   int
}

// MediaSummary is a media at a glance: enough to filter, sort and show it
// without its units and files. Counts of units are of the films and
// episodes, specials aside.
type MediaSummary struct {
	MediaID          int64
	Kind             MediaKind
	Title            string
	OriginalTitle    string
	Year             int
	OriginalLanguage string
	RuntimeMinutes   int
	Monitored        bool
	AddedAt          time.Time
	TMDBID           int64
	TVDBID           int64
	IMDBID           string
	// Overview and PosterPath are what the listing shows of the media beside
	// its title.
	Overview   string
	PosterPath string
	// SeriesStatus says whether a series goes on (ADR 0048); empty for a
	// film and while the source has not said.
	SeriesStatus SeriesStatus
	Versions     []VersionSummary
	// Seasons counts the seasons, specials aside.
	Seasons int
	Units   int
	// Released counts the units already out; Held those of them a version
	// holds a file of.
	Released int
	Held     int
	// NextRelease is the date of the next unit to come out and LastRelease
	// that of the latest already out; zero when there is none.
	NextRelease time.Time
	LastRelease time.Time
	FileGroups  []FileGroup
	// AudioLanguages are the ISO 639-1 codes of the audio tracks of the
	// files, sorted.
	AudioLanguages []string
	// BelowCutoff counts the units held below the cutoff of the profile of
	// their version, set by WithProfiles.
	BelowCutoff int
}

// LibraryChanges is what changed in the library since a revision of it
// (ADR 0049).
type LibraryChanges struct {
	// All says every media changed, the quality profiles having changed:
	// the summaries are to be read again whole.
	All bool
	// MediaIDs are the media changed, by id; Summaries those of them still
	// in the library, by id. A media changed without a summary was removed.
	MediaIDs  []int64
	Summaries []MediaSummary
}

// Merged returns summaries, by id, with the changes: the summaries of the
// media changed in place of theirs, those removed taken out. summaries is
// left as it is.
func (c LibraryChanges) Merged(summaries []MediaSummary) []MediaSummary {
	changed := make(map[int64]bool, len(c.MediaIDs))
	for _, id := range c.MediaIDs {
		changed[id] = true
	}
	merged := make([]MediaSummary, 0, len(summaries)+len(c.Summaries))
	for _, summary := range summaries {
		if !changed[summary.MediaID] {
			merged = append(merged, summary)
		}
	}
	merged = append(merged, c.Summaries...)
	slices.SortFunc(merged, func(a, b MediaSummary) int { return cmp.Compare(a.MediaID, b.MediaID) })

	return merged
}

// WithProfiles returns the summary with what depends on the quality
// profiles: the profile each version follows, its own or the default of the
// kind, and the units held below the cutoff of that profile.
func (s MediaSummary) WithProfiles(profiles []QualityProfile) MediaSummary {
	var fallback int64
	byID := make(map[int64]QualityProfile, len(profiles))
	for _, profile := range profiles {
		byID[profile.ID] = profile
		if slices.Contains(profile.DefaultFor, s.Kind) {
			fallback = profile.ID
		}
	}

	versions := slices.Clone(s.Versions)
	effective := make(map[int64]int64, len(versions))
	for i, version := range versions {
		versions[i].EffectiveQualityProfileID = fallback
		if version.QualityProfileID != 0 {
			versions[i].EffectiveQualityProfileID = version.QualityProfileID
		}
		effective[version.ID] = versions[i].EffectiveQualityProfileID
	}
	s.Versions = versions

	s.BelowCutoff = 0
	for _, group := range s.FileGroups {
		profile, known := byID[effective[group.VersionID]]
		if known && !profile.CutoffMet(group.Quality) {
			s.BelowCutoff += group.Units
		}
	}

	return s
}

// Files counts the files the media holds on disk.
func (s MediaSummary) Files() int {
	total := 0
	for _, group := range s.FileGroups {
		total += group.Files
	}

	return total
}

// SizeOnDisk is what the files of the media take, in bytes.
func (s MediaSummary) SizeOnDisk() int64 {
	var total int64
	for _, group := range s.FileGroups {
		total += group.Size
	}

	return total
}

// Qualities lists the qualities the media holds, over all its versions,
// the best first.
func (s MediaSummary) Qualities() []QualityCount {
	units := make(map[Quality]int)
	for _, group := range s.FileGroups {
		units[group.Quality] += group.Units
	}
	counts := make([]QualityCount, 0, len(units))
	for _, definition := range qualityDefinitions {
		if n, held := units[definition.Quality]; held {
			counts = append(counts, QualityCount{Quality: definition.Quality, Units: n})
		}
	}

	return counts
}

// In reports whether the media is in the given state.
func (s MediaSummary) In(state LibraryState) bool {
	switch state {
	case LibraryStateComplete:
		return s.Released > 0 && s.Held == s.Released
	case LibraryStateIncomplete:
		return s.Held < s.Released
	case LibraryStateNoFile:
		return s.Files() == 0
	case LibraryStateUpcoming:
		return s.Released < s.Units
	case LibraryStateCutoffUnmet:
		return s.BelowCutoff > 0
	}

	return false
}

// bestQualityRank is the place of the best quality the media holds among
// all qualities, 0 for the best of all; ok is false when nothing is held.
func (s MediaSummary) bestQualityRank() (rank int, ok bool) {
	rank = len(qualityDefinitions)
	for _, group := range s.FileGroups {
		i := slices.IndexFunc(qualityDefinitions, func(d QualityDefinition) bool { return d.Quality == group.Quality })
		if i >= 0 && i < rank {
			rank, ok = i, true
		}
	}

	return rank, ok
}

// LibraryCriteria narrows a listing of the library. A zero field keeps
// every media; the criteria add up, and a media meets a list when it meets
// one of its values.
type LibraryCriteria struct {
	Kind MediaKind
	// Search keeps the media whose title or original title contains it,
	// whatever the case.
	Search string
	// TMDBID, TVDBID and IMDBID keep the media with that number.
	TMDBID int64
	TVDBID int64
	IMDBID string
	// Monitored keeps the monitored media, or the others; nil keeps both.
	Monitored *bool
	States    []LibraryState
	// QualityProfileIDs keeps the media a version of which follows one of
	// these profiles, its own or the default of its kind.
	QualityProfileIDs []int64
	// Qualities keeps the media holding a file of one of them.
	Qualities []Quality
	// RootFolderIDs keeps the media a version of which is kept under one
	// of them.
	RootFolderIDs []int64
	// SizeMin and SizeMax bound what the files take, in bytes.
	SizeMin *int64
	SizeMax *int64
	// YearFrom and YearTo bound the year, 0 for no bound; a media of
	// unknown year is left out by a bound.
	YearFrom int
	YearTo   int
	// OriginalLanguages and AudioLanguages are ISO 639-1 codes.
	OriginalLanguages []string
	AudioLanguages    []string
	// AddedFrom keeps the media added at that time or later, AddedTo those
	// added before it; zero for no bound.
	AddedFrom time.Time
	AddedTo   time.Time
	// AddedWithinDays keeps the media added in the last days, 0 for no
	// bound; At turns it into a time.
	AddedWithinDays int
	// RuntimeMin and RuntimeMax bound the runtime, in minutes; a media of
	// unknown runtime is left out by a bound.
	RuntimeMin *int
	RuntimeMax *int
}

// The bounds of the criteria.
const (
	maxSearchRunes   = 200
	minCriteriaYear  = 1800
	maxCriteriaYear  = 3000
	maxRuntimeBound  = 10000
	maxAddedDays     = 36500
	languageCodeSize = 2
)

// Validate reports criteria that cannot narrow anything, wrapping
// ErrInvalid.
func (c LibraryCriteria) Validate() error {
	var problems []string
	if c.Kind != "" && !c.Kind.Valid() {
		problems = append(problems, fmt.Sprintf("unknown kind %q", c.Kind))
	}
	if utf8.RuneCountInString(c.Search) > maxSearchRunes {
		problems = append(problems, fmt.Sprintf("search longer than %d characters", maxSearchRunes))
	}
	if c.TMDBID < 0 || c.TVDBID < 0 {
		problems = append(problems, "negative title number")
	}
	for _, state := range c.States {
		if !state.Valid() {
			problems = append(problems, fmt.Sprintf("unknown state %q", state))
		}
	}
	for _, quality := range c.Qualities {
		if !quality.Valid() {
			problems = append(problems, fmt.Sprintf("unknown quality %q", quality))
		}
	}
	if slices.ContainsFunc(c.QualityProfileIDs, func(id int64) bool { return id < 1 }) ||
		slices.ContainsFunc(c.RootFolderIDs, func(id int64) bool { return id < 1 }) {
		problems = append(problems, "profile and root folder ids start at 1")
	}
	if (c.SizeMin != nil && *c.SizeMin < 0) || (c.SizeMax != nil && *c.SizeMax < 0) {
		problems = append(problems, "negative size")
	}
	if c.SizeMin != nil && c.SizeMax != nil && *c.SizeMin > *c.SizeMax {
		problems = append(problems, "smallest size above the largest")
	}
	for _, year := range []int{c.YearFrom, c.YearTo} {
		if year != 0 && (year < minCriteriaYear || year > maxCriteriaYear) {
			problems = append(problems, fmt.Sprintf("year %d outside %d to %d", year, minCriteriaYear, maxCriteriaYear))
		}
	}
	if c.YearFrom != 0 && c.YearTo != 0 && c.YearFrom > c.YearTo {
		problems = append(problems, "first year after the last")
	}
	for _, code := range slices.Concat(c.OriginalLanguages, c.AudioLanguages) {
		if !isLanguageCode(code) {
			problems = append(problems, fmt.Sprintf("language %q is not an ISO 639-1 code", code))
		}
	}
	if !c.AddedFrom.IsZero() && !c.AddedTo.IsZero() && c.AddedFrom.After(c.AddedTo) {
		problems = append(problems, "added from after added to")
	}
	if c.AddedWithinDays < 0 || c.AddedWithinDays > maxAddedDays {
		problems = append(problems, fmt.Sprintf("added within 0 to %d days", maxAddedDays))
	}
	for _, bound := range []*int{c.RuntimeMin, c.RuntimeMax} {
		if bound != nil && (*bound < 0 || *bound > maxRuntimeBound) {
			problems = append(problems, fmt.Sprintf("runtime outside 0 to %d minutes", maxRuntimeBound))
		}
	}
	if c.RuntimeMin != nil && c.RuntimeMax != nil && *c.RuntimeMin > *c.RuntimeMax {
		problems = append(problems, "shortest runtime above the longest")
	}
	if len(problems) > 0 {
		return fmt.Errorf("%w: %s", ErrInvalid, strings.Join(problems, "; "))
	}

	return nil
}

func isLanguageCode(code string) bool {
	if len(code) != languageCodeSize {
		return false
	}
	for _, r := range code {
		if r < 'a' || r > 'z' {
			return false
		}
	}

	return true
}

// At returns the criteria as they apply at the time now: the last days
// asked for become the time they start from, or the later of it and
// AddedFrom.
func (c LibraryCriteria) At(now time.Time) LibraryCriteria {
	if c.AddedWithinDays > 0 {
		if from := now.AddDate(0, 0, -c.AddedWithinDays); from.After(c.AddedFrom) {
			c.AddedFrom = from
		}
		c.AddedWithinDays = 0
	}

	return c
}

// Keep reports whether the media of the summary meets the criteria.
// Criteria that do not validate keep nothing they cannot judge.
func (c LibraryCriteria) Keep(s MediaSummary) bool {
	return c.keepsColumns(s) && c.keepsVersions(s) && c.keepsFiles(s) && c.keepsStates(s)
}

// searchKey is what a search and a title are compared by: no case, no
// accent, no apostrophe, punctuation or space, so that "L’amour est dans le
// pre" finds "L'amour est dans le pré".
func searchKey(text string) string {
	return strings.ReplaceAll(strings.ToLower(plain(text)), " ", "")
}

// keepsColumns judges what the media itself says.
func (c LibraryCriteria) keepsColumns(s MediaSummary) bool {
	if c.Kind != "" && s.Kind != c.Kind {
		return false
	}
	if search := searchKey(c.Search); search != "" &&
		!strings.Contains(searchKey(s.Title), search) && !strings.Contains(searchKey(s.OriginalTitle), search) {
		return false
	}
	if (c.TMDBID != 0 && s.TMDBID != c.TMDBID) || (c.TVDBID != 0 && s.TVDBID != c.TVDBID) ||
		(c.IMDBID != "" && !strings.EqualFold(s.IMDBID, c.IMDBID)) {
		return false
	}
	if c.Monitored != nil && s.Monitored != *c.Monitored {
		return false
	}
	if (c.YearFrom != 0 || c.YearTo != 0) && !between(s.Year, c.YearFrom, c.YearTo, s.Year != 0) {
		return false
	}
	if len(c.OriginalLanguages) > 0 && !slices.Contains(c.OriginalLanguages, s.OriginalLanguage) {
		return false
	}
	if !c.AddedFrom.IsZero() && s.AddedAt.Before(c.AddedFrom) {
		return false
	}
	if !c.AddedTo.IsZero() && !s.AddedAt.Before(c.AddedTo) {
		return false
	}
	if c.RuntimeMin != nil && (s.RuntimeMinutes == 0 || s.RuntimeMinutes < *c.RuntimeMin) {
		return false
	}

	return c.RuntimeMax == nil || (s.RuntimeMinutes != 0 && s.RuntimeMinutes <= *c.RuntimeMax)
}

// between reports whether value lies within the bounds, 0 being no bound;
// known is false for a value the media does not have.
func between(value, from, to int, known bool) bool {
	return known && (from == 0 || value >= from) && (to == 0 || value <= to)
}

// keepsVersions judges the profiles and root folders of the versions.
func (c LibraryCriteria) keepsVersions(s MediaSummary) bool {
	if len(c.QualityProfileIDs) > 0 && !slices.ContainsFunc(s.Versions, func(v VersionSummary) bool {
		return slices.Contains(c.QualityProfileIDs, v.EffectiveQualityProfileID)
	}) {
		return false
	}

	return len(c.RootFolderIDs) == 0 || slices.ContainsFunc(s.Versions, func(v VersionSummary) bool {
		return slices.Contains(c.RootFolderIDs, v.RootFolderID)
	})
}

// keepsFiles judges the files: their qualities, languages and size.
func (c LibraryCriteria) keepsFiles(s MediaSummary) bool {
	if len(c.Qualities) > 0 && !slices.ContainsFunc(s.FileGroups, func(g FileGroup) bool {
		return slices.Contains(c.Qualities, g.Quality)
	}) {
		return false
	}
	if len(c.AudioLanguages) > 0 && !slices.ContainsFunc(s.AudioLanguages, func(code string) bool {
		return slices.Contains(c.AudioLanguages, code)
	}) {
		return false
	}
	size := s.SizeOnDisk()

	return (c.SizeMin == nil || size >= *c.SizeMin) && (c.SizeMax == nil || size <= *c.SizeMax)
}

func (c LibraryCriteria) keepsStates(s MediaSummary) bool {
	return len(c.States) == 0 || slices.ContainsFunc(c.States, s.In)
}

// LibrarySortField is what a listing of the library is ordered by.
type LibrarySortField string

// The orders of the library; the empty field is the order of addition.
const (
	LibrarySortTitle       LibrarySortField = "title"
	LibrarySortYear        LibrarySortField = "year"
	LibrarySortAdded       LibrarySortField = "added"
	LibrarySortSize        LibrarySortField = "size"
	LibrarySortProgress    LibrarySortField = "progress"
	LibrarySortQuality     LibrarySortField = "quality"
	LibrarySortRuntime     LibrarySortField = "runtime"
	LibrarySortLastRelease LibrarySortField = "last_release"
	LibrarySortNextRelease LibrarySortField = "next_release"
)

// LibrarySort orders a listing of the library.
type LibrarySort struct {
	// Field is empty for the order of addition.
	Field      LibrarySortField
	Descending bool
}

// Validate reports an order the library does not know, wrapping ErrInvalid.
func (o LibrarySort) Validate() error {
	switch o.Field {
	case "", LibrarySortTitle, LibrarySortYear, LibrarySortAdded, LibrarySortSize, LibrarySortProgress,
		LibrarySortQuality, LibrarySortRuntime, LibrarySortLastRelease, LibrarySortNextRelease:
		return nil
	}

	return fmt.Errorf("%w: unknown sort %q", ErrInvalid, o.Field)
}

// Compare orders two summaries: by the field, an unknown value last
// whatever the direction, then by title and by order of addition. It is a
// total order: only a media compares equal to itself.
func (o LibrarySort) Compare(a, b MediaSummary) int {
	return o.compare(sortable{&a, foldTitle(a.Title)}, sortable{&b, foldTitle(b.Title)})
}

// sortable is a summary with its title folded once for the comparisons.
type sortable struct {
	summary *MediaSummary
	title   string
}

func (o LibrarySort) compare(a, b sortable) int {
	if o.Field == "" {
		return o.directed(cmp.Compare(a.summary.MediaID, b.summary.MediaID))
	}
	if c := o.compareField(a, b); c != 0 {
		return c
	}
	if c := cmp.Compare(a.title, b.title); c != 0 {
		return c
	}

	return cmp.Compare(a.summary.MediaID, b.summary.MediaID)
}

// Sorted returns the summaries in the order of Compare, each title folded
// once rather than at every comparison (NF-01, ADR 0044).
func (o LibrarySort) Sorted(summaries []MediaSummary) []MediaSummary {
	keys := make([]sortable, len(summaries))
	for i := range summaries {
		keys[i] = sortable{&summaries[i], foldTitle(summaries[i].Title)}
	}
	slices.SortFunc(keys, o.compare)
	sorted := make([]MediaSummary, len(keys))
	for i, key := range keys {
		sorted[i] = *key.summary
	}

	return sorted
}

// After returns the index of the first of sorted summaries, in the order of
// Compare, that comes after anchor: len(sorted) when none does.
func (o LibrarySort) After(sorted []MediaSummary, anchor MediaSummary) int {
	after := sortable{&anchor, foldTitle(anchor.Title)}
	index, _ := slices.BinarySearchFunc(sorted, after, func(s MediaSummary, target sortable) int {
		if o.compare(sortable{&s, foldTitle(s.Title)}, target) <= 0 {
			return -1
		}

		return 1
	})

	return index
}

func (o LibrarySort) directed(c int) int {
	if o.Descending {
		return -c
	}

	return c
}

// compareField compares the field only, unknown values last.
func (o LibrarySort) compareField(x, y sortable) int {
	a, b := x.summary, y.summary
	switch o.Field {
	case LibrarySortTitle:
		return o.directed(cmp.Compare(x.title, y.title))
	case LibrarySortYear:
		return o.known(a.Year != 0, b.Year != 0, cmp.Compare(a.Year, b.Year))
	case LibrarySortAdded:
		return o.directed(a.AddedAt.Compare(b.AddedAt))
	case LibrarySortSize:
		return o.directed(cmp.Compare(a.SizeOnDisk(), b.SizeOnDisk()))
	case LibrarySortProgress:
		// held/released against held/released, without dividing.
		return o.known(a.Released > 0, b.Released > 0, cmp.Compare(a.Held*b.Released, b.Held*a.Released))
	case LibrarySortQuality:
		rankA, heldA := a.bestQualityRank()
		rankB, heldB := b.bestQualityRank()
		// A lower rank is a better quality: ascending goes from the worst.
		return o.known(heldA, heldB, cmp.Compare(rankB, rankA))
	case LibrarySortRuntime:
		return o.known(a.RuntimeMinutes != 0, b.RuntimeMinutes != 0, cmp.Compare(a.RuntimeMinutes, b.RuntimeMinutes))
	case LibrarySortLastRelease:
		return o.known(!a.LastRelease.IsZero(), !b.LastRelease.IsZero(), a.LastRelease.Compare(b.LastRelease))
	case LibrarySortNextRelease:
		return o.known(!a.NextRelease.IsZero(), !b.NextRelease.IsZero(), a.NextRelease.Compare(b.NextRelease))
	}

	return 0
}

// known puts an unknown value last and directs the comparison of two known
// ones.
func (o LibrarySort) known(knownA, knownB bool, c int) int {
	switch {
	case knownA && knownB:
		return o.directed(c)
	case knownA:
		return -1
	case knownB:
		return 1
	}

	return 0
}

// foldTitle is a title as it sorts: in lower case, the accents of Latin
// letters dropped, so that "École" sorts with "Ecole".
func foldTitle(title string) string {
	return strings.Map(unaccent, strings.ToLower(title))
}

// unaccent returns the base letter of an accented lower-case Latin letter,
// and any other rune as it is.
func unaccent(r rune) rune {
	if r < 'à' {
		return r
	}
	for _, group := range [...]struct {
		base    rune
		letters string
	}{
		{'a', "àáâãäåā"},
		{'c', "çćč"},
		{'e', "èéêëēė"},
		{'i', "ìíîïī"},
		{'n', "ñń"},
		{'o', "òóôõöøō"},
		{'u', "ùúûüū"},
		{'y', "ýÿ"},
		{'s', "śš"},
		{'z', "źżž"},
	} {
		if strings.ContainsRune(group.letters, r) {
			return group.base
		}
	}

	return r
}

// LibraryFilter is criteria of the library saved under a name.
type LibraryFilter struct {
	ID       int64
	Name     string
	Criteria LibraryCriteria
}

// maxLibraryFilterNameRunes bounds the name of a saved filter.
const maxLibraryFilterNameRunes = 100

// NewLibraryFilter checks a saved filter before it is kept: a name of 1 to
// 100 characters, criteria that validate.
func NewLibraryFilter(name string, criteria LibraryCriteria) (LibraryFilter, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > maxLibraryFilterNameRunes {
		return LibraryFilter{}, fmt.Errorf("%w: a filter is named with 1 to %d characters", ErrInvalid, maxLibraryFilterNameRunes)
	}
	if err := criteria.Validate(); err != nil {
		return LibraryFilter{}, err
	}

	return LibraryFilter{Name: name, Criteria: criteria}, nil
}
