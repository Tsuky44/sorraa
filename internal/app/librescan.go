package app

import (
	"context"
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"unicode"

	"github.com/Tsuky44/sorraa/internal/core"
)

// rescanPageSize is how many media a rescan reads at once.
const rescanPageSize = 200

// RescanStore is the port to the library a rescan compares with the disk.
type RescanStore interface {
	// ListMedia returns up to limit media whose id is above afterID, with
	// their units, files and versions.
	ListMedia(ctx context.Context, kind core.MediaKind, search string, afterID int64, limit int) ([]core.Media, error)
	// Media returns one media with its units, files and versions.
	Media(ctx context.Context, id int64) (core.Media, error)
	// DeleteMediaFile forgets a file of a media, not the file on disk.
	DeleteMediaFile(ctx context.Context, mediaID, fileID int64) error
	// DeleteMedia removes a media with everything that hangs from it.
	DeleteMedia(ctx context.Context, id int64) error
}

// RescanFolders is the port to the root folders.
type RescanFolders interface {
	List(ctx context.Context) ([]core.RootFolder, error)
}

// RescanDisk is the port to the disk a rescan reads.
type RescanDisk interface {
	Exists(path string) (bool, error)
	Entries(path string) ([]core.FolderEntry, error)
	Videos(root string) ([]core.DownloadedFile, error)
}

// RescanGone is a file the library holds that is no longer on disk.
type RescanGone struct {
	MediaID int64
	Title   string
	Path    string
}

// RescanOrphan is a media with no file left and no folder on disk.
type RescanOrphan struct {
	MediaID int64
	Kind    core.MediaKind
	Title   string
	Year    int
}

// RescanLinked is a media whose folders hold files the library did not
// know it held.
type RescanLinked struct {
	MediaID int64
	Kind    core.MediaKind
	Title   string
	Files   int
	// Order is the name of the episode group the files were read by, when
	// it is not the order the series was in.
	Order string
}

// RescanUnmatched is a folder of a media that holds videos the rescan
// could not take, or that could not be read.
type RescanUnmatched struct {
	MediaID int64
	Kind    core.MediaKind
	Title   string
	// Folder is the folder, from its root folder.
	Folder string
	// Videos counts the videos that are no film or episode of the media;
	// Examples quotes some, from the root folder.
	Videos   int
	Examples []string
	// Error is why the folder could not be read; empty when it was.
	Error string
}

// RescanAdded is a title a full import adds, from the folders that are its.
type RescanAdded struct {
	Kind   core.MediaKind
	TMDBID int64
	Title  string
	Year   int
	// Folders are those of the title, from their root folder.
	Folders []string
	// Exact tells an identification that can be taken without a look.
	Exact bool
	// MediaID and Files are what was added; 0 in a preview.
	MediaID int64
	Files   int
}

// UnresolvedReason says why a full import left a folder alone.
type UnresolvedReason string

// The reasons a folder is left for the import screen.
const (
	// UnresolvedNotFound: the metadata source has no title by that name.
	UnresolvedNotFound UnresolvedReason = "not_found"
	// UnresolvedUncertain: no title found is safe enough to take.
	UnresolvedUncertain UnresolvedReason = "uncertain"
	// UnresolvedFailed: the folder could not be identified or brought in.
	UnresolvedFailed UnresolvedReason = "failed"
)

// RescanUnresolved is a folder a full import could not tell the title of.
type RescanUnresolved struct {
	RootFolderID int64
	Folder       string
	Reason       UnresolvedReason
	// Likely is the title thought most likely, with its year; empty when
	// none was found.
	Likely string
	Error  string
}

// RescanAdopter is the port to identifying the folders of a root folder
// and taking their files for a title.
type RescanAdopter interface {
	Import(ctx context.Context, request FolderImport) (FolderImportResult, error)
	// Identify tells which titles of a kind a folder may be, the likeliest
	// first; dir is false for a video in no folder.
	Identify(ctx context.Context, kind core.MediaKind, name string, dir bool) (ExistingFolder, error)
}

// RescanOrder is the port to choosing the order a series is numbered in.
type RescanOrder interface {
	SetEpisodeOrder(ctx context.Context, mediaID int64, groupID string) (core.Media, error)
}

