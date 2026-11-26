package fileops

import (
	"bufio"
	"cmp"
	"context"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/Tsuky44/sorraa/internal/core"
)

// ServerFolders reads the folders of the server, for the folder browser and
// the root folder suggestions (ADR 0041). It never writes.
type ServerFolders struct {
	places func() ([]core.ServerPlace, error)
}

// NewServerFolders returns the folders of the server, starting from the
// places the operating system has.
func NewServerFolders() *ServerFolders {
	return &ServerFolders{places: systemPlaces}
}

// WithPlaces makes the folders start from these places, not from the
// system's.
func (s *ServerFolders) WithPlaces(places ...core.ServerPlace) *ServerFolders {
	s.places = func() ([]core.ServerPlace, error) { return places, nil }

	return s
}

// Places returns the places to start browsing from, the top first, then by
// path.
func (s *ServerFolders) Places() ([]core.ServerPlace, error) {
	places, err := s.places()
	if err != nil {
		return nil, fmt.Errorf("places of the server: %w", err)
	}

	return places, nil
}

// Subfolders returns the names of the folders in the folder at path, by
// name, a symbolic link to a folder included, the folders whose name starts
// with a dot and those of the system or of a NAS ($Recycle.Bin, @eaDir…)
// left out. It returns an error wrapping fs.ErrNotExist when path is not a
// folder.
func (s *ServerFolders) Subfolders(path string) ([]string, error) {
	info, err := os.Stat(path)
	if err == nil && !info.IsDir() {
		err = fs.ErrNotExist
	}
	if err != nil {
		return nil, fmt.Errorf("read folder %s: %w", path, err)
	}
	entries, err := os.ReadDir(path)
	if err != nil {
		return nil, fmt.Errorf("read folder %s: %w", path, err)
	}

	names := []string{}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".") || core.IsIgnoredDir(entry.Name()) {
			continue
		}
		folder := entry.IsDir()
		if !folder && entry.Type()&fs.ModeSymlink != 0 {
			target, err := os.Stat(filepath.Join(path, entry.Name()))
			folder = err == nil && target.IsDir()
		}
		if folder {
			names = append(names, entry.Name())
		}
	}
	slices.SortFunc(names, core.FolderOrder)

	return names, nil
}

// Free returns the bytes available on the volume path is on.
func (s *ServerFolders) Free(path string) (int64, error) {
	free, err := freeBytes(path)
	if err != nil {
		return 0, fmt.Errorf("free space at %s: %w", path, err)
	}

	return free, nil
}

// skippedBySurvey lists the folders of systems and programs a survey does
// not walk into, lower case.
var skippedBySurvey = []string{"windows", "program files", "program files (x86)", "programdata", "appdata", "node_modules"}

// surveyed is what the walk keeps of a folder at most two levels under the
// place.
type surveyed struct {
	survey core.FolderSurvey
	titles map[string]struct{}
}

// maxTitles bounds the distinct titles kept for one folder.
const maxTitles = 100_000

// Survey walks a place, at most rules.Depth levels of folders deep and up
// to its limits of entries and videos, and returns what it found in the
// place and in each folder at most two levels under it, by path. The
// folders in skip (other places) are not walked into, nor the hidden ones,
// the trash, the system's. A walk cut short by ctx, or by a limit, returns
// what it saw, marked as lower bounds.
func (s *ServerFolders) Survey(ctx context.Context, place core.ServerPlace, skip []string, rules core.SurveyRules) ([]core.FolderSurvey, error) {
	root := place.Path
	if info, err := os.Stat(root); err != nil {
		return nil, fmt.Errorf("survey %s: %w", root, err)
	} else if !info.IsDir() {
		return nil, fmt.Errorf("survey %s: %w", root, fs.ErrInvalid)
	}

	folders := map[string]*surveyed{"": {
		survey: core.FolderSurvey{Path: root, Name: filepath.Base(root), Place: place},
		titles: map[string]struct{}{},
	}}
	seasons := map[string]bool{}
	season := func(name string) bool {
		is, known := seasons[name]
		if !known {
			is = rules.SeasonFolder(name)
			seasons[name] = is
		}

		return is
	}

	var entries, videos int
	atLeast := false
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			if path == root {
				return err
			}
			// A folder that cannot be read hides its files, not the others.
			return nil
		}
		if path == root {
			return nil
		}
		entries++
		if entries > rules.Entries || entries%512 == 0 && ctx.Err() != nil {
			atLeast = true

			return filepath.SkipAll
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return nil //nolint:nilerr // a path that cannot be made relative is not one of the root
		}
		parts := strings.Split(filepath.ToSlash(relative), "/")

		if entry.IsDir() {
			name := entry.Name()
			if strings.HasPrefix(name, ".") || name == TrashFolder || core.IsIgnoredDir(name) ||
				slices.Contains(skippedBySurvey, strings.ToLower(name)) || slices.Contains(skip, path) || len(parts) > rules.Depth {
				return filepath.SkipDir
			}
			if len(parts) <= 2 {
				folders[strings.Join(parts, "/")] = &surveyed{
					survey: core.FolderSurvey{Path: path, Name: name, Place: place, Depth: len(parts)},
					titles: map[string]struct{}{},
				}
			}

			return nil
		}
		if strings.HasPrefix(entry.Name(), ".") || !core.IsVideoFile(entry.Name()) {
			return nil
		}
		if info, err := entry.Info(); err != nil || core.IsSampleFile(relative, info.Size()) {
			return nil //nolint:nilerr // an entry whose metadata cannot be read is skipped
		}
		videos++
		if videos > rules.Videos {
			atLeast = true

			return filepath.SkipAll
		}
		credit(folders, parts, rules, season)

		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("survey %s: %w", root, err)
	}
	if ctx.Err() != nil {
		atLeast = true
	}

	surveys := make([]core.FolderSurvey, 0, len(folders))
	for _, folder := range folders {
		folder.survey.Titles = len(folder.titles)
		folder.survey.AtLeast = atLeast
		surveys = append(surveys, folder.survey)
	}
	slices.SortFunc(surveys, func(a, b core.FolderSurvey) int { return cmp.Compare(a.Path, b.Path) })

	return surveys, nil
}

