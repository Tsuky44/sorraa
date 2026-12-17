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
	// TrashWatched moves a file to the trash, telling watch how far the
	// copy has come when its disk has no room to move it there.
	TrashWatched(ctx context.Context, root, relative string, watch core.CopyWatch) (string, error)
	Delete(ctx context.Context, root, relative string) error
	DeleteDir(ctx context.Context, root, relative string) error
	PruneEmptyDirs(ctx context.Context, root, relativeFile string) error
}

// TidyScoring is what the file found of a duplicate is weighed with: the
// quality profiles and the custom formats (ADR 0052).
type TidyScoring interface {
	QualityProfiles(ctx context.Context) ([]core.QualityProfile, error)
	CustomFormats(ctx context.Context) ([]core.CustomFormat, error)
}

// TidyIgnoreStore keeps the findings the scans leave out (ADR 0052).
type TidyIgnoreStore interface {
	IgnoreTidyFindings(ctx context.Context, ignores []core.TidyIgnore) (int, error)
	TidyIgnores(ctx context.Context, beforeID int64, limit int) ([]core.TidyIgnore, int, error)
	TidyIgnoreKeys(ctx context.Context, afterID int64, limit int) ([]core.TidyIgnore, error)
	DeleteTidyIgnore(ctx context.Context, id int64) error
	ClearTidyIgnores(ctx context.Context) error
}

// TidyRecorder records the file that replaces a library file, and the
// import in the history.
type TidyRecorder interface {
	SaveMediaFile(ctx context.Context, file core.MediaFile) (core.MediaFile, error)
	RecordEvent(ctx context.Context, event core.Event) error
}

// TidyRenamer renames a file of the library by the naming templates.
type TidyRenamer interface {
	Run(ctx context.Context, req RenameRequest) (RenameReport, error)
}

// TidyKeptReason says why a finding that pairs two files keeps the one it
// keeps (ADR 0052).
type TidyKeptReason string

// The reasons a file of a pair is kept.
const (
	// TidyKeptLibraryFile: the library holds it.
	TidyKeptLibraryFile TidyKeptReason = "library_file"
	// TidyKeptIdenticalCopy: the file found has the same name and size as
	// the file the library holds.
	TidyKeptIdenticalCopy TidyKeptReason = "identical_copy"
	// TidyKeptLarger: neither or both are in the library; it is the larger.
	TidyKeptLarger TidyKeptReason = "larger"
)

// TidyItem is one redundant, duplicate, or unused file/folder detected in the library.
type TidyItem struct {
	RootFolderID int64
	RootPath     string
	Path         string
	IsDir        bool
	Category     TidyCategory
	Size         int64
	// MediaID, MediaKind and MediaTitle are the title the finding is about:
	// the one it duplicates, or the one whose folder holds it.
	MediaID     int64
	MediaKind   core.MediaKind
	MediaTitle  string
	MediaFileID int64
	// UnitID, SeasonNumber, EpisodeNumber and UnitTitle are the film or
	// episode the finding is a copy of, when it is known.
	UnitID        int64
	SeasonNumber  int
	EpisodeNumber int
	UnitTitle     string

	// The file kept of a pair, and why.
	KeptRootFolderID int64
	KeptRootPath     string
	KeptPath         string
	KeptSize         int64
	KeptQuality      core.Quality
	KeptResolution   int
	KeptLanguages    []string
	// KeptMediaFileID is the library file kept; KeptFormatScore is the score
	// the library recorded for it. Both are zero outside the library.
	KeptMediaFileID int64
	KeptFormatScore int
	KeptBecause     TidyKeptReason

	// What the name of the file found, and of its folders, say of it.
	CandidateQuality    core.Quality
	CandidateResolution int
	CandidateLanguages  []string
	// CandidateFormatScore is the score of the file found by ProfileName,
	// when CandidateScored.
	CandidateFormatScore int
	CandidateScored      bool
	ProfileName          string
	// FoundBetter tells, for a library file kept, that the decision engine
	// would take the file found as an upgrade of it; FoundRejections are
	// why it would not otherwise.
	FoundBetter     bool
	FoundRejections []core.Rejection

	NonVideoFiles int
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
	// Ignored counts the findings left out because they are ignored.
	Ignored int
}