// RescanRequest is what a rescan is asked to do.
type RescanRequest struct {
	// Apply changes the library; without, the rescan only reports.
	Apply bool
	// AddTitles makes it a full import: the folders no media holds are
	// identified, and the titles the library does not have added.
	AddTitles bool
}

// RescanReport is what a rescan found, and did when it was applied.
type RescanReport struct {
	// Applied tells whether the library was changed; without, the report is
	// a preview of what an applied rescan would do.
	Applied bool
	// FilesGone counts the files forgotten, GoneExamples quotes some.
	FilesGone    int
	GoneExamples []RescanGone
	MediaRemoved []RescanOrphan
	// FilesLinked counts the files found in the folders of media that the
	// library did not hold, and MediaLinked lists those media.
	FilesLinked       int
	MediaLinked       []RescanLinked
	MediaUnmatched    []RescanUnmatched
	TitlesAdded       []RescanAdded
	FoldersUnresolved []RescanUnresolved
	// Movies and Series count the titles the library holds once applied.
	Movies       int
	Series       int
	SkippedRoots []string
	MediaScanned int
	RootsScanned int
}

// LibraryRescan compares the whole library with the disk: it forgets the
// files that are gone, takes the files the folders of the media hold, and
// removes the media that have neither a file nor a folder any more. As a
// full import, it also brings in the folders no media holds. Nothing is
// deleted on disk.
type LibraryRescan struct {
	store   RescanStore
	folders RescanFolders
	disk    RescanDisk
	adopter RescanAdopter
	order   RescanOrder
	// afterwards runs once an applied rescan is done, to look at the files
	// again right away.
	afterwards func()
}

// NewLibraryRescan wires the rescan to its ports. afterwards may be nil.
func NewLibraryRescan(store RescanStore, folders RescanFolders, disk RescanDisk, adopter RescanAdopter, order RescanOrder, afterwards func()) *LibraryRescan {
	return &LibraryRescan{store: store, folders: folders, disk: disk, adopter: adopter, order: order, afterwards: afterwards}
}

// rescanRoot is what the disk holds at a root folder.
type rescanRoot struct {
	folder  core.RootFolder
	entries []rescanEntry
	videos  []rescanEntry
}

// rescanEntry is a folder, or a video file, of a root folder.
type rescanEntry struct {
	name string
	dir  bool
	read folderName
}

// rescanFolder is where the disk holds a media.
type rescanFolder struct {
	rootID int64
	name   string
}

// rescan is the state of one rescan.
type rescan struct {
	request RescanRequest
	report  *RescanReport
	roots   map[int64]*rescanRoot
	// claimed are the folders a series of the library was found in;
	// claimedVideos are the video files a film of the library was found at.
	claimed       map[rescanFolder]bool
	claimedVideos map[rescanFolder]bool
	// orphans are the media with no file and no folder, removed once the
	// folders no media claims are identified.
	orphans []core.Media
	// linked places each media in report.MediaLinked.
	linked map[int64]int
}

