package core

import (
	"cmp"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
)

// PlaceKind tells what a place of the server to start browsing from is
// (ADR 0041).
type PlaceKind string

// The kinds of places.
const (
	// PlaceRoot is the top of the file system.
	PlaceRoot PlaceKind = "root"
	// PlaceMount is a mount point, such as a volume given to a container.
	PlaceMount PlaceKind = "mount"
	// PlaceMedia is a folder that commonly holds media (/media, /mnt…).
	PlaceMedia PlaceKind = "media"
	// PlaceHome is the home folder of the server's process.
	PlaceHome PlaceKind = "home"
	// PlaceDrive is a drive of Windows.
	PlaceDrive PlaceKind = "drive"
)

// ServerPlace is a folder of the server to start browsing from.
type ServerPlace struct {
	Path string
	Kind PlaceKind
}

// pseudoFolders are the file systems of the system: they hold no media and
// tell about the machine.
var pseudoFolders = []string{"/proc", "/sys", "/dev"}

// BrowsablePath returns the cleaned path of a folder the folder browser may
// list. It returns an error wrapping ErrInvalid for a path that is not
// absolute, and ErrFolderNotBrowsable for a pseudo file system of the
// system or a hidden folder.
func BrowsablePath(path string) (string, error) {
	path = strings.TrimSpace(path)
	if !filepath.IsAbs(path) {
		return "", fmt.Errorf("%w: folder path %q is not absolute", ErrInvalid, path)
	}
	clean := filepath.Clean(path)
	slashed := filepath.ToSlash(clean)
	for _, pseudo := range pseudoFolders {
		if slashed == pseudo || strings.HasPrefix(slashed, pseudo+"/") {
			return "", fmt.Errorf("%w: %s", ErrFolderNotBrowsable, clean)
		}
	}
	for element := range strings.SplitSeq(slashed, "/") {
		if strings.HasPrefix(element, ".") {
			return "", fmt.Errorf("%w: %s is hidden", ErrFolderNotBrowsable, clean)
		}
	}

	return clean, nil
}

// SurveyRules is what a survey of a place is told: how far it walks and
// how it reads the names it finds.
type SurveyRules struct {
	// Depth is how many levels of folders under the place are walked.
	Depth int
	// Entries and Videos stop the walk of a place when it has seen that
	// many entries or videos: its counts are then lower bounds.
	Entries int
	Videos  int
	// Video reads the name of a video file: the title it is of, lower
	// case, "" when the name gives none, and whether it is an episode.
	Video func(name string) (title string, episode bool)
	// SeasonFolder tells a folder that holds a season of a series.
	SeasonFolder func(name string) bool
}

// FolderSurvey is what the walk of a place found in one of its folders:
// the place itself or a folder at most two levels under it.
type FolderSurvey struct {
	Path  string
	Name  string
	Place ServerPlace
	// Depth is 0 for the place itself.
	Depth int
	// Videos counts the video files under the folder, its sub-folders
	// included, and Episodes those of them that are episodes.
	Videos   int
	Episodes int
	// Titles counts the distinct titles the videos are of: each folder
	// directly under it (a season folder stands for the folder itself) and
	// each title its own video files name.
	Titles int
	// AtLeast tells a walk stopped at one of its limits: the counts are
	// lower bounds.
	AtLeast bool
}

// SuggestionReason is why a folder is proposed as a root folder.
type SuggestionReason string

// The reasons a folder is proposed.
const (
	SuggestedMountPoint    SuggestionReason = "mount_point"
	SuggestedLibraryName   SuggestionReason = "library_name"
	SuggestedSeveralTitles SuggestionReason = "several_titles"
	SuggestedEpisodes      SuggestionReason = "episodes"
	SuggestedFilms         SuggestionReason = "films"
)

// RootFolderSuggestion is a folder of the server proposed as a root folder.
type RootFolderSuggestion struct {
	FolderSurvey
	// Kind is the kind of media the folder suits, "" when its content is
	// mixed and its name says nothing.
	Kind    MediaKind
	Reasons []SuggestionReason
}

// FolderSkipReason is why a folder that looks like a library is not proposed.
type FolderSkipReason string

