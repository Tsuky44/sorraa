package app

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/Tsuky44/sorraa/internal/core"
)

// FolderBrowser is the port to the folders of the server, as the folder
// browser reads them (ADR 0041).
type FolderBrowser interface {
	Places() ([]core.ServerPlace, error)
	// Subfolders returns the names of the folders in path, in
	// core.FolderOrder, or an error wrapping fs.ErrNotExist when path is
	// not a folder.
	Subfolders(path string) ([]string, error)
	Free(path string) (int64, error)
}

// FolderSurveyor is the port to the walk of a place of the server.
type FolderSurveyor interface {
	Survey(ctx context.Context, place core.ServerPlace, skip []string, rules core.SurveyRules) ([]core.FolderSurvey, error)
}

// BrowsedFolders is the port to the root folders the browser and the
// suggestions mark.
type BrowsedFolders interface {
	RootFolders(ctx context.Context) ([]core.RootFolder, error)
}

// DownloadMappings is the port to the path mappings, which say where
// downloads land.
type DownloadMappings interface {
	PathMappings(ctx context.Context) ([]core.PathMapping, error)
}

// ServerDisk is the file system of the server, browsed and surveyed.
type ServerDisk interface {
	FolderBrowser
	FolderSurveyor
}

// The bounds of the browser and of the suggestions (ADR 0041).
const (
	defaultServerFolderPage = 200
	maxServerFolderPage     = 500
	suggestionBudget        = 5 * time.Second
)

// suggestionWalk is how far a survey of a place goes.
var suggestionWalk = core.SurveyRules{Depth: 5, Entries: 100_000, Videos: 10_000}

// ServerFolders is the use cases around the folders of the server: browsing
// them to pick a root folder in, and proposing the ones that look like a
// library (EF-04, ADR 0041).
type ServerFolders struct {
	folders  BrowsedFolders
	mappings DownloadMappings
	disk     ServerDisk
	budget   time.Duration
}

// NewServerFolders wires the server folder use cases to their ports.
func NewServerFolders(folders BrowsedFolders, mappings DownloadMappings, disk ServerDisk) *ServerFolders {
	return &ServerFolders{folders: folders, mappings: mappings, disk: disk, budget: suggestionBudget}
}

// ServerFolder is a folder of the server, as the browser lists it.
type ServerFolder struct {
	Name string
	Path string
	// Place is set for a place to start from.
	Place core.PlaceKind
	// RootFolderID is the root folder the folder is, or 0.
	RootFolderID int64
}

// ServerFolderPage is one page of the folders of a folder of the server,
// or the places to start from when Path is "".
type ServerFolderPage struct {
	Path string
	// Parent is the folder above Path, "" at the top.
	Parent string
	// Free is the room on the volume of Path, when FreeKnown.
	Free      int64
	FreeKnown bool
	Total     int
	Items     []ServerFolder
	// Next is the name the next page starts after, "" on the last page.
	Next string
}

// Browse lists the folders in path, after the name after, at most limit of
// them; the places to start from when path is empty.
func (s *ServerFolders) Browse(ctx context.Context, path, after string, limit int) (ServerFolderPage, error) {
	switch {
	case limit < 0:
		return ServerFolderPage{}, fmt.Errorf("%w: limit must be at least 1", core.ErrInvalid)
	case limit == 0:
		limit = defaultServerFolderPage
	case limit > maxServerFolderPage:
		limit = maxServerFolderPage
	}
	declared, err := s.declared(ctx)
	if err != nil {
		return ServerFolderPage{}, err
	}

	if strings.TrimSpace(path) == "" {
		return s.places(declared)
	}
	folder, err := core.BrowsablePath(path)
	if err != nil {
		return ServerFolderPage{}, fmt.Errorf("browse: %w", err)
	}
	names, err := s.disk.Subfolders(folder)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return ServerFolderPage{}, fmt.Errorf("browse: %w: %s", core.ErrFolderNotFound, folder)
	case errors.Is(err, fs.ErrPermission):
		return ServerFolderPage{}, fmt.Errorf("browse: %w: %s cannot be read", core.ErrFolderNotBrowsable, folder)
	case err != nil:
		return ServerFolderPage{}, fmt.Errorf("browse %s: %w", folder, err)
	}

	items := make([]ServerFolder, 0, len(names))
	for _, name := range names {
		child := filepath.Join(folder, name)
		if _, err := core.BrowsablePath(child); err != nil {
			continue
		}
		items = append(items, ServerFolder{Name: name, Path: child, RootFolderID: declared[child]})
	}
	page := ServerFolderPage{Path: folder, Total: len(items)}
	if parent := filepath.Dir(folder); parent != folder {
		page.Parent = parent
	}
	if free, err := s.disk.Free(folder); err == nil {
		page.Free, page.FreeKnown = free, true
	}

	start := 0
	if after != "" {
		start = len(items)
		if index := slices.IndexFunc(items, func(item ServerFolder) bool { return core.FolderOrder(item.Name, after) > 0 }); index >= 0 {
			start = index
		}
	}
	end := min(start+limit, len(items))
	page.Items = items[start:end]
	if end < len(items) {
		page.Next = items[end-1].Name
	}

	return page, nil
}