// TidyDeleteItem names one file or folder selected for deletion.
type TidyDeleteItem struct {
	RootFolderID int64
	Path         string
	IsDir        bool
	MediaFileID  int64
	// Replacement is the file found that takes the place of the library
	// file MediaFileID, for its unit and version (ADR 0052); nil for a
	// plain deletion.
	Replacement *TidyReplacement
}

// TidyReplacement is a file found that replaces a library file.
type TidyReplacement struct {
	RootFolderID int64
	Path         string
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
	Deleted int
	// Replaced counts, of those deleted, the library files replaced by the
	// file found.
	Replaced   int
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
	// scoring, ignores, recorder and renamer are optional: without, a scan
	// weighs nothing, ignores nothing, and no library file is replaced.
	scoring  TidyScoring
	ignores  TidyIgnoreStore
	recorder TidyRecorder
	renamer  TidyRenamer

	// events, optional, writes in the history what a removal run came to
	// (ADR 0076).
	events EventRecorder

	// stopped closes when the service stops, and the scans started in the
	// background with it; nil, it never does.
	stopped <-chan struct{}
	wg      sync.WaitGroup
	// mu guards latest and scans, and the removal runs; a running scan
	// updates latest under it, a removal run its run.
	mu     sync.Mutex
	latest *TidyScan
	scans  int64
	// deletion is the removal run started last, stopDeletion stops it
	// while it runs (ADR 0075).
	deletion     *TidyDeletion
	deletions    int64
	stopDeletion context.CancelFunc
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

// WithScoring has a scan weigh the file found of a duplicate against the
// library file it duplicates, with the profile of its version.
func (t *LibraryTidy) WithScoring(scoring TidyScoring) *LibraryTidy {
	t.scoring = scoring

	return t
}

// WithIgnores has scans leave out the findings the user set aside.
func (t *LibraryTidy) WithIgnores(ignores TidyIgnoreStore) *LibraryTidy {
	t.ignores = ignores

	return t
}

// WithReplacement lets a deletion replace a library file by the file found
// of a duplicate: recorded by recorder, then renamed by renamer.
func (t *LibraryTidy) WithReplacement(recorder TidyRecorder, renamer TidyRenamer) *LibraryTidy {
	t.recorder, t.renamer = recorder, renamer

	return t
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

	// roots are the root folders, by id.
	roots map[int64]core.RootFolder
	// profiles and formats weigh the file found of a duplicate; without a
	// profile, nothing is weighed.
	profiles []core.QualityProfile
	formats  []core.CustomFormat
	// ignored are the findings the scan leaves out.
	ignored map[tidyItemKey]bool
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
		roots:               map[int64]core.RootFolder{},
		ignored:             map[tidyItemKey]bool{},
	}
}

// tidyIgnorePage is how many ignored findings a scan reads at once.
const tidyIgnorePage = 500

// prepare reads what the scan weighs the files found with, and what it
// leaves out.
func (t *LibraryTidy) prepare(ctx context.Context, idx *tidyIndex) error {
	if t.scoring != nil {
		var err error
		if idx.profiles, err = t.scoring.QualityProfiles(ctx); err != nil {
			return fmt.Errorf("tidy scan: %w", err)
		}
		if idx.formats, err = t.scoring.CustomFormats(ctx); err != nil {
			return fmt.Errorf("tidy scan: %w", err)
		}
	}
	if t.ignores == nil {
		return nil
	}
	var after int64
	for {
		page, err := t.ignores.TidyIgnoreKeys(ctx, after, tidyIgnorePage)
		if err != nil {
			return fmt.Errorf("tidy scan: %w", err)
		}
		for _, ignore := range page {
			after = ignore.ID
			idx.ignored[tidyItemKey{ignore.RootFolderID, ignore.Path, ignore.IsDir}] = true
		}
		if len(page) < tidyIgnorePage {
			return nil
		}
	}
}

// unignored returns the items that are not ignored, and how many were.
func (idx *tidyIndex) unignored(items []TidyItem) ([]TidyItem, int) {
	if len(idx.ignored) == 0 {
		return items, 0
	}
	kept := items[:0:0]
	for _, item := range items {
		if !idx.ignored[tidyItemKey{item.RootFolderID, item.Path, item.IsDir}] {
			kept = append(kept, item)
		}
	}

	return kept, len(items) - len(kept)
}