// The reasons a folder is left out.
const (
	SkippedDownloadFolder FolderSkipReason = "download_folder"
	SkippedRootFolder     FolderSkipReason = "root_folder"
)

// SkippedFolder is a folder left out of the suggestions on purpose.
type SkippedFolder struct {
	Path   string
	Reason FolderSkipReason
}

// The bounds of the suggestions.
const (
	MaxRootFolderSuggestions = 12
	maxSkippedFolders        = 20
	// severalTitles is how many titles make a folder a library by its
	// content alone, with at least telling videos.
	severalTitles = 3
	// telling is how many videos it takes for the content of a folder to
	// say its kind; under it, the name says it.
	telling = 10
)

// Words of folder names, accents folded, lower case.
var (
	movieWords    = []string{"film", "films", "movie", "movies", "cinema"}
	seriesWords   = []string{"serie", "series", "tv", "show", "shows", "tvshows", "anime", "animes"}
	downloadNames = []string{
		"download", "downloads", "telechargement", "telechargements", "torrent", "torrents", "usenet",
		"nzb", "complete", "completed", "incomplete", "qbittorrent", "transmission", "deluge", "rtorrent",
		"sabnzbd", "nzbget",
	}
	folding = strings.NewReplacer("é", "e", "è", "e", "ê", "e", "ë", "e", "à", "a", "â", "a", "î", "i", "ï", "i",
		"ô", "o", "ö", "o", "ù", "u", "û", "u", "ü", "u", "ç", "c")
)

