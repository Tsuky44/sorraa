package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"

	"github.com/Tsuky44/sorraa/internal/core"
)

// settingMinFreeGB is the room, in GiB, to keep free on a volume sorraa
// writes to: no download is taken and no import is made that would eat into
// it.
const settingMinFreeGB = "import.min_free_gb"

// bytesPerGiB converts the setting.
const bytesPerGiB = 1 << 30

// DiskSpace is the port to what the volumes of the library have free.
type DiskSpace interface {
	// Free returns the bytes available on the volume a path is on.
	Free(path string) (int64, error)
	// SameVolume tells whether two paths are on one volume: a hard link or
	// a move between them takes no room.
	SameVolume(a, b string) (bool, error)
}

// SpaceGuard refuses what a volume has no room for, before a download is
// taken and before a file is imported (EF-30).
type SpaceGuard struct {
	space    DiskSpace
	roots    RootFolderReader
	settings SettingStore
	logger   *slog.Logger
}

// RootFolderReader is the port to the root folders.
type RootFolderReader interface {
	RootFolder(ctx context.Context, id int64) (core.RootFolder, error)
}

// NewSpaceGuard wires the guard to the volumes, the root folders and the
// settings.
func NewSpaceGuard(space DiskSpace, roots RootFolderReader, settings SettingStore, logger *slog.Logger) *SpaceGuard {
	return &SpaceGuard{space: space, roots: roots, settings: settings, logger: logger}
}

// reserve returns the bytes kept free, as set; 0 when never set.
func (g *SpaceGuard) reserve(ctx context.Context) (int64, error) {
	value, found, err := g.settings.Setting(ctx, settingMinFreeGB)
	if err != nil || !found {
		return 0, err
	}
	gib, err := strconv.ParseInt(value, 10, 64)
	if err != nil || gib < 0 {
		return 0, nil //nolint:nilerr // a value this version cannot read asks for nothing
	}

	return gib * bytesPerGiB, nil
}

// check refuses need bytes on the volume of path when it would be left with
// less than the room kept free. A volume that cannot be asked is not a
// reason to refuse.
func (g *SpaceGuard) check(ctx context.Context, path string, need int64) error {
	if need <= 0 {
		return nil
	}
	reserve, err := g.reserve(ctx)
	if err != nil {
		return err
	}
	free, err := g.space.Free(path)
	if err != nil {
		g.logger.WarnContext(ctx, "free space unknown", "path", path, "error", err)

		return nil
	}
	if free < need+reserve {
		return fmt.Errorf("%w: %d bytes needed in %s, %d free, %d to keep free", core.ErrNotEnoughSpace, need, path, free, reserve)
	}

	return nil
}

// checkRoot is check on the root folder of a version of a media.
func (g *SpaceGuard) checkRoot(ctx context.Context, media core.Media, versionID, need int64) error {
	version, found := versionByID(media, versionID)
	if !found || version.RootFolderID == 0 {
		return nil
	}
	root, err := g.roots.RootFolder(ctx, version.RootFolderID)
	if errors.Is(err, core.ErrRootFolderNotFound) {
		return nil
	}
	if err != nil {
		return err
	}

	return g.check(ctx, root.Path, need)
}

// needed returns the bytes importing the files takes in the root folder:
// those that are copied, a hard link or a move within one volume costing
// nothing.
func (g *SpaceGuard) needed(mode core.ImportMode, root core.RootFolder, matches []core.FileMatch) int64 {
	var need int64
	for _, match := range matches {
		if mode != core.ImportCopy && match.File.RemoteShareID == 0 {
			if same, err := g.space.SameVolume(match.File.Source, root.Path); err == nil && same {
				continue
			}
		}
		need += match.File.Size
	}

	return need
}

// SeedSource is the port to how far a torrent has seeded.
type SeedSource interface {
	// SeedState returns the state of the torrent of a grab, and false when
	// its download client does not list it.
	SeedState(ctx context.Context, grab core.Grab) (core.SeedState, bool, error)
}

// ClientSeed asks the download client of a grab how far it has seeded.
type ClientSeed struct {
	Clients DownloadSender
}

// SeedState implements SeedSource.
func (s ClientSeed) SeedState(ctx context.Context, grab core.Grab) (core.SeedState, bool, error) {
	client, err := s.Clients.Client(ctx, grab.DownloadClientID)
	if err != nil {
		return core.SeedState{}, false, err
	}
	states, err := s.Clients.States(ctx, client, []string{grab.DownloadID})
	if err != nil {
		return core.SeedState{}, false, err
	}
	state, found := states[grab.DownloadID]

	return core.SeedState{Ratio: state.Ratio, Time: state.SeedTime}, found, nil
}
