package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
)

const maxRenameItems = 5000

// RenameStatus describes the verification state or outcome of one planned rename.
type RenameStatus string

// Rename statuses reported for each file in a library rename plan.
const (
	RenameReady    RenameStatus = "ready"
	RenameConflict RenameStatus = "conflict"
	RenameMissing  RenameStatus = "missing"
	RenameRenamed  RenameStatus = "renamed"
	RenameFailed   RenameStatus = "failed"
)

// RenameLibraryStore reads media, root folders, naming settings, and updates file paths.
type RenameLibraryStore interface {
	ListMedia(ctx context.Context, kind core.MediaKind, search string, afterID int64, limit int) ([]core.Media, error)
	Media(ctx context.Context, id int64) (core.Media, error)
	RootFolder(ctx context.Context, id int64) (core.RootFolder, error)
	MoveMediaFiles(ctx context.Context, rootFolderID int64, from, to string) error
	Setting(ctx context.Context, key string) (string, bool, error)
	// CountMediaFilesUnder returns how many files the library holds under
	// a folder of a root folder.
	CountMediaFilesUnder(ctx context.Context, rootFolderID int64, folder string) (int, error)
	// MoveMediaFolder records that a folder of a root folder and all the
	// files under it have another path.
	MoveMediaFolder(ctx context.Context, rootFolderID int64, from, to string) error
}

// RenameDisk checks whether source and destination paths exist on disk.
type RenameDisk interface {
	Exists(path string) (bool, error)
}

// BulkFileRenamer moves files and folders cleanly through the fileops journal
// and cleans up empty directories left behind.
type BulkFileRenamer interface {
	Rename(ctx context.Context, root, from, to string) error
	// RenameFolder moves a folder with all it holds (ADR 0081).
	RenameFolder(ctx context.Context, root, from, to string) error
	PruneEmptyDirs(ctx context.Context, root, relativeFile string) error
}

// RenameTarget identifies one verified file rename to apply.
type RenameTarget struct {
	RootFolderID int64
	From         string
}

// RenameRequest previews or applies bulk renaming across the library or one media.
type RenameRequest struct {
	Apply   bool
	Kind    core.MediaKind
	MediaID int64
	Targets []RenameTarget
	// Bulk marks the events of a rename asked by a run over the library,
	// told a person by the summary of that run (ADR 0076); a rename of the
	// whole library marks its own (ADR 0075).
	Bulk bool
}

// RenameItem is one file whose folder or filename differs from the current naming template.
type RenameItem struct {
	MediaID int64
	// UnitID is the first unit the file holds, the one its renaming is
	// told about; 0 when it holds none the media still has.
	UnitID     int64
	MediaKind  core.MediaKind
	MediaTitle string
	// Episodes is how many episodes the file holds; 0 for a film.
	Episodes     int
	RootFolderID int64
	RootPath     string
	From         string
	To           string
	Status       RenameStatus
	Reason       string
}

// RenameReport summarizes a preview or an applied bulk rename pass (EF-31, ADR 0037).
type RenameReport struct {
	Applied      bool
	Naming       core.NamingTemplates
	MediaScanned int
	FilesScanned int
	Unchanged    int
	Ready        int
	Conflicts    int
	Missing      int
	Renamed      int
	Failed       int
	Truncated    bool
	SkippedRoots []string
	Items        []RenameItem
}

// LibraryRenamer previews and applies configured naming templates across existing
// files of the library (EF-31, ADR 0037).
type LibraryRenamer struct {
	store      RenameLibraryStore
	disk       RenameDisk
	files      BulkFileRenamer
	afterwards func()
	logger     *slog.Logger
	// formats, when set, gives the custom formats a file name may carry
	// (the naming token "formats").
	formats FormatLister
	// events, when set, is told of each media whose files were renamed.
	events EventRecorder
	now    func() time.Time

	// The runs started in the background (ADR 0073): the latest, how many
	// since the service started, and what waits for them.
	mu     sync.Mutex
	latest *RenameRun
	runs   int64
	// stop cancels the latest run while it runs.
	stop    context.CancelFunc
	wg      sync.WaitGroup
	stopped <-chan struct{}
}

