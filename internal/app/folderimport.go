package app

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
)

// Page sizes of a listing of the folders of a root folder: each folder
// costs a question to the metadata source.
const (
	DefaultFolderPageSize = 20
	MaxFolderPageSize     = 50
)

const (
	// maxFolderCandidates bounds the titles proposed for one folder.
	maxFolderCandidates = 5
	// folderLookups is how many folders are looked up at the metadata
	// source at a time.
	folderLookups = 4
)

// FolderImportStore is the port to what bringing in the folders of a root
// folder reads and writes.
type FolderImportStore interface {
	RootFolder(ctx context.Context, id int64) (core.RootFolder, error)
	// MediaFolders returns the folders of a root folder the library holds
	// files in.
	MediaFolders(ctx context.Context, rootFolderID int64) ([]string, error)
	// MediaFilePaths returns up to limit paths of the files held under a
	// root folder, after the file given.
	MediaFilePaths(ctx context.Context, rootFolderID, afterID int64, limit int) ([]string, int64, error)
	// MediaIDByTMDB returns 0 for a title the library does not have.
	MediaIDByTMDB(ctx context.Context, kind core.MediaKind, tmdbID int64) (int64, error)
	CreateMedia(ctx context.Context, media core.Media) (core.Media, error)
	SetEpisodeOrder(ctx context.Context, mediaID int64, groupID string) error
	// AddEpisodeJoins records the joins the files of a folder show for
	// seasons that have none recorded (ADR 0080).
	AddEpisodeJoins(ctx context.Context, mediaID int64, joins []core.JoinedSeason) error
	SaveMediaFile(ctx context.Context, file core.MediaFile) (core.MediaFile, error)
	RecordEvent(ctx context.Context, event core.Event) error
}

// FolderLister is the port to what a folder holds. It returns an error
// wrapping fs.ErrNotExist when the folder is not there.
type FolderLister interface {
	Entries(path string) ([]core.FolderEntry, error)
	Videos(root string) ([]core.DownloadedFile, error)
}

// FileLister is the port to the files under a path: the file itself, or
// every file under the folder. It returns an error wrapping fs.ErrNotExist
// when nothing is there.
type FileLister interface {
	List(path string) ([]core.DownloadedFile, error)
}

// FolderCandidate is a title a folder may be.
type FolderCandidate struct {
	Title core.TitleMetadata
	// MediaID is the media of the library the title already is, or 0.
	MediaID int64
	// Preview is what importing the folder would bring the title the
	// library has (ADR 0079); nil for a title it does not have, or a folder
	// that could not be read.
	Preview *FolderPreview
}

// FolderPreview is what importing a folder would bring a title the library
// has: where the library keeps its files, the files of the folder that give
// it a film or episode it lacks, and those of what it holds already.
type FolderPreview struct {
	// MediaFolder is the folder most of the files of the title are in,
	// from its root folder; empty when the library holds none.
	MediaFolder string
	Brings      int
	Held        int
	// Skipped counts the videos of the folder read as no film or episode
	// of the title (samples, extras, names without one); SkippedFiles
	// shows the first of them, at most previewSkippedFiles.
	Skipped      int
	SkippedFiles []core.SkippedFile
}

// previewSkippedFiles is how many of the videos a preview leaves out it
// names: enough to tell what the folder holds.
const previewSkippedFiles = 3

// ExistingFolder is a folder of a root folder the library holds nothing
// of, and the titles it may be.
type ExistingFolder struct {
	// Name is the name of the folder, or of the video file when the film
	// is in no folder.
	Name string
	// Title and Year are what the name says; Year is 0 when it gives none.
	Title string
	Year  int
	// Candidates lists the titles the folder may be, the likeliest first.
	Candidates []FolderCandidate
	// Exact tells whether the first candidate can be taken without a look.
	Exact bool
}

// ExistingFolderPage is one page of the folders of a root folder.
type ExistingFolderPage struct {
	Items []ExistingFolder
	// Total is the number of unimported folders in the root folder.
	Total int
	// NextAfter is the cursor of the following page, or empty on the last
	// one.
	NextAfter string
}

// FolderImport asks for a folder of a root folder to be brought into the
// library as a title.
type FolderImport struct {
	RootFolderID int64
	// Folder is the name of the folder in its root folder.
	Folder string
	Kind   core.MediaKind
	TMDBID int64
	// Monitoring is what is done by itself for the media from then on;
	// nothing when empty.
	Monitoring core.ImportMonitoring
	// DryRun only tells what would be registered for a title the library
	// already has: nothing is written.
	DryRun bool
	// EpisodeGroupID reads the files as numbered by that episode group of
	// the title, whatever order the title is stored with; nothing is
	// changed about the order.
	EpisodeGroupID string
}