// rootWalk is what the folders of one root folder gave.
type rootWalk struct {
	at       int
	root     core.RootFolder
	top      []core.DiskEntry
	items    []TidyItem
	movies   []untrackedFile
	episodes []untrackedEpisode
	ignored  int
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
	idx.roots = rootsByID
	if err := t.prepare(ctx, idx); err != nil {
		return report, err
	}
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
	identical, ignored := idx.unignored(idx.items)
	idx.items = identical
	report.Ignored += ignored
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
	var pairs []TidyItem
	for _, walk := range walks {
		idx.items = append(idx.items, walk.items...)
		report.Ignored += walk.ignored
		pairs = append(pairs, idx.classifyUntrackedMovies(walk.root, walk.movies)...)
		pairs = append(pairs, idx.classifyUntrackedEpisodes(walk.root, walk.episodes)...)
	}
	pairs, ignored = idx.unignored(pairs)
	idx.items = append(idx.items, pairs...)
	report.Ignored += ignored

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
				var ignored int
				group.items, ignored = idx.unignored(group.items)

				merge.Lock()
				next.walk.ignored += ignored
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
	movies   []untrackedFile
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
			item := TidyItem{
				RootFolderID:         file.RootFolderID,
				RootPath:             rootsByID[file.RootFolderID].Path,
				Path:                 file.Path,
				Category:             TidyIdenticalVersion,
				Size:                 file.Size,
				MediaID:              media.ID,
				MediaKind:            media.Kind,
				MediaTitle:           media.Title,
				MediaFileID:          file.ID,
				CandidateQuality:     file.Quality,
				CandidateResolution:  resolutionOf(file.Quality, file.Path),
				CandidateLanguages:   file.Languages,
				CandidateFormatScore: file.FormatScore,
				CandidateScored:      true,
				KeptBecause:          TidyKeptLarger,
			}
			item.keepLibraryFile(kept, rootsByID)
			item.forUnit(media, file.UnitID)
			idx.items = append(idx.items, item)
		}
	}
}

// untrackedFile is a video of a root folder the library does not hold, with
// what its name says of it.
type untrackedFile struct {
	entry core.DiskEntry
	info  core.ReleaseInfo
	key   string
}

// untrackedEpisode is a video of the folder of a series, read as an episode
// the series holds no file of.
type untrackedEpisode struct {
	untrackedFile

	media core.Media
	unit  core.Unit
}

// classifyGroup classifies what one entry of a root folder holds. It only
// reads idx, so that groups are classified side by side; sizeOf weighs the
// files of a folder that holds no video.
func (idx *tidyIndex) classifyGroup(root core.RootFolder, entries []core.DiskEntry, sizeOf func(rel string) int64) tidyGroup {
	var group tidyGroup
	dirHasVideo := map[string]bool{}
	var dirs []core.DiskEntry
	filesInDir := map[string][]core.DiskEntry{}
	// owned makes a finding about the title whose folder holds it.
	owned := func(item TidyItem) TidyItem {
		if media, ok := idx.ownerOf(root.ID, item.Path); ok {
			item.about(media)
		}

		return item
	}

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

		info := readTidyFile(entry.Path, entry.Size)
		if core.IsSampleFile(entry.Path, entry.Size) || core.InExtraFolder(entry.Path) {
			item := TidyItem{RootFolderID: root.ID, RootPath: root.Path, Path: entry.Path, Category: TidyExtra, Size: entry.Size}
			if core.IsSampleFile(entry.Path, entry.Size) {
				item.Category = TidySample
			}
			item.found(info)
			group.items = append(group.items, owned(item))

			continue
		}

		// Check if it sits inside a claimed or matched series folder.
		if series, ok := idx.matchSeriesForPath(root.ID, entry.Path); ok {
			if item, episode, matched := idx.classifySeriesVideo(root, series, entry, info); matched {
				group.items = append(group.items, item)

				continue
			} else if episode != nil {
				group.episodes = append(group.episodes, *episode)

				continue
			}
		}

		// Check if it sits inside a claimed movie folder or matches a held movie.
		if ref, ok := idx.matchHeldMovie(root.ID, entry.Path); ok {
			item := TidyItem{RootFolderID: root.ID, RootPath: root.Path, Path: entry.Path, Size: entry.Size}
			idx.duplicateOf(&item, ref.media, ref.file, info)
			group.items = append(group.items, item)

			continue
		}

		// Otherwise collect to check untracked-vs-untracked duplicates, or orphan.
		group.movies = append(group.movies, untrackedFile{entry: entry, info: info, key: untrackedKey(entry.Path)})
	}

	for _, item := range emptyDirs(root, dirs, dirHasVideo, filesInDir, sizeOf) {
		group.items = append(group.items, owned(item))
	}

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

