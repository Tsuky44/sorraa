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
}

// RenameDisk checks whether source and destination paths exist on disk.
type RenameDisk interface {
	Exists(path string) (bool, error)
}

// BulkFileRenamer moves files cleanly through the fileops journal and cleans up
// empty directories left behind.
type BulkFileRenamer interface {
	Rename(ctx context.Context, root, from, to string) error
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
	for _, i := range picked {
		// A stopped run renames nothing more: what is left stays ready.
		if ctx.Err() != nil {
			break
		}
		item := &items[i]
		track.renaming(*item)

		root := roots[item.RootFolderID]
		if err := r.files.Rename(fileCtx, root.Path, item.From, item.To); err != nil {
			item.Status = RenameFailed
			item.Reason = err.Error()
			report.Failed++
			r.logger.WarnContext(ctx, "bulk rename failed", "media_id", item.MediaID, "from", item.From, "to", item.To, "error", err)
			track.finished(*item)

			continue
		}
		if err := r.store.MoveMediaFiles(fileCtx, item.RootFolderID, item.From, item.To); err != nil {
			item.Status = RenameFailed
			item.Reason = err.Error()
			report.Failed++
			r.logger.WarnContext(ctx, "bulk rename not recorded", "media_id", item.MediaID, "from", item.From, "to", item.To, "error", err)
			track.finished(*item)

			continue
		}
		if err := r.files.PruneEmptyDirs(fileCtx, root.Path, item.From); err != nil {
			r.logger.WarnContext(ctx, "prune empty dirs after rename", "media_id", item.MediaID, "from", item.From, "error", err)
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

	if report.Renamed > 0 && r.afterwards != nil {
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