// RegisteredFile is a file of a folder the library now knows it holds.
type RegisteredFile struct {
	// Path is where the file is, from its root folder: it is left there.
	Path    string
	Units   []core.Unit
	Quality core.Quality
	Size    int64
}

// FolderImportResult is the outcome of bringing a folder into the library.
type FolderImportResult struct {
	Media core.Media
	// Created tells whether the title was added, or was in the library
	// already.
	Created    bool
	Registered []RegisteredFile
	Skipped    []core.SkippedFile
	// Conflicts counts the files of the folder the version holds that the
	// import reads as other units than those they are held for, or as
	// none: an order that renumbers what the library knows.
	Conflicts int
}

// FolderImporter is the use cases around the folders a root folder had
// before the library knew of them (EF-32): telling which titles they are,
// and taking them in where they are.
type FolderImporter struct {
	store    FolderImportStore
	folders  FolderLister
	files    FileLister
	metadata MetadataProvider
	media    MediaReader
	profiles ProfileReader
	formats  FormatLister
	now      func() time.Time
	logger   *slog.Logger

	// runs is the import of existing folders under way, told a person by
	// its summary (ADR 0078).
	runs existingImports
}

// NewFolderImporter wires the use cases to their ports.
func NewFolderImporter(
	store FolderImportStore, folders FolderLister, files FileLister, metadata MetadataProvider, media MediaReader,
	profiles ProfileReader, formats FormatLister, now func() time.Time, logger *slog.Logger,
) *FolderImporter {
	return &FolderImporter{
		store: store, folders: folders, files: files, metadata: metadata, media: media, profiles: profiles, formats: formats,
		now: now, logger: logger,
	}
}

// Folders returns the page that follows after of the unimported items of a
// root folder, by name, each with the titles of the given kind it may be:
// video files (anywhere under the root folder, skipping extras and samples)
// for films, and top-level folders for series. A limit of 0 means the
// default page size.
func (f *FolderImporter) Folders(ctx context.Context, rootFolderID int64, kind core.MediaKind, after string, limit int) (ExistingFolderPage, error) {
	if !kind.Valid() {
		return ExistingFolderPage{}, fmt.Errorf("%w: unknown kind %q", core.ErrInvalid, kind)
	}
	switch {
	case limit == 0:
		limit = DefaultFolderPageSize
	case limit < 0 || limit > MaxFolderPageSize:
		return ExistingFolderPage{}, fmt.Errorf("%w: limit must be between 1 and %d, got %d", core.ErrInvalid, MaxFolderPageSize, limit)
	}

	root, err := f.store.RootFolder(ctx, rootFolderID)
	if err != nil {
		return ExistingFolderPage{}, fmt.Errorf("folders of root folder %d: %w", rootFolderID, err)
	}

	var names []string
	dirs := map[string]bool{}
	total := 0
	if kind == core.MediaKindMovie {
		// Looking at the disk happens outside any transaction.
		videos, err := f.folders.Videos(root.Path)
		if errors.Is(err, fs.ErrNotExist) {
			return ExistingFolderPage{}, fmt.Errorf("%w: %s", core.ErrFolderNotFound, root.Path)
		}
		if err != nil {
			return ExistingFolderPage{}, fmt.Errorf("folders of root folder %d: %w", rootFolderID, err)
		}
		known, err := knownFilePaths(ctx, f.store, rootFolderID)
		if err != nil {
			return ExistingFolderPage{}, fmt.Errorf("folders of root folder %d: %w", rootFolderID, err)
		}
		for _, video := range videos {
			if known[video.Path] {
				continue
			}
			total++
			if after != "" && video.Path <= after {
				continue
			}
			names = append(names, video.Path)
		}
	} else {
		// Looking at the disk happens outside any transaction.
		entries, err := f.folders.Entries(root.Path)
		if errors.Is(err, fs.ErrNotExist) {
			return ExistingFolderPage{}, fmt.Errorf("%w: %s", core.ErrFolderNotFound, root.Path)
		}
		if err != nil {
			return ExistingFolderPage{}, fmt.Errorf("folders of root folder %d: %w", rootFolderID, err)
		}
		known, err := f.store.MediaFolders(ctx, rootFolderID)
		if err != nil {
			return ExistingFolderPage{}, fmt.Errorf("folders of root folder %d: %w", rootFolderID, err)
		}
		for _, entry := range entries {
			if !importable(entry) || slices.Contains(known, entry.Name) {
				continue
			}
			if entry.Dir {
				held, err := f.holdsVideo(filepath.Join(root.Path, entry.Name))
				if err != nil {
					return ExistingFolderPage{}, fmt.Errorf("folders of root folder %d: %w", rootFolderID, err)
				}
				if !held {
					continue
				}
			}
			total++
			if after != "" && entry.Name <= after {
				continue
			}
			names = append(names, entry.Name)
			dirs[entry.Name] = entry.Dir
		}
	}
	slices.Sort(names)

	page := ExistingFolderPage{Total: total}
	if len(names) > limit {
		names = names[:limit]
		page.NextAfter = names[limit-1]
	}
	page.Items = make([]ExistingFolder, len(names))

	// The lookups at the metadata source are network I/O: a few at a time.
	var (
		group  sync.WaitGroup
		slots  = make(chan struct{}, folderLookups)
		failed = make([]error, len(names))
	)
	for i, name := range names {
		group.Add(1)
		go func() {
			defer group.Done()
			slots <- struct{}{}
			defer func() { <-slots }()

			page.Items[i], failed[i] = f.propose(ctx, kind, name, dirs[name])
			if failed[i] == nil {
				f.preview(ctx, rootFolderID, kind, &page.Items[i])
			}
		}()
	}
	group.Wait()
	if err := errors.Join(failed...); err != nil {
		return ExistingFolderPage{}, fmt.Errorf("folders of root folder %d: %w", rootFolderID, err)
	}

	return page, nil
}

