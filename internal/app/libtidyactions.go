package app

import (
	"context"
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Tsuky44/sorraa/internal/core"
)

// What can be done to a tidy finding besides deleting it: replacing the
// library file it duplicates by it, and ignoring it (ADR 0052).

// errNoReplacement reports a service wired without what replacing a library
// file needs.
var errNoReplacement = errors.New("replacing a library file is not available")

// replaceOne replaces the library file item names by the file found of its
// replacement, for the same unit and version: the file found is recorded
// first, then the old file is removed, then the file found is renamed by the
// naming templates. A failure past the record leaves the library pointing at
// a file that exists. It returns what removing the old file freed and the
// title of the media. bulk marks its events as those of a removal run, told
// a person by its summary (ADR 0076); watch is told how far the copy of the
// old file to the trash has come when its disk has no room to move it there.
func (t *LibraryTidy) replaceOne(
	ctx context.Context, root core.RootFolder, item TidyDeleteItem, permanent, bulk bool, watch core.CopyWatch,
) (int64, string, error) {
	if t.recorder == nil {
		return 0, "", errNoReplacement
	}
	replacement := *item.Replacement
	switch {
	case item.IsDir || item.MediaFileID == 0:
		return 0, "", fmt.Errorf("%w: a replacement takes the place of a library file, given by its mediaFileId", core.ErrInvalid)
	case !localPath(replacement.Path) || !core.IsVideoFile(replacement.Path):
		return 0, "", fmt.Errorf("%w: %q is not a video of a root folder", core.ErrInvalid, replacement.Path)
	case replacement.RootFolderID == root.ID && replacement.Path == item.Path:
		return 0, "", fmt.Errorf("%w: a file cannot replace itself", core.ErrInvalid)
	}

	mediaID, err := t.findMediaIDForFile(ctx, item.MediaFileID, root.ID, item.Path)
	if err != nil {
		return 0, "", err
	}
	media, err := t.store.Media(ctx, mediaID)
	if err != nil {
		return 0, "", err
	}
	index := slices.IndexFunc(media.Files, func(file core.MediaFile) bool { return file.ID == item.MediaFileID })
	if index < 0 {
		return 0, "", core.ErrMediaNotFound
	}
	old := media.Files[index]
	if held, err := t.store.MediaFilesAt(ctx, root.ID, item.Path); err != nil {
		return 0, "", err
	} else if held != 1 {
		return 0, "", errors.New("the library file holds several films or episodes")
	}

	newRoot := root
	if replacement.RootFolderID != root.ID {
		if newRoot, err = t.store.RootFolder(ctx, replacement.RootFolderID); err != nil {
			return 0, "", err
		}
	}
	if held, err := t.store.MediaFilesAt(ctx, newRoot.ID, replacement.Path); err != nil {
		return 0, "", err
	} else if held > 0 {
		return 0, "", errors.New("the replacement is held by the library already")
	}
	size, err := t.disk.FileSize(filepath.Join(newRoot.Path, filepath.FromSlash(replacement.Path)))
	if err != nil {
		return 0, "", fmt.Errorf("replacement: %w", err)
	}
	if units := unitsOf(media, replacement.Path, size); len(units) != 1 || units[0].ID != old.UnitID {
		return 0, "", errors.New("the replacement is not that film or episode alone")
	}

	// 1. The file found becomes the file of the unit, read as it was weighed.
	info := lowestSource(readTidyFile(replacement.Path, size))
	recorded := core.MediaFile{
		MediaID: media.ID, UnitID: old.UnitID, VersionID: old.VersionID, RootFolderID: newRoot.ID, Path: replacement.Path,
		Size: size, Quality: info.Quality(), Revision: info.Revision, Languages: info.Languages,
		SubtitleLanguages: info.SubtitleLanguages, ImportedAt: t.now(),
	}
	if recorded.FormatScore, err = t.scoreOf(ctx, media, old.VersionID, info); err != nil {
		return 0, "", err
	}
	if _, err := t.recorder.SaveMediaFile(ctx, recorded); err != nil {
		return 0, "", fmt.Errorf("replacement: %w", err)
	}

	// 2. The old file is no longer the library's: it goes.
	freed := old.Size
	if measured, err := t.disk.FileSize(filepath.Join(root.Path, filepath.FromSlash(old.Path))); err == nil {
		freed = measured
	}
	if err := t.removeFile(ctx, root, old.Path, permanent, watch); err != nil {
		return 0, "", fmt.Errorf("replaced, but the old file was not removed: %w", err)
	}

	// 3. The file found is named as the library names its files.
	final := t.renameReplacement(ctx, media.ID, newRoot.ID, replacement.Path, bulk)

	// Failing to write the history never undoes what happened.
	_ = t.recorder.RecordEvent(context.WithoutCancel(ctx), core.Event{
		MediaID: media.ID, UnitID: old.UnitID, Kind: core.EventImported, Quality: recorded.Quality, Message: final, At: t.now(),
		Bulk: bulk,
	})

	return freed, media.Title, nil
}