// Rescan walks the library. A root folder that cannot be read, or that
// holds nothing at all, is left alone, since a disk that is not mounted
// looks the same as a disk that was emptied. A media that is monitored is
// kept even with no folder: it is waiting for its first download.
func (l *LibraryRescan) Rescan(ctx context.Context, request RescanRequest) (RescanReport, error) {
	report := RescanReport{Applied: request.Apply}
	r := &rescan{
		request: request, report: &report, roots: map[int64]*rescanRoot{},
		claimed: map[rescanFolder]bool{}, claimedVideos: map[rescanFolder]bool{}, linked: map[int64]int{},
	}

	folders, err := l.folders.List(ctx)
	if err != nil {
		return report, fmt.Errorf("rescan: %w", err)
	}
	for _, folder := range folders {
		entries, err := l.disk.Entries(folder.Path)
		if err != nil || len(entries) == 0 {
			report.SkippedRoots = append(report.SkippedRoots, folder.Path)

			continue
		}
		videos, err := l.disk.Videos(folder.Path)
		if err != nil {
			report.SkippedRoots = append(report.SkippedRoots, folder.Path)

			continue
		}
		root := &rescanRoot{folder: folder}
		for _, entry := range entries {
			if importable(entry) {
				root.entries = append(root.entries, rescanEntry{name: entry.Name, dir: entry.Dir, read: readFolderName(entry.Name, entry.Dir)})
			}
		}
		for _, video := range videos {
			root.videos = append(root.videos, rescanEntry{name: video.Path, dir: false, read: readFolderName(video.Path, false)})
		}
		r.roots[folder.ID] = root
		report.RootsScanned++
	}

	var after int64
	for {
		page, err := l.store.ListMedia(ctx, "", "", after, rescanPageSize)
		if err != nil {
			return report, fmt.Errorf("rescan: %w", err)
		}
		for _, media := range page {
			after = media.ID
			report.MediaScanned++
			r.count(media.Kind, 1)
			if err := l.rescanMedia(ctx, r, media); err != nil {
				return report, err
			}
		}
		if len(page) < rescanPageSize {
			break
		}
	}

	if request.AddTitles {
		if err := l.addTitles(ctx, r); err != nil {
			return report, err
		}
	}

	for _, media := range r.orphans {
		report.MediaRemoved = append(report.MediaRemoved, RescanOrphan{MediaID: media.ID, Kind: media.Kind, Title: media.Title, Year: media.Year})
		r.count(media.Kind, -1)
		if request.Apply {
			if err := l.store.DeleteMedia(ctx, media.ID); err != nil {
				return report, fmt.Errorf("rescan: %w", err)
			}
		}
	}

	if request.Apply && l.afterwards != nil {
		l.afterwards()
	}

	return report, nil
}

// count adds to the titles of a kind the library holds once applied.
func (r *rescan) count(kind core.MediaKind, n int) {
	switch kind {
	case core.MediaKindMovie:
		r.report.Movies += n
	case core.MediaKindSeries:
		r.report.Series += n
	}
}

func (l *LibraryRescan) rescanMedia(ctx context.Context, r *rescan, media core.Media) error {
	// A file is only called gone under a root folder that was read.
	remaining := 0
	for _, file := range media.Files {
		root, readable := r.roots[file.RootFolderID]
		if !readable {
			remaining++

			continue
		}
		exists, err := l.disk.Exists(filepath.Join(root.folder.Path, filepath.FromSlash(file.Path)))
		if err != nil || exists {
			remaining++

			continue
		}
		r.report.FilesGone++
		if len(r.report.GoneExamples) < examples {
			r.report.GoneExamples = append(r.report.GoneExamples, RescanGone{MediaID: media.ID, Title: media.Title, Path: file.Path})
		}
		if r.request.Apply {
			if err := l.store.DeleteMediaFile(ctx, media.ID, file.ID); err != nil {
				return fmt.Errorf("rescan: %w", err)
			}
		}
	}

	folders, unread := l.locate(media, r.roots)
	for _, folder := range folders {
		if media.Kind == core.MediaKindMovie {
			r.claimedVideos[folder] = true
		} else {
			r.claimed[folder] = true
		}
	}
	if len(folders) > 0 {
		return l.link(ctx, r, media, folders)
	}
	if remaining == 0 && !media.Monitored && !unread {
		r.orphans = append(r.orphans, media)
	}

	return nil
}

// orderTrial is what reading the folders of a media by one order takes.
type orderTrial struct {
	group core.EpisodeGroup
	// files counts the files registered for units that have none, each
	// unit once whatever folder holds it.
	files     int
	conflicts int
	results   []folderTrial
}

// folderTrial is a dry run of the import of one folder.
type folderTrial struct {
	folder rescanFolder
	result FolderImportResult
	err    error
}

