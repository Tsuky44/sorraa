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

// ignoredDirs lists the system and NAS directories that never hold library
// media.
var ignoredDirs = []string{
	"@eadir",
	"#recycle",
	"$recycle.bin",
	"system volume information",
	"lost+found",
}

// IsIgnoredDir reports whether name is a system or NAS directory to skip.
func IsIgnoredDir(name string) bool {
	return slices.Contains(ignoredDirs, strings.ToLower(name))
}

// IsExtraDir reports whether name is a folder used for bonus or trailer
// videos rather than the main film.
func IsExtraDir(name string) bool {
	return slices.Contains(extraFolders, strings.ToLower(name))
}

// InExtraFolder reports whether any parent directory of the slash-separated
// path is an extra/bonus folder.
func InExtraFolder(path string) bool {
	return inExtraFolder(path)
}

// IsSampleFile reports whether a file looks like a short sample excerpt.
func IsSampleFile(path string, size int64) bool {
	return size < sampleMaxSize && strings.Contains(strings.ToLower(path), "sample")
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
	// Folders is what the names of the folders the file is in say, from
	// the download, or the folder of the media, down to the file.
	Folders []ReleaseInfo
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
// name of its file, in the order the media is numbered by: its season and
// episode, or a number alone ("Title.E05", "Title - 05", "05 - Title" in a
// season folder) that the season of its folders or of the release places.
// A file whose name says nothing is the episode its folder names; a
// download that is a single such video is what the release says it is or,
// failing that, the episode it was grabbed for.
//
// A season the media does not number as its files do is read by the numbers
// they count from the first episode of the series, when they give them (ADR
// 0083).
//
// A season pack that shows its releases join episodes (ADR 0080) is read by
// that join: JoinsRead says which, for the import to record it.
func MatchFiles(media Media, unitID int64, release ReleaseInfo, files []CandidateFile) ([]FileMatch, []SkippedFile) {
	videos, skipped := videosOf(files)
	if media.Kind == MediaKindMovie {
		return matchFilm(media, videos, skipped, files)
	}

	readings := make([]episodeReading, len(videos))
	for i, video := range videos {
		readings[i] = readEpisode(video, release, len(videos) == 1)
	}
	media = media.joinedBy(media.joinsIn(readings))
	media.readCounted(readings)
	countings := media.countings(readings)

	var matches []FileMatch
	for i, video := range videos {
		units := media.episodesRead(readings[i], countings)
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

// videosOf parts the files of a download into its videos and what is no
// video or a sample.
func videosOf(files []CandidateFile) ([]CandidateFile, []SkippedFile) {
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

	return videos, skipped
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
	return IsSampleFile(file.Path, file.Size)
}

func inExtraFolder(path string) bool {
	folders := strings.Split(strings.ToLower(path), "/")
	for _, folder := range folders[:len(folders)-1] {
		if IsExtraDir(folder) {
			return true
		}
	}

	return false
}

// episodeReading is what the names around a file of a series say of the
// episodes it holds.
type episodeReading struct {
	// seasoned tells that the episodes come with their season, in the
	// order of the media; without, they are numbers alone, which the hint
	// places when there is one.
	seasoned bool
	season   int
	episodes []int
	// hint is the season of the folders of the file or of the release.
	hinted bool
	hint   int
	// counted is the number a name with a season and an episode opens with,
	// 0 for none: it may count from the first of the series (readCounted).
	counted int
}

// readEpisode reads a file of a series: its own name first, then its
// folders, deepest first, then, for a download of a single video, the
// release.
func readEpisode(video CandidateFile, release ReleaseInfo, single bool) episodeReading {
	var reading episodeReading
	reading.hint, reading.hinted = seasonAround(video, release)

	switch info := video.Info; {
	case len(info.Seasons) == 1 && len(info.Episodes) > 0:
		return episodeReading{seasoned: true, season: info.Seasons[0], episodes: info.Episodes, counted: info.Counted}
	case len(info.Seasons) > 0:
		// A file named as a whole season says nothing of its episode.
		return episodeReading{}
	case len(info.Absolute) > 0:
		reading.episodes = info.Absolute

		return reading
	case info.Leading > 0 && reading.hinted:
		reading.episodes = []int{info.Leading}

		return reading
	}

	for i := len(video.Folders) - 1; i >= 0; i-- {
		if folder := video.Folders[i]; len(folder.Seasons) == 1 && len(folder.Episodes) > 0 {
			return episodeReading{seasoned: true, season: folder.Seasons[0], episodes: folder.Episodes}
		}
	}
	switch {
	case !single:
		return episodeReading{}
	case len(release.Seasons) == 1 && len(release.Episodes) > 0:
		return episodeReading{seasoned: true, season: release.Seasons[0], episodes: release.Episodes}
	case len(release.Seasons) == 0 && len(release.Absolute) > 0:
		return episodeReading{episodes: release.Absolute}
	}

	return episodeReading{}
}

// seasonAround returns the season the folders of a file stand for, the
// deepest first, or else the one of the release when it names one.
func seasonAround(video CandidateFile, release ReleaseInfo) (int, bool) {
	for i := len(video.Folders) - 1; i >= 0; i-- {
		if season, ok := FolderSeason(video.Folders[i]); ok {
			return season, true
		}
	}
	if len(release.Seasons) == 1 {
		return release.Seasons[0], true
	}

	return 0, false
}

// specialsFolders are the names given to the folder of season 0.
var specialsFolders = []string{"specials", "special", "speciaux", "spéciaux", "special episodes"}

// maxSeasonFolder is the highest bare number taken for a season folder.
const maxSeasonFolder = 50

// FolderSeason tells the season a folder of a download or of a media
// stands for: the one it names ("Season 2", "S02"), the specials, or a
// bare number ("2").
func FolderSeason(folder ReleaseInfo) (int, bool) {
	name := strings.ToLower(strings.TrimSpace(folder.Name))
	switch {
	case len(folder.Seasons) == 1:
		return folder.Seasons[0], true
	case slices.Contains(specialsFolders, name):
		return 0, true
	case folder.Leading > 0 && folder.Leading <= maxSeasonFolder && strings.Trim(name, "0123456789") == "":
		return folder.Leading, true
	}

	return 0, false
}

// counting is how the numbers alone of the files of a season count.
type counting int

const (
	// countWithin: from the first episode of the season.
	countWithin counting = iota
	// countFromFirst: from the first episode of the series.
	countFromFirst
	// countEach: neither way fits them all; each number is read alone.
	countEach
	// countFromSeries: from the first episode of the series, whatever the
	// season said: that of the release is not one of the media (ADR 0083).
	countFromSeries
)

// readCounted reads the files of a season by the number their names open
// with, counted from the first episode of the series ("0892 One Piece
// S21E001"), when the media has none of the episodes they give the season: a
// series TMDb numbers without starting again at each season, or whose seasons
// the release cuts elsewhere (ADR 0083). The number and the episode have to
// go up together in at least two files and in half of them: a number that
// stays the same is a word of the title. A file out of step is left as it is.
func (m Media) readCounted(readings []episodeReading) {
	seasons := map[int][]int{}
	for i, reading := range readings {
		if reading.seasoned {
			seasons[reading.season] = append(seasons[reading.season], i)
		}
	}
	for _, files := range seasons {
		apart, best := map[int]int{}, 0
		known := false
		for _, i := range files {
			reading := readings[i]
			for _, number := range reading.episodes {
				_, found := m.episodesNumbered(reading.season, number)
				known = known || found
			}
			if reading.counted > 0 && len(reading.episodes) == 1 {
				apart[reading.counted-reading.episodes[0]]++
			}
		}
		for offset, count := range apart {
			if count > apart[best] || count == apart[best] && offset < best {
				best = offset
			}
		}
		if known || apart[best] < 2 || 2*apart[best] < len(files) {
			continue
		}
		for _, i := range files {
			if reading := readings[i]; reading.counted > 0 && len(reading.episodes) == 1 && reading.counted-reading.episodes[0] == best {
				readings[i] = episodeReading{episodes: []int{reading.counted}}
			}
		}
	}
}

// longestSeason is how many episodes the longest season has, in the order
// the media is numbered by, the specials aside.
func (m Media) longestSeason() int {
	longest, lengths := 0, map[int]int{}
	for _, unit := range m.absoluteTable() {
		season, _ := m.ReleaseNumbers(unit)
		lengths[season]++
		longest = max(longest, lengths[season])
	}

	return longest
}

// countings decides, season by season, how the numbers alone of the files
// count. When both ways fit, numbers that do not start at 1 count from the
// first episode of the series: a pack of a later season of an anime is
// numbered that way far more often than it holds only the end of it. When
// neither fits, numbers above the length of any season count from the first
// episode of the series too: the season is not one of the media.
func (m Media) countings(readings []episodeReading) map[int]counting {
	numbers := map[int][]int{}
	for _, reading := range readings {
		if !reading.seasoned && reading.hinted {
			numbers[reading.hint] = append(numbers[reading.hint], reading.episodes...)
		}
	}
	countings := make(map[int]counting, len(numbers))
	for season, listed := range numbers {
		within, fromFirst, inSeries := true, true, true
		for _, number := range listed {
			_, inSeason := m.episodesNumbered(season, number)
			_, counted := m.episodeCounted(season, number)
			_, known := m.unitAbsolute(number)
			within, fromFirst, inSeries = within && inSeason, fromFirst && counted, inSeries && known
		}
		switch {
		case fromFirst && (!within || slices.Min(listed) > 1):
			countings[season] = countFromFirst
		case within:
			countings[season] = countWithin
		case inSeries && len(listed) > 0 && slices.Min(listed) > m.longestSeason():
			countings[season] = countFromSeries
		default:
			countings[season] = countEach
		}
	}

	return countings
}

// episodesRead returns the episodes of the media a reading stands for. A
// file that holds an episode the media does not have is not known well
// enough to be imported.
func (m Media) episodesRead(reading episodeReading, countings map[int]counting) []Unit {
	if len(reading.episodes) == 0 {
		return nil
	}
	units := make([]Unit, 0, len(reading.episodes))
	for _, number := range reading.episodes {
		var (
			read  []Unit
			found bool
		)
		switch {
		case reading.seasoned:
			read, found = m.episodesNumbered(reading.season, number)
		case !reading.hinted, countings[reading.hint] == countFromSeries:
			read, found = one(m.unitAbsolute(number))
		case countings[reading.hint] == countWithin:
			read, found = m.episodesNumbered(reading.hint, number)
		case countings[reading.hint] == countFromFirst:
			read, found = one(m.episodeCounted(reading.hint, number))
		default:
			if read, found = m.episodesNumbered(reading.hint, number); !found {
				read, found = one(m.episodeCounted(reading.hint, number))
			}
		}
		if !found {
			return nil
		}
		units = append(units, read...)
	}

	return units
}

// one is a unit found as a list of it.
func one(unit Unit, found bool) ([]Unit, bool) {
	if !found {
		return nil, false
	}

	return []Unit{unit}, true
}

// episodesNumbered returns the episodes a season and a number name in the
// order the media is numbered by: one, or the run a release episode of a
// joined season holds (ADR 0080). It reports false unless the media has
// them all.
func (m Media) episodesNumbered(season, number int) ([]Unit, bool) {
	var units []Unit
	for _, ordered := range m.releaseEpisodes(season, number) {
		aired, episode, listed := m.airedEpisode(season, ordered)
		if !listed {
			return nil, false
		}
		i := slices.IndexFunc(m.Units, func(unit Unit) bool {
			return unit.Kind == UnitKindEpisode && unit.SeasonNumber == aired && unit.EpisodeNumber == episode
		})
		if i < 0 {
			return nil, false
		}
		units = append(units, m.Units[i])
	}

	return units, len(units) > 0
}

// episodeCounted returns the episode a number counted from the first of
// the series names, when it is of the given season in the order of the
// media.
func (m Media) episodeCounted(season, number int) (Unit, bool) {
	unit, found := m.unitAbsolute(number)
	if !found {
		return Unit{}, false
	}
	if numbered, _ := m.ReleaseNumbers(unit); numbered != season {
		return Unit{}, false
	}

	return unit, true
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
