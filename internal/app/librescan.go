package app

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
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

// RescanReport is what a rescan found, and did when it was applied.
type RescanReport struct {
	// Applied tells whether the library was changed; without, the report is
	// a preview of what an applied rescan would do.
	Applied bool
	// FilesGone counts the files forgotten, GoneExamples quotes some.
	FilesGone    int
	GoneExamples []RescanGone
	MediaRemoved []RescanOrphan
	SkippedRoots []string
	MediaScanned int
	RootsScanned int
}

// LibraryRescan compares the whole library with the disk: it forgets the
// files that are gone and removes the media that have neither a file nor a
// folder any more. Nothing is deleted on disk.
type LibraryRescan struct {
	store   RescanStore
	folders RescanFolders
	disk    RescanDisk
	// afterwards runs once an applied rescan is done, to look at the files
	// again right away.
	afterwards func()
}

// NewLibraryRescan wires the rescan to its ports. afterwards may be nil.
func NewLibraryRescan(store RescanStore, folders RescanFolders, disk RescanDisk, afterwards func()) *LibraryRescan {
	return &LibraryRescan{store: store, folders: folders, disk: disk, afterwards: afterwards}
}

// rescanRoot is what the disk holds at a root folder.
type rescanRoot struct {
	folder  core.RootFolder
	entries []folderName
}

// Rescan walks the library. With apply false it only reports. A root folder
// that cannot be read, or that holds nothing at all, is left alone, since a
// disk that is not mounted looks the same as a disk that was emptied. A media
// that is monitored is kept even with no folder: it is waiting for its first
// download.
func (l *LibraryRescan) Rescan(ctx context.Context, apply bool) (RescanReport, error) {
	report := RescanReport{Applied: apply}

	folders, err := l.folders.List(ctx)
	if err != nil {
		return report, fmt.Errorf("rescan: %w", err)
	}
	roots := map[int64]*rescanRoot{}
	for _, folder := range folders {
		entries, err := l.disk.Entries(folder.Path)
		if err != nil || len(entries) == 0 {
			report.SkippedRoots = append(report.SkippedRoots, folder.Path)

			continue
		}
		root := &rescanRoot{folder: folder}
		for _, entry := range entries {
			if importable(entry) {
				root.entries = append(root.entries, readFolderName(entry.Name, entry.Dir))
			}
		}
		roots[folder.ID] = root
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
			if err := l.rescanMedia(ctx, media, roots, apply, &report); err != nil {
				return report, err
			}
		}
		if len(page) < rescanPageSize {
			break
		}
	}

	if apply && l.afterwards != nil {
		l.afterwards()
	}

	return report, nil
}

func (l *LibraryRescan) rescanMedia(ctx context.Context, media core.Media, roots map[int64]*rescanRoot, apply bool, report *RescanReport) error {
	// A file is only called gone under a root folder that was read.
	remaining := 0
	for _, file := range media.Files {
		root, readable := roots[file.RootFolderID]
		if !readable {
			remaining++

			continue
		}
		exists, err := l.disk.Exists(filepath.Join(root.folder.Path, filepath.FromSlash(file.Path)))
		if err != nil || exists {
			remaining++

			continue
		}
		report.FilesGone++
		if len(report.GoneExamples) < examples {
			report.GoneExamples = append(report.GoneExamples, RescanGone{MediaID: media.ID, Title: media.Title, Path: file.Path})
		}
		if apply {
			if err := l.store.DeleteMediaFile(ctx, media.ID, file.ID); err != nil {
				return fmt.Errorf("rescan: %w", err)
			}
		}
	}

	if remaining > 0 || media.Monitored || !l.hasNoFolder(media, roots) {
		return nil
	}
	report.MediaRemoved = append(report.MediaRemoved, RescanOrphan{MediaID: media.ID, Kind: media.Kind, Title: media.Title, Year: media.Year})
	if apply {
		if err := l.store.DeleteMedia(ctx, media.ID); err != nil {
			return fmt.Errorf("rescan: %w", err)
		}
	}

	return nil
}

// hasNoFolder tells that a media has no folder, or loose file, under the
// root folders it lives in, which are those of its versions, or every one
// that was read when it has none. It is false whenever a root folder it
// could live in was not read.
func (l *LibraryRescan) hasNoFolder(media core.Media, roots map[int64]*rescanRoot) bool {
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
	}

	titles := rescanTitles(media)
	for _, id := range candidates {
		root, readable := roots[id]
		if !readable {
			return false
		}
		for _, entry := range root.entries {
			if entry.tmdbID != 0 && entry.tmdbID == media.TMDBID {
				return false
			}
			if !slices.Contains(titles, squash(entry.title)) {
				continue
			}
			if media.Kind == core.MediaKindMovie && entry.year != 0 && media.Year != 0 && entry.year != media.Year {
				continue
			}

			return false
		}
	}

	return true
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
