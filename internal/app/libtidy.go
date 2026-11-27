package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
)

const (
	maxTidyItems = 5000
	// tidyWalkers is how many title folders a scan reads at once (ADR 0051):
	// enough to hide the wait of a slow share, few enough to leave the disks
	// to the download client.
	tidyWalkers = 4
)

// TidyCategory classifies a file or directory found during a library tidy scan
// (EA-11, ADR 0036).
type TidyCategory string

// Tidy categories reported by a library tidy scan.
const (
	TidyDuplicate        TidyCategory = "duplicate"
	TidyIdenticalVersion TidyCategory = "identical_quality"
	TidySample           TidyCategory = "sample"
	TidyExtra            TidyCategory = "extra"
	TidyOrphan           TidyCategory = "orphan"
	TidyEmptyDir         TidyCategory = "empty_dir"
)

// TidyStore is what a library tidy scan and deletion reads and updates.
type TidyStore interface {
	ListMedia(ctx context.Context, kind core.MediaKind, search string, afterID int64, limit int) ([]core.Media, error)
	Media(ctx context.Context, id int64) (core.Media, error)
	RootFolder(ctx context.Context, id int64) (core.RootFolder, error)
	DeleteMediaFile(ctx context.Context, mediaID, fileID int64) error
	MediaFilesAt(ctx context.Context, rootFolderID int64, path string) (int, error)
	Setting(ctx context.Context, key string) (string, bool, error)
	SetSetting(ctx context.Context, key, value string) error
}

// TidyFolders lists the root folders to scan.
type TidyFolders interface {
	RootFolders(ctx context.Context) ([]core.RootFolder, error)
}

// TidyDisk reads what the root folders hold.
type TidyDisk interface {
	// ScanTop lists what root holds directly, files without their size.
	ScanTop(root string) ([]core.DiskEntry, error)
	// ScanFolder lists the folder rel of root and all it holds, reading the
	// size of the files sized says so of.
	ScanFolder(root, rel string, sized func(rel string) bool) ([]core.DiskEntry, error)
	FileSize(path string) (int64, error)
}

// TidyFiles performs safe deletions on disk.
type TidyFiles interface {
	Trash(ctx context.Context, root, relative string) (string, error)
	Delete(ctx context.Context, root, relative string) error
	DeleteDir(ctx context.Context, root, relative string) error
	PruneEmptyDirs(ctx context.Context, root, relativeFile string) error
}

// TidyItem is one redundant, duplicate, or unused file/folder detected in the library.
type TidyItem struct {
	RootFolderID     int64
	RootPath         string
	Path             string
	IsDir            bool
	Category         TidyCategory
	Size             int64
	MediaID          int64
	MediaKind        core.MediaKind
	MediaTitle       string
	MediaFileID      int64
	KeptPath         string
	KeptSize         int64
	KeptQuality      core.Quality
	CandidateQuality core.Quality
	NonVideoFiles    int
}

// TidyReport is the result of scanning the whole library for duplicates and junk.
type TidyReport struct {
	Items        []TidyItem
	Counts       map[TidyCategory]int
	TotalBytes   int64
	Truncated    bool
	SkippedRoots []string
	RootsScanned int
	MediaScanned int
}

// TidyDeleteItem names one file or folder selected for deletion.
type TidyDeleteItem struct {
	RootFolderID int64
	Path         string
	IsDir        bool
	MediaFileID  int64
}

// TidyDeleteRequest asks to remove the selected items, to the trash or permanently.
type TidyDeleteRequest struct {
	Permanent bool
	Items     []TidyDeleteItem
}

// TidyFailure reports one item that could not be removed.
type TidyFailure struct {
	RootFolderID int64
	Path         string
	Error        string
}

// TidyDeleteReport summarizes what a deletion pass removed and freed.
type TidyDeleteReport struct {
	Deleted    int
	BytesFreed int64
	Failed     []TidyFailure
}