// places is the page of the places to start browsing from.
func (s *ServerFolders) places(declared map[string]int64) (ServerFolderPage, error) {
	places, err := s.disk.Places()
	if err != nil {
		return ServerFolderPage{}, fmt.Errorf("browse: %w", err)
	}
	if len(places) > maxServerFolderPage {
		places = places[:maxServerFolderPage]
	}

	page := ServerFolderPage{Total: len(places), Items: make([]ServerFolder, 0, len(places))}
	for _, place := range places {
		page.Items = append(page.Items, ServerFolder{
			Name: place.Path, Path: place.Path, Place: place.Kind, RootFolderID: declared[filepath.Clean(place.Path)],
		})
	}

	return page, nil
}

// declared returns the root folders by path.
func (s *ServerFolders) declared(ctx context.Context) (map[string]int64, error) {
	folders, err := s.folders.RootFolders(ctx)
	if err != nil {
		return nil, fmt.Errorf("root folders: %w", err)
	}
	byPath := make(map[string]int64, len(folders))
	for _, folder := range folders {
		byPath[filepath.Clean(folder.Path)] = folder.ID
	}

	return byPath, nil
}

// RootFolderSuggestion is a folder proposed as a root folder, with the
// room free on its volume when FreeKnown.
type RootFolderSuggestion struct {
	core.RootFolderSuggestion
	Free      int64
	FreeKnown bool
}

// RootFolderSuggestions is the folders proposed as root folders, best
// first, and the ones left out on purpose.
type RootFolderSuggestions struct {
	Items   []RootFolderSuggestion
	Skipped []core.SkippedFolder
}

// Suggest walks the places of the server, within the bounds of ADR 0041,
// and proposes the folders that look like a library and are not root
// folders yet. A place that cannot be walked is left out.
func (s *ServerFolders) Suggest(ctx context.Context) (RootFolderSuggestions, error) {
	places, err := s.disk.Places()
	if err != nil {
		return RootFolderSuggestions{}, fmt.Errorf("suggest root folders: %w", err)
	}
	folders, err := s.folders.RootFolders(ctx)
	if err != nil {
		return RootFolderSuggestions{}, fmt.Errorf("suggest root folders: %w", err)
	}
	mappings, err := s.mappings.PathMappings(ctx)
	if err != nil {
		return RootFolderSuggestions{}, fmt.Errorf("suggest root folders: %w", err)
	}
	declared := make([]string, 0, len(folders))
	for _, folder := range folders {
		declared = append(declared, folder.Path)
	}
	var downloads []string
	for _, mapping := range mappings {
		// The local path of a mapping to a remote share is on the share.
		if mapping.RemoteShareID == 0 && filepath.IsAbs(mapping.Local) {
			downloads = append(downloads, filepath.Clean(mapping.Local))
		}
	}

	surveys := s.survey(ctx, places)
	chosen, skipped := core.SuggestRootFolders(surveys, declared, downloads)
	suggestions := RootFolderSuggestions{Items: make([]RootFolderSuggestion, 0, len(chosen)), Skipped: skipped}
	for _, suggestion := range chosen {
		item := RootFolderSuggestion{RootFolderSuggestion: suggestion}
		if free, err := s.disk.Free(suggestion.Path); err == nil {
			item.Free, item.FreeKnown = free, true
		}
		suggestions.Items = append(suggestions.Items, item)
	}

	return suggestions, nil
}

// survey walks the places at once, within the time budget, each place
// stopping at the places inside it, and returns what they hold.
func (s *ServerFolders) survey(ctx context.Context, places []core.ServerPlace) []core.FolderSurvey {
	ctx, cancel := context.WithTimeout(ctx, s.budget)
	defer cancel()

	var walkable []core.ServerPlace
	for _, place := range places {
		// The top of the tree holds the system: its places are walked instead.
		if place.Kind != core.PlaceRoot {
			walkable = append(walkable, place)
		}
	}
	rules := suggestionWalk
	rules.Video = readVideoName
	rules.SeasonFolder = isSeasonFolder

	found := make([][]core.FolderSurvey, len(walkable))
	var wg sync.WaitGroup
	for i, place := range walkable {
		var skip []string
		for _, other := range walkable {
			if core.Within(other.Path, place.Path) {
				skip = append(skip, other.Path)
			}
		}
		wg.Go(func() {
			surveys, err := s.disk.Survey(ctx, place, skip, rules)
			if err == nil {
				found[i] = surveys
			}
		})
	}
	wg.Wait()

	return slices.Concat(found...)
}

// readVideoName reads the title a video file is of, lower case and
// separators made spaces, and whether it is an episode.
func readVideoName(name string) (string, bool) {
	info := ReadReleaseName(name)
	episode := len(info.Episodes) > 0 || len(info.Absolute) > 0
	title := strings.Join(strings.FieldsFunc(strings.ToLower(info.Title), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	}), " ")

	return title, episode
}

// isSeasonFolder tells a folder that holds a season of a series.
func isSeasonFolder(name string) bool {
	_, ok := core.FolderSeason(ReadReleaseName(name))

	return ok
}