// WithEvents makes the renamer write a renamed event in the history of each
// media whose files it renamed (ADR 0043), dated by now.
func (r *LibraryRenamer) WithEvents(events EventRecorder, now func() time.Time) *LibraryRenamer {
	r.events, r.now = events, now

	return r
}

// WithFormats makes the renamer write the custom formats that ask for it in
// the names it works out, as an import does.
func (r *LibraryRenamer) WithFormats(formats FormatLister) *LibraryRenamer {
	r.formats = formats

	return r
}

// NewLibraryRenamer wires the bulk renamer to its ports.
func NewLibraryRenamer(
	store RenameLibraryStore, disk RenameDisk, files BulkFileRenamer, afterwards func(), logger *slog.Logger,
) *LibraryRenamer {
	return &LibraryRenamer{store: store, disk: disk, files: files, afterwards: afterwards, logger: logger}
}

type fileLocation struct {
	rootID int64
	path   string
}

// check refuses a request no run can follow.
func (req RenameRequest) check() error {
	if req.Kind != "" && !req.Kind.Valid() {
		return fmt.Errorf("%w: unknown kind %q", core.ErrInvalid, req.Kind)
	}
	if req.MediaID < 0 {
		return fmt.Errorf("%w: media id must be positive", core.ErrInvalid)
	}

	return nil
}

// Run computes a verified rename plan and, when Apply is true, executes the
// selected (or all ready) renames on disk and in the database.
func (r *LibraryRenamer) Run(ctx context.Context, req RenameRequest) (RenameReport, error) {
	return r.run(ctx, req, nil)
}

// run is Run telling track how far it has come; track may be nil. Once ctx
// is done, nothing more is read or checked, and no file is renamed any
// more: those left stay ready.
func (r *LibraryRenamer) run(ctx context.Context, req RenameRequest, track *renameTracker) (RenameReport, error) {
	if err := req.check(); err != nil {
		return RenameReport{}, err
	}

	naming, err := readNamingTemplates(ctx, r.store)
	if err != nil {
		return RenameReport{}, fmt.Errorf("rename library: %w", err)
	}
	if err := naming.Validate(); err != nil {
		return RenameReport{}, fmt.Errorf("rename library: %w", err)
	}

	report := RenameReport{Applied: req.Apply, Naming: naming}
	roots := map[int64]core.RootFolder{}
	skippedRoots := map[int64]bool{}

	var mediaList []core.Media
	if req.MediaID > 0 {
		m, err := r.store.Media(ctx, req.MediaID)
		if err != nil {
			return RenameReport{}, fmt.Errorf("rename library: %w", err)
		}
		mediaList = []core.Media{m}
	} else {
		var after int64
		for {
			page, err := r.store.ListMedia(ctx, req.Kind, "", after, rescanPageSize)
			if err != nil {
				return RenameReport{}, fmt.Errorf("rename library: %w", err)
			}
			mediaList = append(mediaList, page...)
			if len(page) < rescanPageSize {
				break
			}
			after = page[len(page)-1].ID
		}
	}

	var items []RenameItem
	var formats []core.CustomFormat
	if r.formats != nil {
		if formats, err = r.formats.CustomFormats(ctx); err != nil {
			return RenameReport{}, fmt.Errorf("rename library: custom formats: %w", err)
		}
	}
	track.step(RenameStepLibrary, len(mediaList))
	for _, media := range mediaList {
		if err := ctx.Err(); err != nil {
			return RenameReport{}, fmt.Errorf("rename library: %w", err)
		}
		report.MediaScanned++
		planned, err := r.planMedia(ctx, media, naming, formats, roots, skippedRoots, &report)
		if err != nil {
			return RenameReport{}, err
		}
		items = append(items, planned...)
		track.advance()
	}

	for rootID := range skippedRoots {
		if root, ok := roots[rootID]; ok && root.Path != "" {
			report.SkippedRoots = append(report.SkippedRoots, root.Path)
		}
	}
	slices.Sort(report.SkippedRoots)

	if err := r.verifyCollisions(ctx, items, roots, &report, track); err != nil {
		return RenameReport{}, err
	}

	if req.Apply {
		r.apply(ctx, items, roots, req, &report, track)
	}

	if len(items) > maxRenameItems {
		report.Truncated = true
		items = items[:maxRenameItems]
	}
	report.Items = items

	return report, nil
}