// link takes, for the units the media holds no file of, the files its
// folders hold. With apply false it only counts them.
//
// A series may be read by another episode group of the source than the
// one it is in, as TVDB numbers the seasons of an anime the source runs as
// one: the group is taken when it recognises more files, and reads every
// file the series holds as the episode it is held for.
func (l *LibraryRescan) link(ctx context.Context, r *rescan, media core.Media, folders []rescanFolder) error {
	if l.adopter == nil || !wantsFiles(media) {
		return nil
	}
	best := l.trial(ctx, media, folders, core.EpisodeGroup{ID: media.EpisodeGroupID})
	if media.Kind == core.MediaKindSeries && l.order != nil {
		baseline := best.conflicts
		for _, group := range media.EpisodeGroups {
			if group.ID == media.EpisodeGroupID {
				continue
			}
			if tried := l.trial(ctx, media, folders, group); tried.files > best.files && tried.conflicts <= baseline {
				best = tried
			}
		}
	}
	r.unmatched(media, best.results)
	if best.files == 0 {
		return nil
	}

	if r.request.Apply {
		if best.group.ID != media.EpisodeGroupID {
			if _, err := l.order.SetEpisodeOrder(ctx, media.ID, best.group.ID); err != nil {
				return fmt.Errorf("rescan: %w", err)
			}
		}
		for _, folder := range folders {
			request := FolderImport{RootFolderID: folder.rootID, Folder: folder.name, Kind: media.Kind, TMDBID: media.TMDBID}
			// A folder that cannot be read now is the business of the
			// health check; the rest of the library is still rescanned.
			_, _ = l.adopter.Import(ctx, request)
		}
	}
	r.addLinked(media, best.files, best.group)

	return nil
}

// trial reads the folders of a media by one order, without writing.
func (l *LibraryRescan) trial(ctx context.Context, media core.Media, folders []rescanFolder, group core.EpisodeGroup) orderTrial {
	trial := orderTrial{group: group}
	counted := map[int64]bool{}
	for _, folder := range folders {
		request := FolderImport{
			RootFolderID: folder.rootID, Folder: folder.name, Kind: media.Kind, TMDBID: media.TMDBID, DryRun: true, EpisodeGroupID: group.ID,
		}
		result, err := l.adopter.Import(ctx, request)
		trial.results = append(trial.results, folderTrial{folder: folder, result: result, err: err})
		trial.conflicts += result.Conflicts
		for _, registered := range result.Registered {
			fresh := false
			for _, unit := range registered.Units {
				fresh = fresh || !counted[unit.ID]
				counted[unit.ID] = true
			}
			if fresh || len(registered.Units) == 0 {
				trial.files++
			}
		}
	}

	return trial
}

// addLinked records files found for a media.
func (r *rescan) addLinked(media core.Media, files int, order core.EpisodeGroup) {
	r.report.FilesLinked += files
	if at, listed := r.linked[media.ID]; listed {
		r.report.MediaLinked[at].Files += files

		return
	}
	linked := RescanLinked{MediaID: media.ID, Kind: media.Kind, Title: media.Title, Files: files}
	if order.ID != media.EpisodeGroupID {
		linked.Order = order.Name
	}
	r.linked[media.ID] = len(r.report.MediaLinked)
	r.report.MediaLinked = append(r.report.MediaLinked, linked)
}

// unmatched records the folders of a media that hold videos none of its
// units are, or that could not be read.
func (r *rescan) unmatched(media core.Media, trials []folderTrial) {
	for _, trial := range trials {
		entry := RescanUnmatched{MediaID: media.ID, Kind: media.Kind, Title: media.Title, Folder: trial.folder.name}
		if trial.err != nil {
			entry.Error = trial.err.Error()
			r.report.MediaUnmatched = append(r.report.MediaUnmatched, entry)

			continue
		}
		for _, skipped := range trial.result.Skipped {
			if skipped.Reason != core.SkipNoUnit {
				continue
			}
			entry.Videos++
			if len(entry.Examples) < examples {
				example := trial.folder.name
				if media.Kind == core.MediaKindSeries {
					example += "/" + skipped.Path
				}
				entry.Examples = append(entry.Examples, example)
			}
		}
		if entry.Videos > 0 {
			r.report.MediaUnmatched = append(r.report.MediaUnmatched, entry)
		}
	}
}

// wantsFiles tells whether a film or an episode of the media has no file.
func wantsFiles(media core.Media) bool {
	held := map[int64]bool{}
	for _, file := range media.Files {
		held[file.UnitID] = true
	}
	for _, unit := range media.Units {
		if (unit.Kind == core.UnitKindMovie || unit.Kind == core.UnitKindEpisode) && !held[unit.ID] {
			return true
		}
	}

	return false
}