// LibraryTidy detects duplicates, samples, extras, orphans and video-less
// folders across all root folders, and removes verified selections (EA-11, ADR 0036).
type LibraryTidy struct {
	store      TidyStore
	folders    TidyFolders
	disk       TidyDisk
	files      TidyFiles
	afterwards func()
	now        func() time.Time

	// stopped closes when the service stops, and the scans started in the
	// background with it; nil, it never does.
	stopped <-chan struct{}
	wg      sync.WaitGroup
	// mu guards latest and scans; a running scan updates latest under it.
	mu     sync.Mutex
	latest *TidyScan
	scans  int64
}

// NewLibraryTidy wires the library tidy use cases to their ports. now is
// the clock.
func NewLibraryTidy(
	store TidyStore, folders TidyFolders, disk TidyDisk, files TidyFiles, now func() time.Time, afterwards func(),
) *LibraryTidy {
	return &LibraryTidy{
		store: store, folders: folders, disk: disk, files: files, now: now, afterwards: afterwards,
	}
}

type heldRef struct {
	media core.Media
	file  core.MediaFile
}

type tidyIndex struct {
	known               map[int64]map[string]heldRef
	claimedMovieFolders map[int64]map[string]heldRef
	claimedSeries       map[int64]map[string]core.Media
	movies              []core.Media
	series              []core.Media
	movieTitles         map[string][]core.Media
	seriesTitles        map[string][]core.Media
	movieTMDB           map[int64]core.Media
	seriesTMDB          map[int64]core.Media
	items               []TidyItem
}

// Scan inspects every readable root folder and every media in the library,
// returning duplicates and unused files/folders without modifying disk or DB.
func (t *LibraryTidy) Scan(ctx context.Context) (TidyReport, error) {
	return t.run(ctx, newTidyTracker(t.now()))
}

func newTidyIndex() *tidyIndex {
	return &tidyIndex{
		known:               map[int64]map[string]heldRef{},
		claimedMovieFolders: map[int64]map[string]heldRef{},
		claimedSeries:       map[int64]map[string]core.Media{},
		movieTitles:         map[string][]core.Media{},
		seriesTitles:        map[string][]core.Media{},
		movieTMDB:           map[int64]core.Media{},
		seriesTMDB:          map[int64]core.Media{},
	}
}

// rootWalk is what the folders of one root folder gave.
type rootWalk struct {
	at       int
	root     core.RootFolder
	top      []core.DiskEntry
	items    []TidyItem
	movies   []untrackedMovie
	episodes []untrackedEpisode
}

// run is a scan, telling track how far it has come: the library first, then
// the folders of each root folder, a few at a time, each classified as soon
// as it is read, then what only the whole of a root folder can tell.
func (t *LibraryTidy) run(ctx context.Context, track tidyTracker) (TidyReport, error) {
	report := TidyReport{Counts: map[TidyCategory]int{}}

	folders, err := t.folders.RootFolders(ctx)
	if err != nil {
		return report, fmt.Errorf("tidy scan: %w", err)
	}
	rootsByID := map[int64]core.RootFolder{}
	for _, folder := range folders {
		rootsByID[folder.ID] = folder
	}

	idx := newTidyIndex()
	var after int64
	for {
		page, err := t.store.ListMedia(ctx, "", "", after, rescanPageSize)
		if err != nil {
			return report, fmt.Errorf("tidy scan: %w", err)
		}
		for _, media := range page {
			after = media.ID
			report.MediaScanned++
			idx.addMedia(media, rootsByID)
		}
		track.update(func(scan *TidyScan) { scan.Media = report.MediaScanned })
		if len(page) < rescanPageSize {
			break
		}
	}

	walks := make([]*rootWalk, 0, len(folders))
	roots := make([]TidyRootProgress, 0, len(folders))
	for _, folder := range folders {
		progress := TidyRootProgress{RootFolderID: folder.ID, Path: folder.Path}
		top, err := t.disk.ScanTop(folder.Path)
		if err != nil {
			report.SkippedRoots = append(report.SkippedRoots, folder.Path)
			progress.Skipped = true
		} else {
			report.RootsScanned++
			progress.Folders = len(top)
			walks = append(walks, &rootWalk{at: len(roots), root: folder, top: top})
		}
		roots = append(roots, progress)
	}
	identical := idx.items
	track.update(func(scan *TidyScan) {
		scan.Step = TidyStepFolders
		scan.Roots = roots
		scan.found(identical)
	})

	if err := t.walkRoots(ctx, walks, idx, track); err != nil {
		return report, err
	}

	track.update(func(scan *TidyScan) {
		scan.Step = TidyStepClassify
		scan.Current = ""
	})
	for _, walk := range walks {
		idx.items = append(idx.items, walk.items...)
		idx.classifyUntrackedMovies(walk.root, walk.movies)
		idx.classifyUntrackedEpisodes(walk.root, walk.episodes)
	}

	sortTidyItems(idx.items)
	for _, item := range idx.items {
		report.Counts[item.Category]++
		report.TotalBytes += item.Size
	}
	if len(idx.items) > maxTidyItems {
		report.Truncated = true
		idx.items = idx.items[:maxTidyItems]
	}
	report.Items = idx.items

	return report, nil
}