func (r *LibraryRenamer) planMedia(
	ctx context.Context, media core.Media, naming core.NamingTemplates, formats []core.CustomFormat,
	roots map[int64]core.RootFolder, skipped map[int64]bool, report *RenameReport,
) ([]RenameItem, error) {
	if len(media.Files) == 0 {
		return nil, nil
	}
	unitsByID := make(map[int64]core.Unit, len(media.Units))
	for _, u := range media.Units {
		unitsByID[u.ID] = u
	}

	// Group by physical file so multi-episode files stay a single rename.
	var locations []fileLocation
	grouped := map[fileLocation][]core.MediaFile{}
	for _, file := range media.Files {
		loc := fileLocation{rootID: file.RootFolderID, path: file.Path}
		if _, seen := grouped[loc]; !seen {
			locations = append(locations, loc)
		}
		grouped[loc] = append(grouped[loc], file)
	}

	var items []RenameItem
	for _, loc := range locations {
		files := grouped[loc]
		root, ok := roots[loc.rootID]
		if !ok {
			var err error
			root, err = r.store.RootFolder(ctx, loc.rootID)
			if err != nil {
				if errors.Is(err, core.ErrRootFolderNotFound) {
					skipped[loc.rootID] = true
					roots[loc.rootID] = core.RootFolder{ID: loc.rootID, Path: fmt.Sprintf("root#%d", loc.rootID)}

					continue
				}

				return nil, fmt.Errorf("rename library: %w", err)
			}
			roots[loc.rootID] = root
		}
		if skipped[loc.rootID] {
			continue
		}

		report.FilesScanned++
		primary := files[0]
		units := make([]core.Unit, 0, len(files))
		for _, f := range files {
			if u, found := unitsByID[f.UnitID]; found {
				units = append(units, u)
			}
		}
		slices.SortFunc(units, func(a, b core.Unit) int {
			if c := cmp.Compare(a.SeasonNumber, b.SeasonNumber); c != 0 {
				return c
			}
			if c := cmp.Compare(a.EpisodeNumber, b.EpisodeNumber); c != 0 {
				return c
			}

			return cmp.Compare(a.ID, b.ID)
		})

		facts := factsForExistingFile(primary)
		facts.Formats = filenameFormats(formats, primary)
		// A kind of media that is not renamed keeps its file names: only a
		// folder may change.
		facts.KeptName = facts.OriginalName
		var target string
		if media.Kind == core.MediaKindMovie {
			target = naming.MoviePath(media, facts)
		} else {
			target = naming.EpisodePath(media, units, facts)
		}
		if target == "" || target == primary.Path {
			report.Unchanged++

			continue
		}

		exists, err := r.disk.Exists(filepath.Join(root.Path, filepath.FromSlash(primary.Path)))
		if err != nil {
			skipped[loc.rootID] = true

			continue
		}

		var unitID int64
		if len(units) > 0 {
			unitID = units[0].ID
		}
		episodes := 0
		for _, u := range units {
			if u.Kind == core.UnitKindEpisode {
				episodes++
			}
		}
		item := RenameItem{
			MediaID:      media.ID,
			UnitID:       unitID,
			MediaKind:    media.Kind,
			MediaTitle:   media.Title,
			Episodes:     episodes,
			RootFolderID: loc.rootID,
			RootPath:     root.Path,
			From:         primary.Path,
			To:           target,
			Status:       RenameReady,
		}
		if !exists {
			item.Status = RenameMissing
			item.Reason = "source_missing"
		}
		items = append(items, item)
	}

	return items, nil
}