// knownFilePaths returns the set of file paths held under a root folder.
func knownFilePaths(ctx context.Context, store FolderImportStore, rootFolderID int64) (map[string]bool, error) {
	known := map[string]bool{}
	var after int64
	for checked := 0; checked < maxFilesChecked; {
		paths, last, err := store.MediaFilePaths(ctx, rootFolderID, after, filePathsBatch)
		if err != nil {
			return nil, err
		}
		for _, p := range paths {
			known[p] = true
		}
		checked += len(paths)
		if len(paths) < filePathsBatch {
			break
		}
		after = last
	}

	return known, nil
}

// holdsVideo tells whether a folder holds a video that may be an episode:
// one left only with what a rename leaves behind (chapters, artwork, .nfo)
// has nothing to import. A folder gone in between holds none.
func (f *FolderImporter) holdsVideo(folder string) (bool, error) {
	videos, err := f.folders.Videos(folder)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}

	return len(videos) > 0, nil
}

// importable tells what of a root folder may be a title: a folder, or a
// video file, that is not hidden or a known system/NAS directory.
func importable(entry core.FolderEntry) bool {
	if strings.HasPrefix(entry.Name, ".") {
		return false
	}
	if entry.Dir {
		return !core.IsIgnoredDir(entry.Name)
	}

	return core.IsVideoFile(entry.Name)
}