// walkRoots reads the folders of every root folder, tidyWalkers at a time,
// and classifies each as it is read.
func (t *LibraryTidy) walkRoots(ctx context.Context, walks []*rootWalk, idx *tidyIndex, track tidyTracker) error {
	type job struct {
		walk  *rootWalk
		entry core.DiskEntry
	}
	jobs := make(chan job)
	var merge sync.Mutex
	var wg sync.WaitGroup
	for range tidyWalkers {
		wg.Go(func() {
			for next := range jobs {
				if ctx.Err() != nil {
					continue
				}
				root := next.walk.root
				track.update(func(scan *TidyScan) {
					scan.Current = filepath.Join(root.Path, filepath.FromSlash(next.entry.Path))
				})
				group := t.walkEntry(root, next.entry, idx)

				merge.Lock()
				next.walk.items = append(next.walk.items, group.items...)
				next.walk.movies = append(next.walk.movies, group.movies...)
				next.walk.episodes = append(next.walk.episodes, group.episodes...)
				merge.Unlock()

				track.update(func(scan *TidyScan) {
					progress := &scan.Roots[next.walk.at]
					progress.FoldersDone++
					progress.Files += group.files
					scan.found(group.items)
				})
			}
		})
	}
	for _, walk := range walks {
		for _, entry := range walk.top {
			jobs <- job{walk: walk, entry: entry}
		}
	}
	close(jobs)
	wg.Wait()

	if err := ctx.Err(); err != nil {
		return fmt.Errorf("tidy scan: %w", err)
	}

	return nil
}

// tidyGroup is what one entry of a root folder, and all it holds, gave.
type tidyGroup struct {
	items    []TidyItem
	movies   []untrackedMovie
	episodes []untrackedEpisode
	files    int
}

// walkEntry reads one entry of a root folder and all it holds. Only the size
// of a video the library does not hold is asked for on the way: the library
// knows the size of its own, and a file that is not a video is weighed only
// when its folder turns out to hold no video.
func (t *LibraryTidy) walkEntry(root core.RootFolder, top core.DiskEntry, idx *tidyIndex) tidyGroup {
	known := idx.known[root.ID]
	untracked := func(rel string) bool {
		if !core.IsVideoFile(rel) {
			return false
		}
		_, held := known[strings.ToLower(rel)]

		return !held
	}

	entries := []core.DiskEntry{top}
	if top.Dir {
		read, err := t.disk.ScanFolder(root.Path, top.Path, untracked)
		if err != nil {
			// Gone or unreadable since the root folder was listed.
			return tidyGroup{}
		}
		entries = read
	} else if untracked(top.Path) {
		size, err := t.disk.FileSize(filepath.Join(root.Path, filepath.FromSlash(top.Path)))
		if err != nil {
			return tidyGroup{}
		}
		entries[0].Size = size
	}

	return idx.classifyGroup(root, entries, func(rel string) int64 {
		size, err := t.disk.FileSize(filepath.Join(root.Path, filepath.FromSlash(rel)))
		if err != nil {
			return 0
		}

		return size
	})
}