// filenameFormats names the custom formats the release of a file has that
// ask to be written in its name. A file whose release is not known keeps
// none.
func filenameFormats(formats []core.CustomFormat, file core.MediaFile) []string {
	if len(formats) == 0 || file.ReleaseName == "" {
		return nil
	}
	release := ReadReleaseName(file.ReleaseName)
	release.Size = file.Size

	return core.FilenameFormats(formats, release)
}

func factsForExistingFile(file core.MediaFile) core.FileFacts {
	base := strings.TrimSuffix(path.Base(file.Path), path.Ext(file.Path))
	parsed := ReadReleaseName(base)
	if file.ReleaseName != "" {
		relParsed := ReadReleaseName(file.ReleaseName)
		if parsed.Source == "" {
			parsed.Source = relParsed.Source
		}
		if parsed.Resolution == 0 {
			parsed.Resolution = relParsed.Resolution
		}
		if !parsed.Remux {
			parsed.Remux = relParsed.Remux
		}
		if parsed.VideoCodec == "" {
			parsed.VideoCodec = relParsed.VideoCodec
		}
		if parsed.AudioCodec == "" {
			parsed.AudioCodec, parsed.AudioChannels = relParsed.AudioCodec, relParsed.AudioChannels
		}
		if len(parsed.HDR) == 0 {
			parsed.HDR = relParsed.HDR
		}
		if parsed.Group == "" {
			parsed.Group = relParsed.Group
		}
		if parsed.Edition == "" {
			parsed.Edition = relParsed.Edition
		}
		if parsed.BitDepth == 0 {
			parsed.BitDepth = relParsed.BitDepth
		}
		parsed.Proper = parsed.Proper || relParsed.Proper
		parsed.Repack = parsed.Repack || relParsed.Repack
	}

	return core.FileFactsFrom(file, parsed, path.Ext(file.Path))
}

func (r *LibraryRenamer) verifyCollisions(
	ctx context.Context, items []RenameItem, roots map[int64]core.RootFolder, report *RenameReport, track *renameTracker,
) error {
	targetCounts := map[fileLocation]int{}
	for _, item := range items {
		if item.Status != RenameReady {
			continue
		}
		key := fileLocation{rootID: item.RootFolderID, path: strings.ToLower(item.To)}
		targetCounts[key]++
	}

	track.step(RenameStepCheck, len(items))
	for i := range items {
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("rename library: %w", err)
		}
		track.advance()
		item := &items[i]
		if item.Status == RenameMissing {
			report.Missing++

			continue
		}
		key := fileLocation{rootID: item.RootFolderID, path: strings.ToLower(item.To)}
		if targetCounts[key] > 1 {
			item.Status = RenameConflict
			item.Reason = "collision"
			report.Conflicts++

			continue
		}

		// Case-only self-rename is safe even when stat on destination succeeds.
		caseOnly := strings.EqualFold(item.From, item.To) && item.From != item.To
		if !caseOnly {
			root := roots[item.RootFolderID]
			exists, err := r.disk.Exists(filepath.Join(root.Path, filepath.FromSlash(item.To)))
			if err == nil && exists {
				item.Status = RenameConflict
				item.Reason = "destination_exists"
				report.Conflicts++

				continue
			}
		}

		report.Ready++
	}

	return nil
}