// propose returns a folder with the titles it may be.
func (f *FolderImporter) propose(ctx context.Context, kind core.MediaKind, name string, dir bool) (ExistingFolder, error) {
	read := readFolderName(name, dir)
	folder := ExistingFolder{Name: name, Title: read.title, Year: read.year, Candidates: []FolderCandidate{}}

	var ranked []core.TitleMetadata
	if read.title != "" {
		found, err := f.metadata.Search(ctx, kind, read.title)
		if err != nil {
			return ExistingFolder{}, fmt.Errorf("folder %q: %w", name, err)
		}
		ranked, folder.Exact = core.RankTitles(found, read.title, read.year)
		// "Blade Runner 2049": what reads as a year may be of the title.
		if !folder.Exact && read.year != 0 {
			dated := read.title + " " + strconv.Itoa(read.year)
			found, err := f.metadata.Search(ctx, kind, dated)
			if err != nil {
				return ExistingFolder{}, fmt.Errorf("folder %q: %w", name, err)
			}
			if again, exact := core.RankTitles(found, dated, 0); exact {
				ranked, folder.Exact = again, true
				folder.Title, folder.Year = dated, 0
			}
		}
		// "Matrix, The": move trailing article back to the front.
		if !folder.Exact {
			if uninverted, ok := uninvertArticle(read.title); ok {
				found, err := f.metadata.Search(ctx, kind, uninverted)
				if err != nil {
					return ExistingFolder{}, fmt.Errorf("folder %q: %w", name, err)
				}
				if again, exact := core.RankTitles(found, uninverted, read.year); exact || (len(ranked) == 0 && len(again) > 0) {
					ranked, folder.Exact = again, exact
					folder.Title = uninverted
				}
			}
		}
	}
	// An identifier written in the name says which title it is.
	tmdbID := read.tmdbID
	if tmdbID == 0 && (read.imdbID != "" || (kind == core.MediaKindSeries && read.tvdbID != 0)) {
		resolved, err := f.metadata.Resolve(ctx, kind, core.TitleRef{IMDBID: read.imdbID, TVDBID: read.tvdbID})
		if err != nil && !errors.Is(err, core.ErrTitleNotFound) {
			return ExistingFolder{}, fmt.Errorf("folder %q: %w", name, err)
		}
		if err == nil {
			tmdbID = resolved
		}
	}
	if tmdbID != 0 {
		var pinned bool
		var err error
		ranked, pinned, err = f.pinTMDBID(ctx, kind, ranked, tmdbID)
		if err != nil {
			return ExistingFolder{}, fmt.Errorf("folder %q: %w", name, err)
		}
		folder.Exact = folder.Exact || pinned
	}

	if len(ranked) > maxFolderCandidates {
		ranked = ranked[:maxFolderCandidates]
	}
	for _, title := range ranked {
		mediaID, err := f.store.MediaIDByTMDB(ctx, kind, title.TMDBID)
		if err != nil {
			return ExistingFolder{}, fmt.Errorf("folder %q: %w", name, err)
		}
		folder.Candidates = append(folder.Candidates, FolderCandidate{Title: title, MediaID: mediaID})
	}

	return folder, nil
}

// preview tells, for each title of a folder the library has, what importing
// the folder would bring it (ADR 0079). A folder that cannot be read is
// told nothing of: it is still listed.
func (f *FolderImporter) preview(ctx context.Context, rootFolderID int64, kind core.MediaKind, folder *ExistingFolder) {
	for i := range folder.Candidates {
		candidate := &folder.Candidates[i]
		if candidate.MediaID == 0 {
			continue
		}
		result, err := f.Import(ctx, FolderImport{RootFolderID: rootFolderID, Folder: folder.Name, Kind: kind, TMDBID: candidate.Title.TMDBID, DryRun: true})
		if err != nil {
			f.logger.DebugContext(ctx, "folder not previewed", "folder", folder.Name, "error", err)

			continue
		}
		preview := FolderPreview{MediaFolder: mediaFolderOf(result.Media), Brings: len(result.Registered)}
		for _, skipped := range result.Skipped {
			switch skipped.Reason {
			case core.SkipHeld:
				preview.Held++
			case core.SkipNotVideo:
				// What a folder holds beside its videos (.nfo, subtitles) says nothing.
			default:
				preview.Skipped++
				if len(preview.SkippedFiles) < previewSkippedFiles {
					preview.SkippedFiles = append(preview.SkippedFiles, skipped)
				}
			}
		}
		candidate.Preview = &preview
	}
}

// mediaFolderOf is the folder most of the files of a media are in, from
// their root folder: the folder of the series, the folder of the film or,
// for a film in no folder, its file. Empty for a media with no file.
func mediaFolderOf(media core.Media) string {
	counts := map[string]int{}
	best := ""
	for _, file := range media.Files {
		place := file.Path
		if media.Kind == core.MediaKindSeries {
			place, _, _ = strings.Cut(file.Path, "/")
		} else if dir := path.Dir(file.Path); dir != "." {
			place = dir
		}
		counts[place]++
		if counts[place] > counts[best] || counts[place] == counts[best] && place < best {
			best = place
		}
	}

	return best
}