func (idx *tidyIndex) addMedia(media core.Media, rootsByID map[int64]core.RootFolder) {
	if media.Kind == core.MediaKindMovie {
		idx.movies = append(idx.movies, media)
		idx.movieTMDB[media.TMDBID] = media
		for _, title := range rescanTitles(media) {
			idx.movieTitles[title] = append(idx.movieTitles[title], media)
		}
	} else {
		idx.series = append(idx.series, media)
		idx.seriesTMDB[media.TMDBID] = media
		for _, title := range rescanTitles(media) {
			idx.seriesTitles[title] = append(idx.seriesTitles[title], media)
		}
	}

	for _, file := range media.Files {
		if idx.known[file.RootFolderID] == nil {
			idx.known[file.RootFolderID] = map[string]heldRef{}
		}
		idx.known[file.RootFolderID][strings.ToLower(file.Path)] = heldRef{media: media, file: file}

		if top, _, nested := strings.Cut(file.Path, "/"); nested {
			if media.Kind == core.MediaKindMovie {
				if idx.claimedMovieFolders[file.RootFolderID] == nil {
					idx.claimedMovieFolders[file.RootFolderID] = map[string]heldRef{}
				}
				idx.claimedMovieFolders[file.RootFolderID][top] = heldRef{media: media, file: file}
			} else {
				if idx.claimedSeries[file.RootFolderID] == nil {
					idx.claimedSeries[file.RootFolderID] = map[string]core.Media{}
				}
				idx.claimedSeries[file.RootFolderID][top] = media
			}
		}
	}

	idx.addIdenticalQualityDuplicates(media, rootsByID)
}

// addIdenticalQualityDuplicates finds units where multiple versions hold files
// of the exact same quality (EA-11).
func (idx *tidyIndex) addIdenticalQualityDuplicates(media core.Media, rootsByID map[int64]core.RootFolder) {
	if len(media.Versions) <= 1 || len(media.Files) <= 1 {
		return
	}
	byUnit := map[int64][]core.MediaFile{}
	for _, file := range media.Files {
		byUnit[file.UnitID] = append(byUnit[file.UnitID], file)
	}
	for _, files := range byUnit {
		if len(files) <= 1 {
			continue
		}
		slices.SortFunc(files, func(a, b core.MediaFile) int {
			if c := cmp.Compare(b.Size, a.Size); c != 0 {
				return c
			}

			return cmp.Compare(a.ID, b.ID)
		})
		byQuality := map[core.Quality]core.MediaFile{}
		for _, file := range files {
			if file.Quality == "" || file.Quality == core.QualityUnknown {
				continue
			}
			kept, seen := byQuality[file.Quality]
			if !seen {
				byQuality[file.Quality] = file

				continue
			}
			rootPath := rootsByID[file.RootFolderID].Path
			idx.items = append(idx.items, TidyItem{
				RootFolderID:     file.RootFolderID,
				RootPath:         rootPath,
				Path:             file.Path,
				Category:         TidyIdenticalVersion,
				Size:             file.Size,
				MediaID:          media.ID,
				MediaKind:        media.Kind,
				MediaTitle:       media.Title,
				MediaFileID:      file.ID,
				KeptPath:         kept.Path,
				KeptSize:         kept.Size,
				KeptQuality:      kept.Quality,
				CandidateQuality: file.Quality,
			})
		}
	}
}

type untrackedMovie struct {
	entry   core.DiskEntry
	quality core.Quality
	key     string
}

type untrackedEpisode struct {
	entry   core.DiskEntry
	quality core.Quality
	key     string
}