func (r *LibraryRenamer) apply(
	ctx context.Context, items []RenameItem, roots map[int64]core.RootFolder, req RenameRequest,
	report *RenameReport, track *renameTracker,
) {
	selected := map[fileLocation]bool{}
	renamed := map[int64][]core.RenamedFile{}
	var order []int64
	for _, t := range req.Targets {
		selected[fileLocation{rootID: t.RootFolderID, path: t.From}] = true
	}
	var picked []int
	for i, item := range items {
		if item.Status != RenameReady {
			continue
		}
		if len(req.Targets) > 0 && !selected[fileLocation{rootID: item.RootFolderID, path: item.From}] {
			continue
		}
		picked = append(picked, i)
	}

	track.step(RenameStepRename, len(picked))
	// A file begun is finished whatever happens to ctx: its move on disk
	// and in the library go together.
	fileCtx := context.WithoutCancel(ctx)
	// The folders that go whole first; the files then move from where they
	// are (ADR 0081).
	at, lost := r.moveFolders(ctx, items, picked, roots)
	for _, i := range picked {
		item := &items[i]
		from := at[i]
		if reason, ok := lost[i]; ok {
			item.From, item.Status, item.Reason = from, RenameFailed, reason
			report.Failed++
			track.finished(*item)

			continue
		}
		if from != item.To {
			// A stopped run renames nothing more: what is left stays
			// ready, from where it is now.
			if ctx.Err() != nil {
				item.From = from

				continue
			}
			track.renaming(*item)
			if !r.renameFile(ctx, fileCtx, item, roots[item.RootFolderID], from, report, track) {
				continue
			}
		}
		item.Status = RenameRenamed
		report.Renamed++
		if _, seen := renamed[item.MediaID]; !seen {
			order = append(order, item.MediaID)
		}
		renamed[item.MediaID] = append(renamed[item.MediaID], core.RenamedFile{UnitID: item.UnitID, From: item.From, To: item.To})
		r.logger.InfoContext(ctx, "file renamed by library rename", "media_id", item.MediaID, "from", item.From, "to", item.To)
		track.finished(*item)
	}

	if (report.Renamed > 0 || len(lost) > 0) && r.afterwards != nil {
		r.afterwards()
	}
	if r.events == nil {
		return
	}
	for _, mediaID := range order {
		event := renamedEvent(mediaID, renamed[mediaID], r.now())
		// A person is told a run over the library by its summary (ADR 0075,
		// 0076).
		event.Bulk = track.wholeLibrary() || req.Bulk
		if err := r.events.RecordEvent(context.WithoutCancel(ctx), event); err != nil {
			r.logger.WarnContext(ctx, "rename not recorded in the history", "media_id", mediaID, "error", err)
		}
	}
}

// renameFile moves the file of item, now at from, to where it goes, on the
// disk then in the library, and removes the folders it leaves empty. It
// reports whether the file was renamed; a file that was not is marked
// failed, from where it is.
func (r *LibraryRenamer) renameFile(
	ctx, fileCtx context.Context, item *RenameItem, root core.RootFolder, from string, report *RenameReport, track *renameTracker,
) bool {
	fail := func(message string, err error) bool {
		item.From, item.Status, item.Reason = from, RenameFailed, err.Error()
		report.Failed++
		r.logger.WarnContext(ctx, message, "media_id", item.MediaID, "from", from, "to", item.To, "error", err)
		track.finished(*item)

		return false
	}
	if err := r.files.Rename(fileCtx, root.Path, from, item.To); err != nil {
		return fail("bulk rename failed", err)
	}
	if err := r.store.MoveMediaFiles(fileCtx, item.RootFolderID, from, item.To); err != nil {
		return fail("bulk rename not recorded", err)
	}
	if err := r.files.PruneEmptyDirs(fileCtx, root.Path, from); err != nil {
		r.logger.WarnContext(ctx, "prune empty dirs after rename", "media_id", item.MediaID, "from", from, "error", err)
	}

	return true
}

// folderMove is a folder of a root folder a library rename gives another
// name whole, and the picked files under it.
type folderMove struct {
	rootID   int64
	from, to string
	files    []int
}

// moveFolders renames whole, before any file, each folder the picked files
// leave when all the library holds under it goes to one other folder that
// is not there (ADR 0081): the folder of the title first, then the folders
// under it. It returns where each picked file is now, and why the files of
// a folder moved on the disk but not in the library are lost to the run.
// Nothing is moved once ctx is done.
func (r *LibraryRenamer) moveFolders(
	ctx context.Context, items []RenameItem, picked []int, roots map[int64]core.RootFolder,
) (map[int]string, map[int]string) {
	at := make(map[int]string, len(picked))
	depth := 0
	for _, i := range picked {
		at[i] = items[i].From
		depth = max(depth, min(strings.Count(items[i].From, "/"), strings.Count(items[i].To, "/")))
	}
	lost := map[int]string{}
	for level := 1; level <= depth; level++ {
		for _, move := range folderMoves(items, picked, at, lost, level) {
			if ctx.Err() != nil {
				return at, lost
			}
			r.moveFolder(ctx, move, roots[move.rootID], at, lost)
		}
	}

	return at, lost
}