// removeFile sends a file of a root folder to the trash, or deletes it for
// good. watch is told how far the copy to the trash has come when the disk
// of the file has no room to move it there.
func (t *LibraryTidy) removeFile(ctx context.Context, root core.RootFolder, rel string, permanent bool, watch core.CopyWatch) error {
	if permanent {
		return t.files.Delete(ctx, root.Path, rel)
	}
	if _, err := t.files.TrashWatched(ctx, root.Path, rel, watch); err != nil {
		return err
	}

	return t.files.PruneEmptyDirs(ctx, root.Path, rel)
}

// renameReplacement renames the file that replaced a library file by the
// naming templates, and returns where it is. A file that cannot be renamed
// stays where it is, held by the library: the rename screen offers it again.
// bulk marks the rename as part of a removal run (ADR 0076).
func (t *LibraryTidy) renameReplacement(ctx context.Context, mediaID, rootID int64, rel string, bulk bool) string {
	if t.renamer == nil {
		return rel
	}
	report, err := t.renamer.Run(ctx, RenameRequest{
		Apply: true, MediaID: mediaID, Targets: []RenameTarget{{RootFolderID: rootID, From: rel}}, Bulk: bulk,
	})
	if err != nil {
		return rel
	}
	for _, renamed := range report.Items {
		if renamed.RootFolderID == rootID && renamed.From == rel && renamed.Status == RenameRenamed {
			return renamed.To
		}
	}

	return rel
}

// scoreOf is the format score of a file read as info, by the profile of a
// version of the media; 0 when there is none.
func (t *LibraryTidy) scoreOf(ctx context.Context, media core.Media, versionID int64, info core.ReleaseInfo) (int, error) {
	if t.scoring == nil {
		return 0, nil
	}
	idx := newTidyIndex()
	var err error
	if idx.profiles, err = t.scoring.QualityProfiles(ctx); err != nil {
		return 0, fmt.Errorf("replacement: %w", err)
	}
	profile, ok := idx.profileOf(media, versionID)
	if !ok {
		return 0, nil
	}
	formats, err := t.scoring.CustomFormats(ctx)
	if err != nil {
		return 0, fmt.Errorf("replacement: %w", err)
	}

	return core.Decide(core.Target{Profile: profile, Formats: formats, OriginalLanguage: media.OriginalLanguage}, info).FormatScore, nil
}

// unitsOf reads which films or episodes of a media a video of a root folder
// is, its folder from the root folder naming the media.
func unitsOf(media core.Media, rel string, size int64) []core.Unit {
	named, file := strings.TrimSuffix(rel, path.Ext(rel)), rel
	if top, rest, nested := strings.Cut(rel, "/"); nested {
		named, file = top, rest
	}
	candidates := candidateFiles([]core.DownloadedFile{{Path: file, Size: size}})
	matches, _ := core.MatchFiles(media, 0, ReadReleaseName(named), candidates)
	if len(matches) == 0 {
		return nil
	}

	return matches[0].Units
}