// classifyGroup classifies what one entry of a root folder holds. It only
// reads idx, so that groups are classified side by side; sizeOf weighs the
// files of a folder that holds no video.
func (idx *tidyIndex) classifyGroup(root core.RootFolder, entries []core.DiskEntry, sizeOf func(rel string) int64) tidyGroup {
	var group tidyGroup
	dirHasVideo := map[string]bool{}
	var dirs []core.DiskEntry
	filesInDir := map[string][]core.DiskEntry{}

	knownFiles := idx.known[root.ID]
	for _, entry := range entries {
		if entry.Dir {
			dirs = append(dirs, entry)

			continue
		}
		group.files++
		parent := path.Dir(entry.Path)
		if !core.IsVideoFile(entry.Path) {
			filesInDir[parent] = append(filesInDir[parent], entry)

			continue
		}
		for d := parent; d != "." && d != ""; d = path.Dir(d) {
			dirHasVideo[d] = true
		}
		if _, held := knownFiles[strings.ToLower(entry.Path)]; held {
			continue
		}

		if core.IsSampleFile(entry.Path, entry.Size) {
			group.items = append(group.items, TidyItem{
				RootFolderID: root.ID, RootPath: root.Path, Path: entry.Path, Category: TidySample, Size: entry.Size,
			})

			continue
		}
		if core.InExtraFolder(entry.Path) {
			group.items = append(group.items, TidyItem{
				RootFolderID: root.ID, RootPath: root.Path, Path: entry.Path, Category: TidyExtra, Size: entry.Size,
			})

			continue
		}

		parsed := ReadReleaseName(strings.TrimSuffix(path.Base(entry.Path), path.Ext(entry.Path)))
		candQuality := parsed.Quality()

		// Check if it sits inside a claimed or matched series folder.
		if series, ok := idx.matchSeriesForPath(root.ID, entry.Path); ok {
			if item, matchedHeld, epKey := idx.classifySeriesVideo(root, series, entry, candQuality); matchedHeld {
				group.items = append(group.items, item)

				continue
			} else if epKey != "" {
				group.episodes = append(group.episodes, untrackedEpisode{entry: entry, quality: candQuality, key: epKey})

				continue
			}
		}

		// Check if it sits inside a claimed movie folder or matches a held movie.
		if ref, ok := idx.matchHeldMovie(root.ID, entry.Path); ok {
			group.items = append(group.items, TidyItem{
				RootFolderID:     root.ID,
				RootPath:         root.Path,
				Path:             entry.Path,
				Category:         TidyDuplicate,
				Size:             entry.Size,
				MediaID:          ref.media.ID,
				MediaKind:        ref.media.Kind,
				MediaTitle:       ref.media.Title,
				KeptPath:         ref.file.Path,
				KeptSize:         ref.file.Size,
				KeptQuality:      ref.file.Quality,
				CandidateQuality: candQuality,
			})

			continue
		}

		// Otherwise collect to check untracked-vs-untracked duplicates, or orphan.
		group.movies = append(group.movies, untrackedMovie{
			entry:   entry,
			quality: candQuality,
			key:     untrackedKey(entry.Path),
		})
	}

	group.items = append(group.items, emptyDirs(root, dirs, dirHasVideo, filesInDir, sizeOf)...)

	return group
}

func (idx *tidyIndex) matchSeriesForPath(rootID int64, relPath string) (core.Media, bool) {
	top, _, nested := strings.Cut(relPath, "/")
	if !nested {
		return core.Media{}, false
	}
	if s, ok := idx.claimedSeries[rootID][top]; ok {
		return s, true
	}
	read := readFolderName(top, true)
	if read.tmdbID != 0 {
		if s, ok := idx.seriesTMDB[read.tmdbID]; ok {
			return s, true
		}
	}
	if candidates := idx.seriesTitles[squash(read.title)]; len(candidates) == 1 {
		return candidates[0], true
	}

	return core.Media{}, false
}