// locate finds the folders of a media under the root folders it lives in,
// which are those of its versions, or every one that was read when it has
// none: those it holds files in, and those named by one of its titles or
// carrying its identifier. unread tells that a root folder it could live
// in was not read, in which case nothing can be said of what is missing.
func (l *LibraryRescan) locate(media core.Media, roots map[int64]*rescanRoot) (folders []rescanFolder, unread bool) {
	var candidates []int64
	for _, version := range media.Versions {
		if version.RootFolderID != 0 && !slices.Contains(candidates, version.RootFolderID) {
			candidates = append(candidates, version.RootFolderID)
		}
	}
	if len(candidates) == 0 {
		for id := range roots {
			candidates = append(candidates, id)
		}
		slices.Sort(candidates)
	}

	titles := rescanTitles(media)
	for _, id := range candidates {
		root, readable := roots[id]
		if !readable {
			unread = true

			continue
		}
		if media.Kind == core.MediaKindMovie {
			holds := map[string]bool{}
			for _, file := range media.Files {
				if file.RootFolderID == id {
					holds[file.Path] = true
				}
			}
			for _, video := range root.videos {
				if holds[video.name] || l.names(media, titles, video) {
					folders = append(folders, rescanFolder{rootID: id, name: video.name})
				}
			}

			continue
		}
		holds := map[string]bool{}
		for _, file := range media.Files {
			if file.RootFolderID == id {
				holds[strings.SplitN(file.Path, "/", 2)[0]] = true
			}
		}
		for _, entry := range root.entries {
			if holds[entry.name] || l.names(media, titles, entry) {
				folders = append(folders, rescanFolder{rootID: id, name: entry.name})
			}
		}
	}

	return folders, unread
}

// names tells whether the name of an entry of a root folder is that of a
// media: its identifier, or one of its titles and, for a film, its year.
func (l *LibraryRescan) names(media core.Media, titles []string, entry rescanEntry) bool {
	if entry.read.tmdbID != 0 {
		return entry.read.tmdbID == media.TMDBID
	}
	if !slices.Contains(titles, squash(entry.read.title)) {
		return false
	}

	return media.Kind != core.MediaKindMovie || entry.read.year == 0 || media.Year == 0 || entry.read.year == media.Year
}

// rescanTitles lists the names a folder of the media may carry.
func rescanTitles(media core.Media) []string {
	var titles []string
	for _, name := range append([]string{media.Title, media.OriginalTitle}, append(slices.Clone(media.AlternativeTitles), media.Aliases...)...) {
		if squashed := squash(name); squashed != "" && !slices.Contains(titles, squashed) {
			titles = append(titles, squashed)
		}
	}

	return titles
}

// squash keeps the letters and digits of a title, in lower case, so that
// "BLUE LOCK" and "Blue.Lock" are the same.
func squash(title string) string {
	var b strings.Builder
	for _, r := range title {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(unicode.ToLower(r))
		}
	}

	return b.String()
}

// unclaimed is a folder or video file of a root folder no media was found
// in, and what identifying it gave.
type unclaimed struct {
	root  core.RootFolder
	entry rescanEntry
	kind  core.MediaKind
	// title is the one taken, when one is safe enough.
	title FolderCandidate
	exact bool
	// reason and likely say why none was, when none is.
	reason UnresolvedReason
	likely string
	err    error
}

