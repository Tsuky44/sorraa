package core

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
)

// PathMapping translates the paths of a download client into what sorraa
// sees of the same files (EF-24): a client in a container, or on another
// machine, does not name its folders as sorraa does.
type PathMapping struct {
	ID               int64
	DownloadClientID int64
	// Remote is a folder as the client names it; Local the same folder as
	// sorraa sees it.
	Remote string
	Local  string
	// RemoteShareID, when not 0, says the local folder is on that remote
	// share, opened when an import needs it (ADR 0019).
	RemoteShareID int64
}

// NewPathMapping validates a mapping. It returns an error wrapping
// ErrInvalid.
func NewPathMapping(clientID int64, remote, local string) (PathMapping, error) {
	if clientID <= 0 {
		return PathMapping{}, fmt.Errorf("%w: a path mapping belongs to a download client", ErrInvalid)
	}
	remote, local = trimFolder(remote), trimFolder(local)
	if !absolutePath(remote) || !absolutePath(local) {
		return PathMapping{}, fmt.Errorf("%w: a path mapping needs two absolute paths, like /downloads or D:\\Downloads", ErrInvalid)
	}

	return PathMapping{DownloadClientID: clientID, Remote: remote, Local: local}, nil
}

// trimFolder removes the spaces around a folder and the separator at its
// end, unless the folder is a root.
func trimFolder(folder string) string {
	folder = strings.TrimSpace(folder)
	trimmed := strings.TrimRight(folder, `/\`)
	if trimmed == "" || strings.HasSuffix(trimmed, ":") {
		// "/" and "C:\" are roots: the separator is the path.
		return folder
	}

	return trimmed
}

// absolutePath tells a path that starts at a root, on Unix or on Windows.
func absolutePath(path string) bool {
	return strings.HasPrefix(path, "/") || strings.HasPrefix(path, `\\`) || windowsPath(path)
}

// windowsPath tells a path that starts with a drive letter.
func windowsPath(path string) bool {
	return len(path) >= 3 && path[1] == ':' && (path[2] == '\\' || path[2] == '/') &&
		(path[0] >= 'a' && path[0] <= 'z' || path[0] >= 'A' && path[0] <= 'Z')
}

// MapPath returns what sorraa sees of a path a download client gave: the
// mapping of that client whose remote folder holds the path, the deepest
// one when several do, has its local folder put in its place. Without one,
// the path is returned as it is.
func MapPath(mappings []PathMapping, clientID int64, remote string) string {
	local, _ := ResolvePath(mappings, clientID, remote)

	return local
}

// ResolvePath is MapPath that also says which remote share the path is on:
// 0 for a path of the disk sorraa runs on.
func ResolvePath(mappings []PathMapping, clientID int64, remote string) (string, int64) {
	var (
		best PathMapping
		rest string
	)
	for _, mapping := range mappings {
		if mapping.DownloadClientID != clientID || len(mapping.Remote) < len(best.Remote) {
			continue
		}
		if under, held := pathUnder(mapping.Remote, remote); held {
			best, rest = mapping, under
		}
	}
	if best.Remote == "" {
		return remote, 0
	}

	separator := "/"
	if strings.Contains(best.Local, `\`) {
		separator = `\`
	}
	local := strings.TrimRight(best.Local, `/\`)
	if rest == "" {
		return cmp.Or(local, best.Local), best.RemoteShareID
	}

	return local + separator + strings.Join(strings.FieldsFunc(rest, isSeparator), separator), best.RemoteShareID
}

func isSeparator(r rune) bool { return r == '/' || r == '\\' }

// pathUnder tells whether path is folder or something in it, and returns
// what follows folder. Paths of Windows are compared whatever their case.
func pathUnder(folder, path string) (string, bool) {
	normalise := func(text string) string { return strings.ReplaceAll(text, `\`, "/") }
	base, full := strings.TrimRight(normalise(folder), "/"), normalise(path)
	if windowsPath(folder) {
		if len(full) < len(base) || !strings.EqualFold(full[:len(base)], base) {
			return "", false
		}
	} else if !strings.HasPrefix(full, base) {
		return "", false
	}

	rest := full[len(base):]
	if rest != "" && !strings.HasPrefix(rest, "/") {
		// "/downloads-old" is not in "/downloads".
		return "", false
	}

	return strings.Trim(rest, "/"), true
}

// videoExtensions lists what is taken for a video file.
var videoExtensions = []string{
	".mkv", ".mp4", ".m4v", ".avi", ".mov", ".wmv", ".ts", ".m2ts", ".mpg", ".mpeg", ".webm", ".flv", ".ogm", ".divx",
}

// sampleMaxSize is the size under which a file named a sample is one.
const sampleMaxSize = 300 << 20

// extraFolders lists the folders releases keep what is not the film in.
var extraFolders = []string{
	"extras", "extra", "featurettes", "bonus", "behind the scenes", "deleted scenes", "trailers", "interviews", "shorts",
}

// IsVideoFile tells a video file by its extension.
func IsVideoFile(path string) bool {
	return slices.Contains(videoExtensions, strings.ToLower(extensionOf(path)))
}

// extensionOf returns the extension of a path, with its dot.
func extensionOf(path string) string {
	base := path[strings.LastIndexAny(path, `/\`)+1:]
	if dot := strings.LastIndexByte(base, '.'); dot > 0 {
		return base[dot:]
	}

	return ""
}

// DownloadedFile is a file found in a download.
type DownloadedFile struct {
	// Path is the path of the file in its download, with slashes; the
	// name of the file when the download is that one file.
	Path string
	// Source is where the file is, as sorraa sees it.
	Source string
	Size   int64
	// RemoteShareID is the remote share the file is on; 0 for the disk of
	// sorraa.
	RemoteShareID int64
}

// CandidateFile is a file of a download that may go into the library.
type CandidateFile struct {
	// Path is the path of the file in its download, with slashes; Source
	// where the file is, as sorraa sees it.
	Path   string
	Source string
	Size   int64
	// RemoteShareID is the remote share the file is on; 0 for the disk of
	// sorraa.
	RemoteShareID int64
	// Info is what the name of the file says.
	Info ReleaseInfo
}

// FileMatch is a file of a download and the units of the media it holds:
// a film, an episode, or several episodes.
type FileMatch struct {
	File  CandidateFile
	Units []Unit
}

// SkipReason says why a file of a download is not imported.
type SkipReason string

// The reasons a file is left out of an import.
const (
	// SkipNotVideo: not a video file.
	SkipNotVideo SkipReason = "not_video"
	// SkipSample: a sample of the release.
	SkipSample SkipReason = "sample"
	// SkipExtra: a video beside the film: bonus, trailer, making-of.
	SkipExtra SkipReason = "extra"
	// SkipNoUnit: a video that is no film or episode the media has.
	SkipNoUnit SkipReason = "no_unit"
)

// SkippedFile is a file of a download that is not imported, and why.
type SkippedFile struct {
	Path   string
	Reason SkipReason
}

// MatchFiles says which files of a download are which units of a media.
// unitID is the unit the release was grabbed for, 0 for the whole media;
// release is what the name of the release says.
//
// A film is the largest video of the download. An episode is told by the
// name of its file; a download that is a single video whose name says
// nothing is what the release says it is or, failing that, the episode it
// was grabbed for.
func MatchFiles(media Media, unitID int64, release ReleaseInfo, files []CandidateFile) ([]FileMatch, []SkippedFile) {
	var (
		videos  []CandidateFile
		skipped []SkippedFile
	)
	for _, file := range files {
		switch {
		case !IsVideoFile(file.Path):
			skipped = append(skipped, SkippedFile{Path: file.Path, Reason: SkipNotVideo})
		case isSample(file):
			skipped = append(skipped, SkippedFile{Path: file.Path, Reason: SkipSample})
		default:
			videos = append(videos, file)
		}
	}

	if media.Kind == MediaKindMovie {
		return matchFilm(media, videos, skipped, files)
	}

	var matches []FileMatch
	for _, video := range videos {
		info := video.Info
		if len(info.Seasons) == 0 && len(videos) == 1 {
			info = release
		}
		units := episodesOf(media, info)
		if len(units) == 0 && len(videos) == 1 {
			if unit, found := unitByID(media, unitID); found && unit.Kind == UnitKindEpisode {
				units = []Unit{unit}
			}
		}
		if len(units) == 0 {
			skipped = append(skipped, SkippedFile{Path: video.Path, Reason: SkipNoUnit})

			continue
		}
		matches = append(matches, FileMatch{File: video, Units: units})
	}

	return matches, inOrder(skipped, files)
}

func matchFilm(media Media, videos []CandidateFile, skipped []SkippedFile, files []CandidateFile) ([]FileMatch, []SkippedFile) {
	var film *Unit
	for i := range media.Units {
		if media.Units[i].Kind == UnitKindMovie {
			film = &media.Units[i]
		}
	}

	// A video named as an episode is no film, whatever its size.
	isEpisode := func(video CandidateFile) bool {
		return len(video.Info.Seasons) > 0 && len(video.Info.Episodes) > 0
	}

	var main *CandidateFile
	for i := range videos {
		if !inExtraFolder(videos[i].Path) && !isEpisode(videos[i]) && (main == nil || videos[i].Size > main.Size) {
			main = &videos[i]
		}
	}
	var matches []FileMatch
	for _, video := range videos {
		switch {
		case isEpisode(video):
			skipped = append(skipped, SkippedFile{Path: video.Path, Reason: SkipNoUnit})
		case main != nil && film != nil && video.Path == main.Path:
			matches = append(matches, FileMatch{File: video, Units: []Unit{*film}})
		case inExtraFolder(video.Path) || main != nil:
			skipped = append(skipped, SkippedFile{Path: video.Path, Reason: SkipExtra})
		default:
			skipped = append(skipped, SkippedFile{Path: video.Path, Reason: SkipNoUnit})
		}
	}

	return matches, inOrder(skipped, files)
}

// inOrder sorts skipped files in the order of the files of the download.
func inOrder(skipped []SkippedFile, files []CandidateFile) []SkippedFile {
	place := make(map[string]int, len(files))
	for i, file := range files {
		place[file.Path] = i
	}
	slices.SortStableFunc(skipped, func(a, b SkippedFile) int { return place[a.Path] - place[b.Path] })

	return skipped
}

// isSample tells the short excerpt some releases come with.
func isSample(file CandidateFile) bool {
	return file.Size < sampleMaxSize && strings.Contains(strings.ToLower(file.Path), "sample")
}

func inExtraFolder(path string) bool {
	folders := strings.Split(strings.ToLower(path), "/")
	for _, folder := range folders[:len(folders)-1] {
		if slices.Contains(extraFolders, folder) {
			return true
		}
	}

	return false
}

// episodesOf returns the episodes of the media a name stands for: those of
// its one season whose numbers it lists.
func episodesOf(media Media, info ReleaseInfo) []Unit {
	if len(info.Seasons) != 1 || len(info.Episodes) == 0 {
		return nil
	}

	var units []Unit
	for _, number := range info.Episodes {
		for _, unit := range media.Units {
			if unit.Kind == UnitKindEpisode && unit.SeasonNumber == info.Seasons[0] && unit.EpisodeNumber == number {
				units = append(units, unit)
			}
		}
	}
	// A file that holds an episode the media does not have is not known
	// well enough to be imported.
	if len(units) != len(info.Episodes) {
		return nil
	}

	return units
}

func unitByID(media Media, id int64) (Unit, bool) {
	for _, unit := range media.Units {
		if unit.ID == id && id != 0 {
			return unit, true
		}
	}

	return Unit{}, false
}

// ImportMode is how a downloaded file is brought into the library (EF-30).
type ImportMode string

// The import modes.
const (
	// ImportHardlink makes a hard link, or a copy when the download and
	// the library are not on the same volume: the download stays whole,
	// and a torrent keeps seeding.
	ImportHardlink ImportMode = "hardlink"
	// ImportCopy always copies.
	ImportCopy ImportMode = "copy"
	// ImportMove moves the file out of its download.
	ImportMove ImportMode = "move"
)

// Valid reports whether m is a known import mode.
func (m ImportMode) Valid() bool {
	return m == ImportHardlink || m == ImportCopy || m == ImportMove
}

// FileOperationKind names what a file operation does.
type FileOperationKind string

// The kinds of file operation.
const (
	FileOperationLink  FileOperationKind = "link"
	FileOperationCopy  FileOperationKind = "copy"
	FileOperationMove  FileOperationKind = "move"
	FileOperationTrash FileOperationKind = "trash"
)

// FileOperation is one operation on a file of the library, as the journal
// keeps it (NF-03, ADR 0016).
type FileOperation struct {
	ID          int64
	Kind        FileOperationKind
	Source      string
	Destination string
}