func (idx *tidyIndex) classifySeriesVideo(
	root core.RootFolder, series core.Media, entry core.DiskEntry, candQuality core.Quality,
) (item TidyItem, matchedHeld bool, epKey string) {
	top, rest, _ := strings.Cut(entry.Path, "/")
	cand := candidateFiles([]core.DownloadedFile{{Path: rest, Size: entry.Size}})
	named := ReadReleaseName(top)
	matches, _ := core.MatchFiles(series, 0, named, cand)
	if len(matches) == 0 || len(matches[0].Units) == 0 {
		return TidyItem{}, false, ""
	}
	units := matches[0].Units
	for _, unit := range units {
		for _, held := range series.Files {
			if held.UnitID == unit.ID {
				return TidyItem{
					RootFolderID:     root.ID,
					RootPath:         root.Path,
					Path:             entry.Path,
					Category:         TidyDuplicate,
					Size:             entry.Size,
					MediaID:          series.ID,
					MediaKind:        series.Kind,
					MediaTitle:       series.Title,
					KeptPath:         held.Path,
					KeptSize:         held.Size,
					KeptQuality:      held.Quality,
					CandidateQuality: candQuality,
				}, true, ""
			}
		}
	}

	return TidyItem{}, false, fmt.Sprintf("series:%d:%s:S%02dE%02d", series.ID, top, units[0].SeasonNumber, units[0].EpisodeNumber)
}

func (idx *tidyIndex) matchHeldMovie(rootID int64, relPath string) (heldRef, bool) {
	if top, _, nested := strings.Cut(relPath, "/"); nested {
		if ref, ok := idx.claimedMovieFolders[rootID][top]; ok {
			return ref, true
		}
	}
	read := readFolderName(relPath, false)
	if read.tmdbID == 0 && strings.Contains(relPath, "/") {
		top, _, _ := strings.Cut(relPath, "/")
		folderRead := readFolderName(top, true)
		if folderRead.tmdbID != 0 || folderRead.title != "" {
			read = folderRead
		}
	}
	if read.tmdbID != 0 {
		if m, ok := idx.movieTMDB[read.tmdbID]; ok && len(m.Files) > 0 {
			return heldRef{media: m, file: m.Files[0]}, true
		}
	}
	if read.title == "" {
		return heldRef{}, false
	}
	for _, m := range idx.movieTitles[squash(read.title)] {
		if len(m.Files) == 0 {
			continue
		}
		if read.year == 0 || m.Year == 0 || absInt(read.year-m.Year) <= 1 {
			return heldRef{media: m, file: m.Files[0]}, true
		}
	}

	return heldRef{}, false
}

func untrackedKey(relPath string) string {
	read := readFolderName(relPath, false)
	if read.tmdbID == 0 && strings.Contains(relPath, "/") {
		top, _, _ := strings.Cut(relPath, "/")
		folderRead := readFolderName(top, true)
		if folderRead.tmdbID != 0 || (read.title == "" && folderRead.title != "") {
			read = folderRead
		}
	}
	if read.tmdbID != 0 {
		return fmt.Sprintf("tmdb:%d", read.tmdbID)
	}
	sq := squash(read.title)
	if sq == "" {
		return ""
	}
	if len(ReadReleaseName(strings.TrimSuffix(path.Base(relPath), path.Ext(relPath))).Seasons) > 0 {
		// An unlinked episode file is keyed by its folder + season/episode if possible.
		info := ReadReleaseName(strings.TrimSuffix(path.Base(relPath), path.Ext(relPath)))
		if len(info.Episodes) > 0 {
			return fmt.Sprintf("ep:%s:%d:%d", sq, info.Seasons[0], info.Episodes[0])
		}
	}

	return fmt.Sprintf("movie:%s:%d", sq, read.year)
}

func (idx *tidyIndex) classifyUntrackedMovies(root core.RootFolder, candidates []untrackedMovie) {
	groups := map[string][]untrackedMovie{}
	var unkeyed []untrackedMovie
	for _, c := range candidates {
		if c.key == "" {
			unkeyed = append(unkeyed, c)

			continue
		}
		groups[c.key] = append(groups[c.key], c)
	}

	for _, c := range unkeyed {
		idx.items = append(idx.items, TidyItem{
			RootFolderID: root.ID, RootPath: root.Path, Path: c.entry.Path, Category: TidyOrphan, Size: c.entry.Size, CandidateQuality: c.quality,
		})
	}
	for _, group := range groups {
		slices.SortFunc(group, func(a, b untrackedMovie) int {
			return cmp.Or(cmp.Compare(b.entry.Size, a.entry.Size), cmp.Compare(a.entry.Path, b.entry.Path))
		})
		kept := group[0]
		idx.items = append(idx.items, TidyItem{
			RootFolderID: root.ID, RootPath: root.Path, Path: kept.entry.Path, Category: TidyOrphan, Size: kept.entry.Size, CandidateQuality: kept.quality,
		})
		for _, dup := range group[1:] {
			idx.items = append(idx.items, TidyItem{
				RootFolderID: root.ID, RootPath: root.Path, Path: dup.entry.Path, Category: TidyDuplicate, Size: dup.entry.Size,
				KeptPath: kept.entry.Path, KeptSize: kept.entry.Size, KeptQuality: kept.quality, CandidateQuality: dup.quality,
			})
		}
	}
}