func (f *FolderImporter) pinTMDBID(ctx context.Context, kind core.MediaKind, ranked []core.TitleMetadata, tmdbID int64) ([]core.TitleMetadata, bool, error) {
	if at := slices.IndexFunc(ranked, func(title core.TitleMetadata) bool { return title.TMDBID == tmdbID }); at >= 0 {
		title := ranked[at]

		return slices.Insert(slices.Delete(ranked, at, at+1), 0, title), true, nil
	}
	title, err := f.metadata.Title(ctx, kind, tmdbID)
	if errors.Is(err, core.ErrTitleNotFound) {
		return ranked, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	title.Seasons = nil

	return slices.Insert(ranked, 0, title), true, nil
}

// folderName is what the name of a folder says of the title it holds.
type folderName struct {
	title string
	year  int
	// tmdbID, imdbID and tvdbID are identifiers written in the name, as in
	// "Alien (1979) [tmdb-348]" or "Breaking Bad {tvdb-81189}".
	tmdbID int64
	imdbID string
	tvdbID int64
}

var (
	// tmdbTag, imdbTag and tvdbTag are how media servers have external
	// identifiers written in the name of a folder.
	tmdbTag    = regexp.MustCompile(`(?i)[\[{(]\s*tmdb(?:id)?\s*[-=: ]\s*(\d+)\s*[\]})]`)
	imdbTag    = regexp.MustCompile(`(?i)[\[{(]\s*imdb(?:id)?\s*[-=: ]\s*(tt\d+)\s*[\]})]`)
	tvdbTag    = regexp.MustCompile(`(?i)[\[{(]\s*tvdb(?:id)?\s*[-=: ]\s*(\d+)\s*[\]})]`)
	braceTag   = regexp.MustCompile(`\{[^{}]*\}`)
	bracketTag = regexp.MustCompile(`\[[^\[\]]*\]`)
)

// readFolderName reads the name of a folder, or of a video file when dir
// is false (using its base name without extension).
func readFolderName(name string, dir bool) folderName {
	if !dir {
		base := path.Base(name)
		name = strings.TrimSuffix(base, path.Ext(base))
	}

	var read folderName
	if tag := tmdbTag.FindStringSubmatch(name); tag != nil {
		read.tmdbID, _ = strconv.ParseInt(tag[1], 10, 64)
		name = tmdbTag.ReplaceAllString(name, " ")
	}
	if tag := imdbTag.FindStringSubmatch(name); tag != nil {
		read.imdbID = strings.ToLower(tag[1])
		name = imdbTag.ReplaceAllString(name, " ")
	}
	if tag := tvdbTag.FindStringSubmatch(name); tag != nil {
		read.tvdbID, _ = strconv.ParseInt(tag[1], 10, 64)
		name = tvdbTag.ReplaceAllString(name, " ")
	}
	name = strings.TrimSpace(braceTag.ReplaceAllString(name, " "))
	if stripped := strings.TrimSpace(bracketTag.ReplaceAllString(name, " ")); stripped != "" {
		name = stripped
	}

	info := ReadReleaseName(name)
	read.title, read.year = info.Title, info.Year

	return read
}

var invertedArticles = []string{"the", "a", "an", "le", "la", "les"}

// uninvertArticle turns "Matrix, The" into "The Matrix".
func uninvertArticle(title string) (string, bool) {
	comma := strings.LastIndex(title, ",")
	if comma <= 0 {
		return "", false
	}
	article := strings.TrimSpace(title[comma+1:])
	rest := strings.TrimSpace(title[:comma])
	if rest == "" || !slices.Contains(invertedArticles, strings.ToLower(article)) {
		return "", false
	}

	return article + " " + rest, true
}

// Import brings a folder of a root folder into the library as the title
// given: the title is added, kept in that root folder, and each video of
// the folder that is the film or an episode of it becomes the file the
// library holds, where it is and under the name it has. Nothing is moved,
// renamed or deleted.
//
// A title the library already has takes the files of the folder for the
// units it holds none of, and keeps its monitoring. It returns
// core.ErrFolderNotFound for a folder that is not in the root folder.
func (f *FolderImporter) Import(ctx context.Context, request FolderImport) (FolderImportResult, error) {
	if request.Monitoring == "" {
		request.Monitoring = core.ImportMonitorNone
	}
	switch {
	case !request.Kind.Valid():
		return FolderImportResult{}, fmt.Errorf("%w: unknown kind %q", core.ErrInvalid, request.Kind)
	case request.TMDBID <= 0:
		return FolderImportResult{}, fmt.Errorf("%w: TMDb id must be positive, got %d", core.ErrInvalid, request.TMDBID)
	case !request.Monitoring.Valid():
		return FolderImportResult{}, fmt.Errorf("%w: unknown monitoring %q", core.ErrInvalid, request.Monitoring)
	case request.Kind == core.MediaKindSeries && (strings.ContainsAny(request.Folder, `/\`) || !importable(core.FolderEntry{Name: request.Folder, Dir: true}) || !filepath.IsLocal(request.Folder)):
		return FolderImportResult{}, fmt.Errorf("%w: %q is not the name of a folder of a root folder", core.ErrInvalid, request.Folder)
	case request.Kind == core.MediaKindMovie && !validMovieFilePath(request.Folder):
		return FolderImportResult{}, fmt.Errorf("%w: %q is not a video file of a root folder", core.ErrInvalid, request.Folder)
	}

	root, err := f.store.RootFolder(ctx, request.RootFolderID)
	if err != nil {
		return FolderImportResult{}, fmt.Errorf("import folder %q: %w", request.Folder, err)
	}
	location := filepath.Join(root.Path, filepath.FromSlash(request.Folder))
	listed, err := f.files.List(location)
	if errors.Is(err, fs.ErrNotExist) {
		return FolderImportResult{}, fmt.Errorf("%w: %s", core.ErrFolderNotFound, location)
	}
	if err != nil {
		return FolderImportResult{}, fmt.Errorf("import folder %q: %w", request.Folder, err)
	}
	if request.Kind == core.MediaKindMovie && (len(listed) != 1 || listed[0].Source != location) {
		return FolderImportResult{}, fmt.Errorf("%w: %q is not a video file", core.ErrInvalid, request.Folder)
	}
	candidates := candidateFiles(listed)
	// A film is always a single video file; a series may be a folder or a single file.
	loose := len(listed) == 1 && listed[0].Source == location
	rawName := request.Folder
	if loose {
		base := path.Base(rawName)
		rawName = strings.TrimSuffix(base, path.Ext(base))
	}
	named := ReadReleaseName(rawName)

	result := FolderImportResult{}
	mediaID, err := f.store.MediaIDByTMDB(ctx, request.Kind, request.TMDBID)
	if err != nil {
		return FolderImportResult{}, fmt.Errorf("import folder %q: %w", request.Folder, err)
	}
	if mediaID == 0 && request.DryRun {
		return result, nil
	}
	if mediaID == 0 {
		// The metadata lookup is network I/O: it runs before, never
		// inside, the write transaction.
		meta, err := f.metadata.Title(ctx, request.Kind, request.TMDBID)
		if err != nil {
			return FolderImportResult{}, fmt.Errorf("import folder %q: %w", request.Folder, err)
		}
		media, err := core.NewMedia(meta, f.now())
		if err != nil {
			return FolderImportResult{}, fmt.Errorf("import folder %q: %w", request.Folder, err)
		}
		for i := range media.Versions {
			media.Versions[i].RootFolderID = root.ID
		}
		if request.EpisodeGroupID != "" {
			media.EpisodeGroupID = request.EpisodeGroupID
		} else if best := bestFolderEpisodeGroup(media, named, candidates); best != "" {
			media.EpisodeGroupID = best
		}
		// What is monitored depends on what the folder holds: the media
		// is stored as it will stay, so that nothing is looked for in
		// between.
		matches, _ := core.MatchFiles(media, 0, named, candidates)
		var held []core.Unit
		for _, match := range matches {
			held = append(held, match.Units...)
		}
		created, err := f.store.CreateMedia(ctx, media.MonitoredAs(request.Monitoring, held))
		if err != nil {
			return FolderImportResult{}, fmt.Errorf("import folder %q: %w", request.Folder, err)
		}
		if media.EpisodeGroupID != "" {
			if err := f.store.SetEpisodeOrder(ctx, created.ID, media.EpisodeGroupID); err != nil {
				return FolderImportResult{}, fmt.Errorf("import folder %q: %w", request.Folder, err)
			}
		}
		mediaID, result.Created = created.ID, true
	}

	media, err := f.media.Media(ctx, mediaID)
	if err != nil {
		return FolderImportResult{}, fmt.Errorf("import folder %q: %w", request.Folder, err)
	}
	if len(media.Versions) == 0 {
		return FolderImportResult{}, fmt.Errorf("import folder %q: media %d has no version", request.Folder, mediaID)
	}
	if request.EpisodeGroupID != "" {
		media.EpisodeGroupID = request.EpisodeGroupID
	}
	version := media.Versions[0]
	target, err := scoreTarget(ctx, f.profiles, f.formats, version, media)
	if err != nil {
		return FolderImportResult{}, fmt.Errorf("import folder %q: %w", request.Folder, err)
	}

	// A folder that shows its releases join episodes is read by that join;
	// the import records it, a dry run only reads by it (ADR 0080).
	if joins := core.JoinsRead(media, named, candidates); len(joins) > 0 && !request.DryRun {
		if err := f.store.AddEpisodeJoins(ctx, media.ID, joins); err != nil {
			return FolderImportResult{}, fmt.Errorf("import folder %q: %w", request.Folder, err)
		}
		media.Joins = append(media.Joins, joins...)
	}
	matches, skipped := core.MatchFiles(media, 0, named, candidates)
	result.Skipped = skipped
	held := heldIn(media, version.ID, root.ID, request.Folder, loose)
	for _, match := range matches {
		relative := request.Folder
		if !loose {
			relative += "/" + match.File.Path
		}
		if units, known := held[relative]; known {
			if !sameUnits(units, match.Units) {
				result.Conflicts++
			}
			delete(held, relative)
		}
		if request.DryRun {
			var wanted []core.Unit
			for _, unit := range match.Units {
				if _, held := media.FileOf(unit.ID, version.ID); !held {
					wanted = append(wanted, unit)
				}
			}
			if len(wanted) > 0 {
				result.Registered = append(result.Registered, RegisteredFile{Path: relative, Units: wanted})
			} else {
				// As the import would: what the version holds is left.
				result.Skipped = append(result.Skipped, core.SkippedFile{Path: match.File.Path, Reason: core.SkipHeld})
			}

			continue
		}
		registered, err := f.register(ctx, media, version, root, target, named, match, relative, true)
		if err != nil {
			return FolderImportResult{}, fmt.Errorf("import folder %q: %w", request.Folder, err)
		}
		if len(registered.Units) == 0 {
			result.Skipped = append(result.Skipped, core.SkippedFile{Path: match.File.Path, Reason: core.SkipHeld})

			continue
		}
		result.Registered = append(result.Registered, registered)
	}
	// What the version holds there and the import read as nothing.
	result.Conflicts += len(held)

	if result.Media, err = f.media.Media(ctx, mediaID); err != nil {
		return FolderImportResult{}, fmt.Errorf("import folder %q: %w", request.Folder, err)
	}
	if request.DryRun {
		return result, nil
	}
	f.logger.InfoContext(ctx, "folder imported", "media_id", mediaID, "root_folder_id", root.ID, "folder", request.Folder,
		"files", len(result.Registered), "skipped", len(result.Skipped), "monitoring", string(request.Monitoring))
	f.noteImport(ctx, result)

	return result, nil
}

// Identify tells which titles of a kind a folder of a root folder may be,
// as the import screen proposes them; dir is false for a film in no folder.
func (f *FolderImporter) Identify(ctx context.Context, kind core.MediaKind, name string, dir bool) (ExistingFolder, error) {
	return f.propose(ctx, kind, name, dir)
}

// validMovieFilePath checks that rel is a local slash-separated relative path
// to a library video file, outside hidden, system and extra directories.
func validMovieFilePath(rel string) bool {
	if rel == "" || strings.Contains(rel, `\`) || !filepath.IsLocal(filepath.FromSlash(rel)) || !core.IsVideoFile(rel) {
		return false
	}
	parts := strings.Split(rel, "/")
	for i, part := range parts {
		if part == "" || strings.HasPrefix(part, ".") || core.IsIgnoredDir(part) {
			return false
		}
		if i < len(parts)-1 && core.IsExtraDir(part) {
			return false
		}
	}

	return true
}

// bestFolderEpisodeGroup picks an alternate episode group of a new series when
// it recognises strictly more files of the folder than the aired order.
func bestFolderEpisodeGroup(media core.Media, named core.ReleaseInfo, candidates []core.CandidateFile) string {
	if media.Kind != core.MediaKindSeries || len(media.EpisodeGroups) == 0 {
		return ""
	}
	airedMatches, _ := core.MatchFiles(media, 0, named, candidates)
	bestCount := len(airedMatches)
	bestID := ""
	for _, group := range media.EpisodeGroups {
		probe := media
		probe.EpisodeGroupID = group.ID
		matches, _ := core.MatchFiles(probe, 0, named, candidates)
		if len(matches) > bestCount {
			bestCount = len(matches)
			bestID = group.ID
		}
	}

	return bestID
}

// heldIn returns the files a version holds in a folder of a root folder,
// by their path from the root folder, with the units each is held for.
func heldIn(media core.Media, versionID, rootID int64, folder string, loose bool) map[string][]int64 {
	held := map[string][]int64{}
	for _, file := range media.Files {
		inFolder := file.Path == folder || !loose && strings.HasPrefix(file.Path, folder+"/")
		if file.VersionID == versionID && file.RootFolderID == rootID && inFolder {
			held[file.Path] = append(held[file.Path], file.UnitID)
		}
	}

	return held
}

// sameUnits tells whether units are those ids, in any order.
func sameUnits(ids []int64, units []core.Unit) bool {
	if len(ids) != len(units) {
		return false
	}
	for _, unit := range units {
		if !slices.Contains(ids, unit.ID) {
			return false
		}
	}

	return true
}

// register records a file of a folder as what the version holds for the
// units it is, those the version holds another file of left as they are.
// bulk marks its event as one of an import of existing folders (ADR 0078).
func (f *FolderImporter) register(
	ctx context.Context, media core.Media, version core.Version, root core.RootFolder, target core.Target, named core.ReleaseInfo,
	match core.FileMatch, relative string, bulk bool,
) (RegisteredFile, error) {
	// What the file says of itself counts; what it is silent about is
	// what its folder says. Its size is its own (ADR 0059).
	info := match.File.Info
	info.Size = match.File.Size
	if info.Quality() == core.QualityUnknown {
		info.Source, info.Resolution, info.Remux, info.Light = named.Source, named.Resolution, named.Remux, named.Light
	}
	if len(info.Languages) == 0 {
		info.Languages = named.Languages
	}
	if len(info.SubtitleLanguages) == 0 {
		info.SubtitleLanguages = named.SubtitleLanguages
	}
	info.Revision = max(info.Revision, 1)

	registered := RegisteredFile{Path: relative, Quality: info.Quality(), Size: match.File.Size}
	score := core.Decide(target, info).FormatScore
	for _, unit := range match.Units {
		if held, found := media.FileOf(unit.ID, version.ID); found && (held.RootFolderID != root.ID || held.Path != relative) {
			continue
		}
		_, err := f.store.SaveMediaFile(ctx, core.MediaFile{
			SubtitleLanguages: info.SubtitleLanguages,
			MediaID:           media.ID, UnitID: unit.ID, VersionID: version.ID, RootFolderID: root.ID, Path: relative, Size: match.File.Size,
			Quality: info.Quality(), Revision: info.Revision, Languages: info.Languages, FormatScore: score, ImportedAt: f.now(),
		})
		if err != nil {
			return RegisteredFile{}, err
		}
		registered.Units = append(registered.Units, unit)
	}
	if len(registered.Units) == 0 {
		return registered, nil
	}

	// Failing to write the history never undoes what happened. bulk marks
	// a file of an import of existing folders, told a person by its summary
	// (ADR 0078).
	event := core.Event{
		MediaID: media.ID, UnitID: registered.Units[0].ID, Kind: core.EventImported, Quality: registered.Quality, Message: relative, At: f.now(),
		Bulk: bulk,
	}
	if err := f.store.RecordEvent(context.WithoutCancel(ctx), event); err != nil {
		f.logger.WarnContext(ctx, "event not recorded", "media_id", media.ID, "kind", string(event.Kind), "error", err)
	}

	return registered, nil
}

// read tells which units of a media the video at location is, as the name
// of the video says. It returns an error wrapping core.ErrInvalid for
// what is not one video, or one that is no film or episode of the media.
func (f *FolderImporter) read(media core.Media, location string) (core.ReleaseInfo, core.FileMatch, error) {
	listed, err := f.files.List(location)
	if err != nil {
		return core.ReleaseInfo{}, core.FileMatch{}, err
	}
	if len(listed) != 1 || listed[0].Source != location {
		return core.ReleaseInfo{}, core.FileMatch{}, fmt.Errorf("%w: %q is not a video file", core.ErrInvalid, filepath.Base(location))
	}
	base := filepath.Base(location)
	named := ReadReleaseName(strings.TrimSuffix(base, filepath.Ext(base)))
	matches, _ := core.MatchFiles(media, 0, named, candidateFiles(listed))
	if len(matches) != 1 || len(matches[0].Units) == 0 {
		return core.ReleaseInfo{}, core.FileMatch{}, fmt.Errorf("%w: %q is no film or episode of %s", core.ErrInvalid, base, media.Title)
	}

	return named, matches[0], nil
}

// hold registers a video read by read, now at relative under a root folder,
// as the file the first version of its media holds for its units; a unit
// that holds another file keeps it.
func (f *FolderImporter) hold(ctx context.Context, mediaID int64, root core.RootFolder, named core.ReleaseInfo, match core.FileMatch, relative string) (RegisteredFile, error) {
	media, err := f.media.Media(ctx, mediaID)
	if err != nil {
		return RegisteredFile{}, err
	}
	if len(media.Versions) == 0 {
		return RegisteredFile{}, fmt.Errorf("media %d has no version", mediaID)
	}
	version := media.Versions[0]
	target, err := scoreTarget(ctx, f.profiles, f.formats, version, media)
	if err != nil {
		return RegisteredFile{}, err
	}

	return f.register(ctx, media, version, root, target, named, match, relative, false)
}