// credit counts a video, at the path parts under the place, in the place
// and in each folder at most two levels under it that holds it.
func credit(folders map[string]*surveyed, parts []string, rules core.SurveyRules, season func(string) bool) {
	file, dirs := parts[len(parts)-1], parts[:len(parts)-1]
	title, episode := rules.Video(file)
	inSeason := make([]bool, len(dirs))
	for i, dir := range dirs {
		inSeason[i] = season(dir)
		episode = episode || inSeason[i]
	}

	for depth := 0; depth <= 2 && depth <= len(dirs); depth++ {
		folder, ok := folders[strings.Join(dirs[:depth], "/")]
		if !ok {
			continue
		}
		folder.survey.Videos++
		if episode {
			folder.survey.Episodes++
		}
		// The title a video is of, seen from this folder: the folder under
		// it the video is in, or the title its name gives when it is right
		// here or in a season folder.
		var key string
		switch {
		case depth < len(dirs) && !inSeason[depth]:
			key = "folder:" + dirs[depth]
		case title != "":
			key = "title:" + title
		case depth == len(dirs):
			key = "file:" + file
		default:
			key = "self"
		}
		if len(folder.titles) < maxTitles {
			folder.titles[key] = struct{}{}
		}
	}
}

// systemMounts are the mount points of the system itself, by prefix.
var systemMounts = []string{"/proc", "/sys", "/dev", "/run", "/boot", "/etc", "/usr", "/var", "/tmp", "/snap", "/lib", "/bin", "/sbin"}

// pseudoTypes are the types of file systems that hold no files of a person.
var pseudoTypes = []string{
	"proc", "sysfs", "devpts", "devtmpfs", "tmpfs", "ramfs", "cgroup", "cgroup2", "mqueue", "securityfs", "debugfs",
	"tracefs", "pstore", "bpf", "autofs", "hugetlbfs", "configfs", "fusectl", "binfmt_misc", "nsfs", "efivarfs",
	"rpc_pipefs", "squashfs", "overlay", "nfsd",
}

// parseMountInfo returns the mount points a mountinfo table (the format of
// /proc/self/mountinfo) lists that may hold files of a person: neither the
// top of the tree, nor a mount of the system, nor a pseudo file system.
func parseMountInfo(r io.Reader) ([]string, error) {
	var points []string
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		separator := slices.Index(fields, "-")
		if len(fields) < 5 || separator < 5 || separator+1 >= len(fields) {
			continue
		}
		point, kind := unescapeMount(fields[4]), fields[separator+1]
		if point == "/" || slices.Contains(pseudoTypes, kind) || slices.ContainsFunc(systemMounts, func(system string) bool {
			return point == system || strings.HasPrefix(point, system+"/")
		}) {
			continue
		}
		if !slices.Contains(points, point) {
			points = append(points, point)
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read mount table: %w", err)
	}

	return points, nil
}

// unescapeMount undoes the octal escapes of a mountinfo field (\040 for a
// space).
func unescapeMount(field string) string {
	var out strings.Builder
	for i := 0; i < len(field); i++ {
		if field[i] == '\\' && i+4 <= len(field) {
			if code, err := strconv.ParseUint(field[i+1:i+4], 8, 8); err == nil {
				out.WriteByte(byte(code))
				i += 3

				continue
			}
		}
		out.WriteByte(field[i])
	}

	return out.String()
}

// isFolder tells whether path is an existing folder.
func isFolder(path string) bool {
	info, err := os.Stat(path)

	return err == nil && info.IsDir()
}

// gatherPlaces lists places once each, the first kind given to a path
// winning, the top first and then by path. The ones that are not folders
// are left out.
func gatherPlaces(candidates []core.ServerPlace) []core.ServerPlace {
	places := []core.ServerPlace{}
	for _, candidate := range candidates {
		if candidate.Path == "" || slices.ContainsFunc(places, func(place core.ServerPlace) bool { return place.Path == candidate.Path }) {
			continue
		}
		if isFolder(candidate.Path) {
			places = append(places, candidate)
		}
	}
	slices.SortStableFunc(places, func(a, b core.ServerPlace) int {
		if (a.Kind == core.PlaceRoot) != (b.Kind == core.PlaceRoot) {
			if a.Kind == core.PlaceRoot {
				return -1
			}

			return 1
		}

		return cmp.Compare(a.Path, b.Path)
	})

	return places
}

// home returns the home folder of the process as a place, or none.
func home() []core.ServerPlace {
	dir, err := os.UserHomeDir()
	if err != nil || dir == "" {
		return nil
	}

	return []core.ServerPlace{{Path: dir, Kind: core.PlaceHome}}
}