func (idx *tidyIndex) classifyUntrackedEpisodes(root core.RootFolder, candidates []untrackedEpisode) {
	groups := map[string][]untrackedEpisode{}
	for _, c := range candidates {
		groups[c.key] = append(groups[c.key], c)
	}
	for _, group := range groups {
		slices.SortFunc(group, func(a, b untrackedEpisode) int {
			return cmp.Or(cmp.Compare(b.entry.Size, a.entry.Size), cmp.Compare(a.entry.Path, b.entry.Path))
		})
		kept := group[0]
		idx.items = append(idx.items, TidyItem{
			RootFolderID: root.ID, RootPath: root.Path, Path: kept.entry.Path, Category: TidyOrphan, Size: kept.entry.Size, CandidateQuality: kept.quality,
		})
		for _, dup := range group[1:] {
			idx.items = append(idx.items, TidyItem{
				RootFolderID: root.ID, RootPath: root.Path, Path: dup.entry.Path, Category: TidyDuplicate, Size: dup.entry.Size,
				KeptPath: kept.entry.Path, KeptSize: kept.entry.Size, KeptQuality: kept.quality, CandidateQuality: dup.quality,
			})
		}
	}
}

// emptyDirs returns the folders that hold no video at any depth, the
// outermost of them only, each with the files it holds and their weight.
func emptyDirs(
	root core.RootFolder, dirs []core.DiskEntry, dirHasVideo map[string]bool, filesInDir map[string][]core.DiskEntry,
	sizeOf func(rel string) int64,
) []TidyItem {
	var items []TidyItem
	slices.SortFunc(dirs, func(a, b core.DiskEntry) int {
		if c := cmp.Compare(len(a.Path), len(b.Path)); c != 0 {
			return c
		}

		return cmp.Compare(a.Path, b.Path)
	})

	emitted := []string{}
	for _, dir := range dirs {
		if dirHasVideo[dir.Path] {
			continue
		}
		covered := false
		for _, parent := range emitted {
			if strings.HasPrefix(dir.Path, parent+"/") {
				covered = true

				break
			}
		}
		if covered {
			continue
		}
		emitted = append(emitted, dir.Path)

		var nonVideos int
		var totalSize int64
		prefix := dir.Path + "/"
		for d, list := range filesInDir {
			if d == dir.Path || strings.HasPrefix(d, prefix) {
				nonVideos += len(list)
				for _, f := range list {
					totalSize += sizeOf(f.Path)
				}
			}
		}

		items = append(items, TidyItem{
			RootFolderID:  root.ID,
			RootPath:      root.Path,
			Path:          dir.Path,
			IsDir:         true,
			Category:      TidyEmptyDir,
			Size:          totalSize,
			NonVideoFiles: nonVideos,
		})
	}

	return items
}

var tidyCategoryOrder = map[TidyCategory]int{
	TidyDuplicate:        0,
	TidyIdenticalVersion: 1,
	TidySample:           2,
	TidyExtra:            3,
	TidyOrphan:           4,
	TidyEmptyDir:         5,
}

func sortTidyItems(items []TidyItem) {
	slices.SortFunc(items, func(a, b TidyItem) int {
		if c := cmp.Compare(tidyCategoryOrder[a.Category], tidyCategoryOrder[b.Category]); c != 0 {
			return c
		}
		if c := cmp.Compare(b.Size, a.Size); c != 0 {
			return c
		}

		return cmp.Compare(a.Path, b.Path)
	})
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}

	return v
}