// localPath tells a path that stays inside the folder it is read from.
func localPath(rel string) bool {
	return rel != "" && !strings.Contains(rel, `\`) && filepath.IsLocal(filepath.FromSlash(rel))
}

// TidyIgnoreItem is a finding to leave out of the scans from now on.
type TidyIgnoreItem struct {
	RootFolderID int64
	Path         string
	IsDir        bool
	Category     TidyCategory
	MediaTitle   string
	KeptPath     string
}

// TidyIgnorePage is a page of the ignored findings, the latest first.
type TidyIgnorePage struct {
	Items []core.TidyIgnore
	Total int
	// Next is the id to read the next page below; 0 on the last page.
	Next int64
}

// Ignore leaves findings out of the scans from now on, and out of the report
// of the latest scan at once. It returns how many were not ignored before.
func (t *LibraryTidy) Ignore(ctx context.Context, items []TidyIgnoreItem) (int, error) {
	if t.ignores == nil {
		return 0, errors.New("ignoring tidy findings is not available")
	}
	ignores := make([]core.TidyIgnore, 0, len(items))
	keys := map[tidyItemKey]bool{}
	for _, item := range items {
		if !localPath(item.Path) {
			return 0, fmt.Errorf("%w: %q is not a path of a root folder", core.ErrInvalid, item.Path)
		}
		if _, known := tidyCategoryOrder[item.Category]; !known {
			return 0, fmt.Errorf("%w: unknown tidy category %q", core.ErrInvalid, item.Category)
		}
		ignores = append(ignores, core.TidyIgnore{
			RootFolderID: item.RootFolderID, Path: item.Path, IsDir: item.IsDir, Category: string(item.Category),
			MediaTitle: item.MediaTitle, KeptPath: item.KeptPath, IgnoredAt: t.now().UTC(),
		})
		keys[tidyItemKey{item.RootFolderID, item.Path, item.IsDir}] = true
	}
	added, err := t.ignores.IgnoreTidyFindings(ctx, ignores)
	if err != nil {
		return 0, fmt.Errorf("ignore tidy findings: %w", err)
	}
	t.rewrite(func(item TidyItem) (TidyItem, bool) {
		return item, !keys[tidyItemKey{item.RootFolderID, item.Path, item.IsDir}]
	}, true)

	return added, nil
}

// Ignored returns up to limit ignored findings, the latest first, below the
// id before (0 for the latest).
func (t *LibraryTidy) Ignored(ctx context.Context, before int64, limit int) (TidyIgnorePage, error) {
	if t.ignores == nil {
		return TidyIgnorePage{Items: []core.TidyIgnore{}}, nil
	}
	items, total, err := t.ignores.TidyIgnores(ctx, before, limit+1)
	if err != nil {
		return TidyIgnorePage{}, fmt.Errorf("ignored tidy findings: %w", err)
	}
	page := TidyIgnorePage{Items: items, Total: total}
	if len(items) > limit {
		page.Items = items[:limit]
		page.Next = page.Items[limit-1].ID
	}

	return page, nil
}

// Unignore stops ignoring a finding: it comes back at the next scan. It
// returns core.ErrTidyIgnoreNotFound for an id that is not ignored.
func (t *LibraryTidy) Unignore(ctx context.Context, id int64) error {
	if t.ignores == nil {
		return core.ErrTidyIgnoreNotFound
	}

	return t.ignores.DeleteTidyIgnore(ctx, id)
}

// ClearIgnored stops ignoring every finding.
func (t *LibraryTidy) ClearIgnored(ctx context.Context) error {
	if t.ignores == nil {
		return nil
	}

	return t.ignores.ClearTidyIgnores(ctx)
}