// addTitles brings in the unclaimed series folders and film video files: each
// is identified at the metadata source, then given to the media of the
// library it is, or added as a title, or left for the import screen.
func (l *LibraryRescan) addTitles(ctx context.Context, r *rescan) error {
	if l.adopter == nil {
		return nil
	}
	pending := unclaimedEntries(r)

	// The lookups at the metadata source are network I/O: a few at a time.
	var (
		group sync.WaitGroup
		slots = make(chan struct{}, folderLookups)
	)
	for _, folder := range pending {
		group.Add(1)
		go func() {
			defer group.Done()
			slots <- struct{}{}
			defer func() { <-slots }()

			l.identify(ctx, folder)
		}()
	}
	group.Wait()

	// The folders of one title new to the library make one media.
	added := map[core.MediaKind]map[int64]int{core.MediaKindMovie: {}, core.MediaKindSeries: {}}
	for _, folder := range pending {
		path := rescanFolder{rootID: folder.root.ID, name: folder.entry.name}
		switch {
		case folder.reason != "":
			unresolved := RescanUnresolved{RootFolderID: folder.root.ID, Folder: folder.entry.name, Reason: folder.reason, Likely: folder.likely}
			if folder.err != nil {
				unresolved.Error = folder.err.Error()
			}
			r.report.FoldersUnresolved = append(r.report.FoldersUnresolved, unresolved)
		case folder.title.MediaID != 0:
			if err := l.claim(ctx, r, folder.title.MediaID, folder.kind, path); err != nil {
				return err
			}
		default:
			title := folder.title.Title
			at, known := added[title.Kind][title.TMDBID]
			if !known {
				at = len(r.report.TitlesAdded)
				added[title.Kind][title.TMDBID] = at
				r.report.TitlesAdded = append(r.report.TitlesAdded, RescanAdded{
					Kind: title.Kind, TMDBID: title.TMDBID, Title: title.Title, Year: releaseYear(title), Exact: folder.exact,
				})
				r.count(title.Kind, 1)
			}
			entry := &r.report.TitlesAdded[at]
			entry.Folders = append(entry.Folders, folder.entry.name)
			entry.Exact = entry.Exact || folder.exact
			if r.request.Apply {
				l.bringIn(ctx, r, entry, folder)
			}
		}
	}
	// A title that could not be added counts for nothing.
	kept := r.report.TitlesAdded[:0]
	for _, title := range r.report.TitlesAdded {
		if !r.request.Apply || title.MediaID != 0 {
			kept = append(kept, title)
		} else {
			r.count(title.Kind, -1)
		}
	}
	r.report.TitlesAdded = kept

	return nil
}

// unclaimedEntries lists the series folders and film video files no media
// claimed yet, according to what each root folder is set to hold.
func unclaimedEntries(r *rescan) []*unclaimed {
	var pending []*unclaimed
	for _, id := range sortedRoots(r.roots) {
		root := r.roots[id]
		switch {
		case len(root.folder.DefaultFor) == 1 && root.folder.DefaultFor[0] == core.MediaKindMovie:
			for _, video := range root.videos {
				if !r.claimedVideos[rescanFolder{rootID: id, name: video.name}] {
					pending = append(pending, &unclaimed{root: root.folder, entry: video, kind: core.MediaKindMovie})
				}
			}
		case len(root.folder.DefaultFor) == 1 && root.folder.DefaultFor[0] == core.MediaKindSeries:
			for _, entry := range root.entries {
				if !r.claimed[rescanFolder{rootID: id, name: entry.name}] {
					pending = append(pending, &unclaimed{root: root.folder, entry: entry, kind: core.MediaKindSeries})
				}
			}
		default:
			seriesDirs := map[string]bool{}
			for _, entry := range root.entries {
				if !entry.dir {
					continue
				}
				if r.claimed[rescanFolder{rootID: id, name: entry.name}] {
					seriesDirs[entry.name] = true

					continue
				}
				if hasSeriesVideos(root.videos, entry.name) {
					seriesDirs[entry.name] = true
					pending = append(pending, &unclaimed{root: root.folder, entry: entry, kind: core.MediaKindSeries})
				}
			}
			for _, video := range root.videos {
				if r.claimedVideos[rescanFolder{rootID: id, name: video.name}] {
					continue
				}
				if topDir, _, nested := strings.Cut(video.name, "/"); nested && seriesDirs[topDir] {
					continue
				}
				if isEpisodeVideoPath(video.name) {
					continue
				}
				pending = append(pending, &unclaimed{root: root.folder, entry: video, kind: core.MediaKindMovie})
			}
		}
	}

	return pending
}

func hasSeriesVideos(videos []rescanEntry, dirName string) bool {
	prefix := dirName + "/"
	for _, video := range videos {
		if strings.HasPrefix(video.name, prefix) && isEpisodeVideoPath(video.name[len(prefix):]) {
			return true
		}
	}

	return false
}

func isEpisodeVideoPath(rel string) bool {
	parts := strings.Split(rel, "/")
	for _, folder := range parts[:len(parts)-1] {
		if _, ok := core.FolderSeason(ReadReleaseName(folder)); ok {
			return true
		}
	}
	file := parts[len(parts)-1]
	info := ReadReleaseName(strings.TrimSuffix(file, path.Ext(file)))

	return len(info.Seasons) > 0 || len(info.Episodes) > 0 || len(info.Absolute) > 0
}