// classifySeriesVideo reads a video of the folder of a series as the
// episodes it is: a duplicate when the series holds a file of one of them,
// otherwise an episode it holds no file of, or neither when it reads as none.
func (idx *tidyIndex) classifySeriesVideo(
	root core.RootFolder, series core.Media, entry core.DiskEntry, info core.ReleaseInfo,
) (item TidyItem, episode *untrackedEpisode, matched bool) {
	units := unitsOf(series, entry.Path, entry.Size)
	if len(units) == 0 {
		return TidyItem{}, nil, false
	}
	for _, unit := range units {
		for _, held := range series.Files {
			if held.UnitID == unit.ID {
				item := TidyItem{RootFolderID: root.ID, RootPath: root.Path, Path: entry.Path, Size: entry.Size}
				idx.duplicateOf(&item, series, held, info)

				return item, nil, true
			}
		}
	}

	top, _, _ := strings.Cut(entry.Path, "/")
	key := fmt.Sprintf("series:%d:%s:S%02dE%02d", series.ID, top, units[0].SeasonNumber, units[0].EpisodeNumber)

	return TidyItem{}, &untrackedEpisode{untrackedFile: untrackedFile{entry: entry, info: info, key: key}, media: series, unit: units[0]}, false
}

// matchHeldMovie returns the film a video of a root folder is a copy of, with
// the file the library holds of it: read from the name of the video, then
// from the folder it is in. When the name gives a year, the film has to be
// of that year, give or take one: a collection folder named after a title
// does not make every film it holds a copy of that title (ADR 0052).
func (idx *tidyIndex) matchHeldMovie(rootID int64, relPath string) (heldRef, bool) {
	own := readFolderName(relPath, false)
	agrees := func(media core.Media) bool {
		return own.year == 0 || media.Year == 0 || absInt(own.year-media.Year) <= 1
	}
	top, _, nested := strings.Cut(relPath, "/")
	if nested {
		if ref, ok := idx.claimedMovieFolders[rootID][top]; ok && agrees(ref.media) {
			return ref, true
		}
	}
	if ref, ok := idx.heldMovie(own); ok {
		return ref, true
	}
	if !nested {
		return heldRef{}, false
	}
	folder := readFolderName(top, true)
	if folder.year == 0 {
		folder.year = own.year
	}
	if ref, ok := idx.heldMovie(folder); ok && agrees(ref.media) {
		return ref, true
	}

	return heldRef{}, false
}

