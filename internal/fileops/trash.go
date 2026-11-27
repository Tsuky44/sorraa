package fileops

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
)

// trashDay names the folder of the trash that holds what one day replaced.
const trashDay = "2006-01-02"

// TrashContents measures what the trash of root holds: the files the days
// of the trash keep. A root without a trash holds nothing.
func (f *Files) TrashContents(ctx context.Context, root string) (core.TrashContents, error) {
	var contents core.TrashContents
	err := f.eachTrashDay(root, func(day string) error {
		measured, err := measure(ctx, filepath.Join(root, TrashFolder, day))
		contents = contents.Add(measured)

		return err
	})
	if err != nil {
		return contents, fmt.Errorf("measure the trash of %s: %w", root, err)
	}

	return contents, nil
}

// TrashFiles lists the files the trash of root holds, by day then by name;
// their path is from root (ADR 0056). A root without a trash holds none.
func (f *Files) TrashFiles(ctx context.Context, root string) ([]core.TrashedFile, error) {
	var files []core.TrashedFile
	err := f.eachTrashDay(root, func(day string) error {
		folder := filepath.Join(root, TrashFolder, day)

		return filepath.WalkDir(folder, func(file string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if err := ctx.Err(); err != nil {
				return err
			}
			if entry.IsDir() {
				return nil
			}
			info, err := entry.Info()
			if err != nil {
				return err
			}
			relative, err := filepath.Rel(root, file)
			if err != nil {
				return err
			}
			files = append(files, core.TrashedFile{RootFolder: root, Path: filepath.ToSlash(relative), Day: day, Size: info.Size()})

			return nil
		})
	})
	if err != nil {
		return nil, fmt.Errorf("list the trash of %s: %w", root, err)
	}

	return files, nil
}

// EmptyTrash deletes for good the days of the trash of root that came
// before the day of keepFrom, and the trash itself once nothing is left in
// it. At midnight keepFrom is now: the day under way stays, so that an import
// that has just replaced a file may still bring it back (ADR 0031). Asked by
// a person, it is tomorrow: everything goes. It returns what was freed.
func (f *Files) EmptyTrash(ctx context.Context, root string, keepFrom time.Time) (core.TrashContents, error) {
	keep := keepFrom.Format(trashDay)
	var freed core.TrashContents
	err := f.eachTrashDay(root, func(day string) error {
		if day >= keep {
			return nil
		}
		folder := filepath.Join(root, TrashFolder, day)
		measured, err := measure(ctx, folder)
		if err != nil {
			return err
		}
		if err := os.RemoveAll(folder); err != nil {
			return err
		}
		freed = freed.Add(measured)

		return nil
	})
	if err != nil {
		return freed, fmt.Errorf("empty the trash of %s: %w", root, err)
	}
	// Empty, the trash folder goes too; one that still holds a file stays.
	_ = os.Remove(filepath.Join(root, TrashFolder))

	return freed, nil
}

// eachTrashDay calls do for each day folder of the trash of root. Only the
// days the trash made itself count: anything else put there by hand is not
// sorraa's.
func (f *Files) eachTrashDay(root string, do func(day string) error) error {
	entries, err := os.ReadDir(filepath.Join(root, TrashFolder))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if _, err := time.Parse(trashDay, entry.Name()); err != nil || !entry.IsDir() {
			continue
		}
		if err := do(entry.Name()); err != nil {
			return err
		}
	}

	return nil
}

// measure counts the files under folder and their size.
func measure(ctx context.Context, folder string) (core.TrashContents, error) {
	var contents core.TrashContents
	err := filepath.WalkDir(folder, func(_ string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		contents.Files++
		contents.Bytes += info.Size()

		return nil
	})

	return contents, err
}