// identify tells which title an unclaimed folder or video file is.
func (l *LibraryRescan) identify(ctx context.Context, folder *unclaimed) {
	kinds := []core.MediaKind{folder.kind}
	if folder.kind == "" {
		kinds = folder.root.DefaultFor
		if len(kinds) != 1 {
			kinds = []core.MediaKind{core.MediaKindSeries, core.MediaKindMovie}
		}
	}

	var safe []unclaimed
	folder.reason = UnresolvedNotFound
	for _, kind := range kinds {
		found, err := l.adopter.Identify(ctx, kind, folder.entry.name, folder.entry.dir)
		if err != nil {
			folder.reason, folder.err = UnresolvedFailed, err

			return
		}
		if len(found.Candidates) == 0 {
			continue
		}
		first := found.Candidates[0]
		if folder.likely == "" {
			folder.likely, folder.reason = titleWithYear(first.Title), UnresolvedUncertain
		}
		if safeEnough(found) {
			safe = append(safe, unclaimed{title: first, exact: found.Exact})
		}
	}
	// Found as both kinds, the folder is told apart only by an exact one.
	if len(safe) == 2 {
		safe = slices.DeleteFunc(safe, func(u unclaimed) bool { return !u.exact })
	}
	if len(safe) == 1 {
		folder.title, folder.exact, folder.reason, folder.likely = safe[0].title, safe[0].exact, "", ""
	}
}

// safeEnough tells whether the likeliest title of a folder can be taken
// in a full import: it is exact, already in the library, released the year
// the name gives, or the only title found. A guess is still a guess: the
// report says which titles were not exact, and they are added unmonitored.
func safeEnough(folder ExistingFolder) bool {
	first := folder.Candidates[0]

	return folder.Exact || first.MediaID != 0 || len(folder.Candidates) == 1 ||
		folder.Year != 0 && releaseYear(first.Title) == folder.Year
}

// claim takes the files of a folder or video for the media of the library it
// was found to be.
func (l *LibraryRescan) claim(ctx context.Context, r *rescan, mediaID int64, kind core.MediaKind, folder rescanFolder) error {
	if kind == core.MediaKindMovie {
		r.claimedVideos[folder] = true
	} else {
		r.claimed[folder] = true
	}
	r.orphans = slices.DeleteFunc(r.orphans, func(media core.Media) bool { return media.ID == mediaID })
	media, err := l.store.Media(ctx, mediaID)
	if errors.Is(err, core.ErrMediaNotFound) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("rescan: %w", err)
	}

	return l.link(ctx, r, media, []rescanFolder{folder})
}

// bringIn adds a title new to the library with the files of one of its
// folders, or gives them to it when an earlier folder added it.
func (l *LibraryRescan) bringIn(ctx context.Context, r *rescan, title *RescanAdded, folder *unclaimed) {
	result, err := l.adopter.Import(ctx, FolderImport{
		RootFolderID: folder.root.ID, Folder: folder.entry.name, Kind: title.Kind, TMDBID: title.TMDBID, Monitoring: core.ImportMonitorNone,
	})
	if err != nil {
		r.report.FoldersUnresolved = append(r.report.FoldersUnresolved, RescanUnresolved{
			RootFolderID: folder.root.ID, Folder: folder.entry.name, Reason: UnresolvedFailed, Likely: titleWithYear(folder.title.Title), Error: err.Error(),
		})

		return
	}
	title.MediaID, title.Files = result.Media.ID, title.Files+len(result.Registered)
	r.unmatched(result.Media, []folderTrial{{folder: rescanFolder{rootID: folder.root.ID, name: folder.entry.name}, result: result}})
}

// sortedRoots returns the ids of the root folders that were read, in order.
func sortedRoots(roots map[int64]*rescanRoot) []int64 {
	ids := make([]int64, 0, len(roots))
	for id := range roots {
		ids = append(ids, id)
	}
	slices.Sort(ids)

	return ids
}

// releaseYear returns the year a title came out, or 0.
func releaseYear(title core.TitleMetadata) int {
	if title.ReleaseDate.IsZero() {
		return 0
	}

	return title.ReleaseDate.Year()
}

// titleWithYear writes a title as "Title (2019)".
func titleWithYear(title core.TitleMetadata) string {
	if year := releaseYear(title); year != 0 {
		return fmt.Sprintf("%s (%d)", title.Title, year)
	}

	return title.Title
}