// heldMovie returns the film the library holds a file of that a name reads
// as, with that file.
func (idx *tidyIndex) heldMovie(read folderName) (heldRef, bool) {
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

// classifyUntrackedMovies makes findings of the videos of a root folder no
// title of the library claims: orphans, the copies of one film or episode
// being the duplicates of the largest.
func (idx *tidyIndex) classifyUntrackedMovies(root core.RootFolder, candidates []untrackedFile) []TidyItem {
	var items []TidyItem
	groups := map[string][]untrackedFile{}
	for _, c := range candidates {
		if c.key == "" {
			items = append(items, orphanItem(root, c))

			continue
		}
		groups[c.key] = append(groups[c.key], c)
	}
	for _, group := range groups {
		items = append(items, pairItems(root, group)...)
	}

	return items
}

// classifyUntrackedEpisodes makes findings of the videos of series folders
// that are episodes the series holds no file of: the largest copy of each is
// an orphan, the others its duplicates.
func (idx *tidyIndex) classifyUntrackedEpisodes(root core.RootFolder, candidates []untrackedEpisode) []TidyItem {
	var items []TidyItem
	groups := map[string][]untrackedEpisode{}
	for _, c := range candidates {
		groups[c.key] = append(groups[c.key], c)
	}
	for _, group := range groups {
		files := make([]untrackedFile, 0, len(group))
		for _, episode := range group {
			files = append(files, episode.untrackedFile)
		}
		for _, item := range pairItems(root, files) {
			item.about(group[0].media)
			item.forUnit(group[0].media, group[0].unit.ID)
			items = append(items, item)
		}
	}

	return items
}

// pairItems makes the copies of one film or episode outside the library
// findings: the largest is an orphan, the others are its duplicates.
func pairItems(root core.RootFolder, group []untrackedFile) []TidyItem {
	slices.SortFunc(group, func(a, b untrackedFile) int {
		return cmp.Or(cmp.Compare(b.entry.Size, a.entry.Size), cmp.Compare(a.entry.Path, b.entry.Path))
	})
	kept := group[0]
	items := []TidyItem{orphanItem(root, kept)}
	for _, dup := range group[1:] {
		item := orphanItem(root, dup)
		item.Category = TidyDuplicate
		item.keepFoundFile(root, kept)
		if strings.EqualFold(path.Base(dup.entry.Path), path.Base(kept.entry.Path)) && dup.entry.Size == kept.entry.Size {
			item.KeptBecause = TidyKeptIdenticalCopy
		}
		items = append(items, item)
	}

	return items
}

// orphanItem makes a video no title of the library holds an orphan finding.
func orphanItem(root core.RootFolder, file untrackedFile) TidyItem {
	item := TidyItem{RootFolderID: root.ID, RootPath: root.Path, Path: file.entry.Path, Category: TidyOrphan, Size: file.entry.Size}
	item.found(file.info)

	return item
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
	return t.deleteItems(ctx, req, nil), nil
}

// deleteItems removes the items one by one and says so to track, which may
// be nil. An item begun is finished whatever happens to ctx; once ctx is
// done no other is begun (ADR 0075).
func (t *LibraryTidy) deleteItems(ctx context.Context, req TidyDeleteRequest, track *deletionTracker) TidyDeleteReport {
	var report TidyDeleteReport
	roots := map[int64]core.RootFolder{}
	var removed []TidyDeleteItem
	itemCtx := context.WithoutCancel(ctx)
	// The events of a run are told a person by its summary (ADR 0076).
	bulk := track != nil
	watch := track.watch()

	for _, item := range req.Items {
		if ctx.Err() != nil {
			break
		}
		track.removing(item)
		root, ok := roots[item.RootFolderID]
		if !ok {
			var err error
			root, err = t.store.RootFolder(itemCtx, item.RootFolderID)
			if err != nil {
				report.Failed = append(report.Failed, TidyFailure{RootFolderID: item.RootFolderID, Path: item.Path, Error: err.Error()})
				track.removed(item, 0, "", err)

				continue
			}
			roots[item.RootFolderID] = root
		}

		var freed int64
		var title string
		var err error
		if item.Replacement != nil {
			freed, title, err = t.replaceOne(itemCtx, root, item, req.Permanent, bulk, watch)
		} else {
			freed, err = t.deleteOne(itemCtx, root, item, req.Permanent, watch)
		}
		track.removed(item, freed, title, err)
		if err != nil {
			report.Failed = append(report.Failed, TidyFailure{RootFolderID: item.RootFolderID, Path: item.Path, Error: err.Error()})

			continue
		}
		report.Deleted++
		if item.Replacement != nil {
			report.Replaced++
		}
		report.BytesFreed += freed
		removed = append(removed, item)
	}
	t.forget(removed)

	if report.Deleted > 0 && t.afterwards != nil {
		t.afterwards()
	}

	return report
}

// deleteOne removes an item; watch is told how far the copy to the trash
// has come when the disk of the file has no room to move it there.
func (t *LibraryTidy) deleteOne(
	ctx context.Context, root core.RootFolder, item TidyDeleteItem, permanent bool, watch core.CopyWatch,
) (int64, error) {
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
		if _, err := t.files.TrashWatched(ctx, root.Path, item.Path, watch); err != nil {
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