// words splits a folder name into its lower case words, accents folded.
func words(name string) []string {
	return strings.FieldsFunc(folding.Replace(strings.ToLower(name)), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
}

// libraryKind tells the kind of media a folder name is the library of,
// when it names one kind and one only ("Films", "Séries TV", not "Films et
// séries").
func libraryKind(name string) (MediaKind, bool) {
	var movie, series bool
	for _, word := range words(name) {
		movie = movie || slices.Contains(movieWords, word)
		series = series || slices.Contains(seriesWords, word)
	}
	switch {
	case movie && !series:
		return MediaKindMovie, true
	case series && !movie:
		return MediaKindSeries, true
	}

	return "", false
}

// isDownloadName tells a folder named as the place downloads land in.
func isDownloadName(name string) bool {
	return slices.Contains(downloadNames, strings.Join(words(name), " "))
}

// Within tells whether path is strictly under folder.
func Within(path, folder string) bool {
	rel, err := filepath.Rel(folder, path)

	return err == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

// FolderOrder is the order folders are listed in: by name, case ignored.
func FolderOrder(a, b string) int {
	return cmp.Or(cmp.Compare(strings.ToLower(a), strings.ToLower(b)), cmp.Compare(a, b))
}

func samePath(a, b string) bool {
	return filepath.Clean(a) == filepath.Clean(b)
}

// SuggestRootFolders chooses, among the folders surveyed, the ones to
// propose as root folders, best first, and says which ones it left out on
// purpose. declared are the paths of the root folders, downloads the local
// paths downloads land in (ADR 0041).
func SuggestRootFolders(surveys []FolderSurvey, declared, downloads []string) ([]RootFolderSuggestion, []SkippedFolder) {
	surveys = slices.Clone(surveys)
	// Parents first, so that what is under a left-out folder goes with it.
	slices.SortFunc(surveys, func(a, b FolderSurvey) int {
		return cmp.Or(cmp.Compare(strings.Count(filepath.ToSlash(a.Path), "/"), strings.Count(filepath.ToSlash(b.Path), "/")),
			cmp.Compare(a.Path, b.Path))
	})

	var skipped []SkippedFolder
	var leftOut []string
	candidates := []RootFolderSuggestion{}
	for _, survey := range surveys {
		if reason, out := excluded(survey, declared, downloads, leftOut); out {
			if reason != "" {
				skipped = append(skipped, SkippedFolder{Path: survey.Path, Reason: reason})
			}
			if reason == SkippedDownloadFolder {
				leftOut = append(leftOut, survey.Path)
			}

			continue
		}
		if suggestion, ok := suggest(survey); ok {
			candidates = append(candidates, suggestion)
		}
	}

	kept := nested(candidates)
	slices.SortStableFunc(kept, func(a, b RootFolderSuggestion) int {
		aNamed, bNamed := slices.Contains(a.Reasons, SuggestedLibraryName), slices.Contains(b.Reasons, SuggestedLibraryName)
		if aNamed != bNamed {
			if aNamed {
				return -1
			}

			return 1
		}

		return cmp.Or(cmp.Compare(b.Videos, a.Videos), cmp.Compare(a.Path, b.Path))
	})
	if len(kept) > MaxRootFolderSuggestions {
		kept = kept[:MaxRootFolderSuggestions]
	}
	if len(skipped) > maxSkippedFolders {
		skipped = skipped[:maxSkippedFolders]
	}
	if skipped == nil {
		skipped = []SkippedFolder{}
	}

	return kept, skipped
}

// excluded tells whether a folder is out of the suggestions and, when the
// person should know it, why. leftOut are the download folders already
// left out.
func excluded(survey FolderSurvey, declared, downloads, leftOut []string) (FolderSkipReason, bool) {
	for _, folder := range leftOut {
		if Within(survey.Path, folder) {
			return "", true
		}
	}
	for _, folder := range declared {
		switch {
		case samePath(survey.Path, folder):
			return SkippedRootFolder, true
		case Within(survey.Path, folder), Within(folder, survey.Path):
			return "", true
		}
	}
	for _, folder := range downloads {
		switch {
		case samePath(survey.Path, folder), Within(survey.Path, folder):
			return SkippedDownloadFolder, true
		case Within(folder, survey.Path):
			// A library does not hold the downloads.
			return "", true
		}
	}
	if isDownloadName(survey.Name) {
		return SkippedDownloadFolder, true
	}

	return "", false
}

// suggest tells whether a folder looks like a library, and of which kind.
func suggest(survey FolderSurvey) (RootFolderSuggestion, bool) {
	kind, named := libraryKind(survey.Name)
	// A home, the top of a drive (the system is on one) or of the common
	// folders is a library by its name only: what they hold is anything.
	// A few clips are not a library: it takes videos of several titles.
	byContent := survey.Titles >= severalTitles && survey.Videos >= telling &&
		(survey.Depth == 1 || survey.Depth == 0 && survey.Place.Kind == PlaceMount)
	if !named && !byContent {
		return RootFolderSuggestion{}, false
	}

	suggestion := RootFolderSuggestion{FolderSurvey: survey, Kind: kind, Reasons: []SuggestionReason{}}
	if survey.Depth == 0 && survey.Place.Kind == PlaceMount {
		suggestion.Reasons = append(suggestion.Reasons, SuggestedMountPoint)
	}
	if named {
		suggestion.Reasons = append(suggestion.Reasons, SuggestedLibraryName)
	}
	if byContent {
		suggestion.Reasons = append(suggestion.Reasons, SuggestedSeveralTitles)
	}
	if survey.Videos >= telling {
		share := float64(survey.Episodes) / float64(survey.Videos)
		switch {
		case share > 0.6:
			suggestion.Kind = MediaKindSeries
			suggestion.Reasons = append(suggestion.Reasons, SuggestedEpisodes)
		case share < 0.2:
			suggestion.Kind = MediaKindMovie
			suggestion.Reasons = append(suggestion.Reasons, SuggestedFilms)
		default:
			suggestion.Kind = ""
		}
	}

	return suggestion, true
}

// nested keeps, of folders inside one another, the one to propose: a
// folder proposed for its content alone gives way to a library found
// inside it (/media to /media/Films), then a library holds the folders
// under it (/media/Series holds /media/Series/Anime).
func nested(candidates []RootFolderSuggestion) []RootFolderSuggestion {
	var outer []RootFolderSuggestion
	for _, candidate := range candidates {
		named := slices.Contains(candidate.Reasons, SuggestedLibraryName)
		holdsOne := slices.ContainsFunc(candidates, func(other RootFolderSuggestion) bool {
			return Within(other.Path, candidate.Path)
		})
		if named || !holdsOne {
			outer = append(outer, candidate)
		}
	}

	kept := []RootFolderSuggestion{}
	for _, candidate := range outer {
		if !slices.ContainsFunc(outer, func(other RootFolderSuggestion) bool { return Within(candidate.Path, other.Path) }) {
			kept = append(kept, candidate)
		}
	}

	return kept
}