// folderMoves returns the folders at a depth the picked files may leave
// whole: each whose files all go under one other folder, the folders above
// being already those of where they go. A hidden folder (the trash) is
// never one.
func folderMoves(items []RenameItem, picked []int, at, lost map[int]string, level int) []folderMove {
	type folder struct {
		rootID int64
		path   string
	}
	moves := map[folder]*folderMove{}
	split := map[folder]bool{}
	var order []folder
	for _, i := range picked {
		if _, ok := lost[i]; ok {
			continue
		}
		from, to := strings.Split(at[i], "/"), strings.Split(items[i].To, "/")
		// The last part is the name of the file.
		if len(from) <= level || len(to) <= level || !slices.Equal(from[:level-1], to[:level-1]) {
			continue
		}
		key := folder{rootID: items[i].RootFolderID, path: strings.Join(from[:level], "/")}
		dest := strings.Join(to[:level], "/")
		move, seen := moves[key]
		if !seen {
			move = &folderMove{rootID: key.rootID, from: key.path, to: dest}
			moves[key] = move
			order = append(order, key)
		}
		if move.to != dest {
			split[key] = true
		}
		move.files = append(move.files, i)
	}

	var out []folderMove
	for _, key := range order {
		move := moves[key]
		if split[key] || move.from == move.to || hiddenPath(move.from) || hiddenPath(move.to) {
			continue
		}
		out = append(out, *move)
	}

	return out
}

// hiddenPath tells whether a part of a relative path is hidden.
func hiddenPath(rel string) bool {
	for part := range strings.SplitSeq(rel, "/") {
		if strings.HasPrefix(part, ".") {
			return true
		}
	}

	return false
}

// moveFolder renames a folder whole when the library holds nothing under
// it but the picked files, and records the new paths of its files. A
// folder that cannot go so is left to its files.
func (r *LibraryRenamer) moveFolder(ctx context.Context, move folderMove, root core.RootFolder, at, lost map[int]string) {
	// What is begun is finished whatever happens to ctx: the folder on the
	// disk and in the library go together.
	fileCtx := context.WithoutCancel(ctx)
	log := r.logger.With("root_folder_id", move.rootID, "from", move.from, "to", move.to)
	held, err := r.store.CountMediaFilesUnder(fileCtx, move.rootID, move.from)
	if err != nil {
		log.WarnContext(ctx, "folder left to its files", "error", err)

		return
	}
	// Something else of the library is there: it stays, and so does the
	// folder.
	if held != len(move.files) {
		return
	}
	if err := r.files.RenameFolder(fileCtx, root.Path, move.from, move.to); err != nil {
		log.InfoContext(ctx, "folder left to its files", "error", err)

		return
	}
	if err := r.store.MoveMediaFolder(fileCtx, move.rootID, move.from, move.to); err != nil {
		// The library still has the files where they were: so does the
		// disk once the folder is back.
		if back := r.files.RenameFolder(fileCtx, root.Path, move.to, move.from); back == nil {
			log.WarnContext(ctx, "folder rename not recorded, folder put back", "error", err)

			return
		}
		log.ErrorContext(ctx, "folder renamed on the disk, not in the library: rescan the library", "error", err)
		for _, i := range move.files {
			at[i] = move.to + strings.TrimPrefix(at[i], move.from)
			lost[i] = err.Error()
		}

		return
	}
	for _, i := range move.files {
		at[i] = move.to + strings.TrimPrefix(at[i], move.from)
	}
	log.InfoContext(ctx, "folder renamed by library rename", "files", len(move.files))
}