// Delete removes the selected items from disk (to the trash by default, or
// permanently when Permanent is true). Tracked library files are refused
// unless MediaFileID is explicitly supplied (identical_quality duplicates).
func (t *LibraryTidy) Delete(ctx context.Context, req TidyDeleteRequest) (TidyDeleteReport, error) {
	var report TidyDeleteReport
	roots := map[int64]core.RootFolder{}
	var removed []TidyDeleteItem

	for _, item := range req.Items {
		root, ok := roots[item.RootFolderID]
		if !ok {
			var err error
			root, err = t.store.RootFolder(ctx, item.RootFolderID)
			if err != nil {
				report.Failed = append(report.Failed, TidyFailure{RootFolderID: item.RootFolderID, Path: item.Path, Error: err.Error()})

				continue
			}
			roots[item.RootFolderID] = root
		}

		freed, err := t.deleteOne(ctx, root, item, req.Permanent)
		if err != nil {
			report.Failed = append(report.Failed, TidyFailure{RootFolderID: item.RootFolderID, Path: item.Path, Error: err.Error()})

			continue
		}
		report.Deleted++
		report.BytesFreed += freed
		removed = append(removed, item)
	}
	t.forget(removed)

	if report.Deleted > 0 && t.afterwards != nil {
		t.afterwards()
	}

	return report, nil
}

func (t *LibraryTidy) deleteOne(ctx context.Context, root core.RootFolder, item TidyDeleteItem, permanent bool) (int64, error) {
	fullPath := filepath.Join(root.Path, filepath.FromSlash(item.Path))
	if item.IsDir {
		size := dirSize(fullPath)
		if err := t.files.DeleteDir(ctx, root.Path, item.Path); err != nil {
			return 0, err
		}

		return size, nil
	}

	var mediaID int64
	if item.MediaFileID == 0 {
		heldCount, err := t.store.MediaFilesAt(ctx, root.ID, item.Path)
		if err != nil {
			return 0, err
		}
		if heldCount > 0 {
			return 0, errors.New("file is held by the library")
		}
	} else {
		var err error
		mediaID, err = t.findMediaIDForFile(ctx, item.MediaFileID, root.ID, item.Path)
		if err != nil {
			return 0, err
		}
	}

	var size int64
	if info, err := os.Stat(fullPath); err == nil && !info.IsDir() {
		size = info.Size()
	}

	if permanent {
		if err := t.files.Delete(ctx, root.Path, item.Path); err != nil {
			return 0, err
		}
	} else {
		if _, err := t.files.Trash(ctx, root.Path, item.Path); err != nil {
			return 0, err
		}
		if err := t.files.PruneEmptyDirs(ctx, root.Path, item.Path); err != nil {
			return 0, err
		}
	}

	if item.MediaFileID != 0 {
		if err := t.store.DeleteMediaFile(ctx, mediaID, item.MediaFileID); err != nil {
			return 0, err
		}
	}

	return size, nil
}

func (t *LibraryTidy) findMediaIDForFile(ctx context.Context, fileID, rootID int64, relPath string) (int64, error) {
	var after int64
	for {
		page, err := t.store.ListMedia(ctx, "", "", after, rescanPageSize)
		if err != nil {
			return 0, err
		}
		for _, media := range page {
			after = media.ID
			for _, f := range media.Files {
				if f.ID == fileID && f.RootFolderID == rootID && f.Path == relPath {
					return media.ID, nil
				}
			}
		}
		if len(page) < rescanPageSize {
			break
		}
	}

	return 0, core.ErrMediaNotFound
}

func dirSize(dir string) int64 {
	var total int64
	_ = filepath.WalkDir(dir, func(_ string, d os.DirEntry, err error) error {
		if err != nil {
			return nil //nolint:nilerr // unreadable entry is skipped
		}
		if d.IsDir() {
			return nil
		}
		if info, err := d.Info(); err == nil {
			total += info.Size()
		}

		return nil
	})

	return total
}
