package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
)

// RemovalStore is the port to what removing a media or a season changes.
type RemovalStore interface {
	MonitoringStore
	Media(ctx context.Context, id int64) (core.Media, error)
	// DeleteMedia removes a media with everything that hangs from it.
	DeleteMedia(ctx context.Context, id int64) error
	// DeleteMediaFile forgets a file of a media, not the file on disk.
	DeleteMediaFile(ctx context.Context, mediaID, fileID int64) error
	RootFolder(ctx context.Context, id int64) (core.RootFolder, error)
	ListRequests(ctx context.Context, filter core.RequestFilter, afterID int64, limit int) ([]core.Request, error)
	RemoveRequestSeasons(ctx context.Context, id int64, seasons []int) error
}

// FileRemover is the port that deletes a file of a root folder for good,
// with the folder it leaves without a video, or sends it to the trash of
// the root folder, where it stays until the trash is emptied.
type FileRemover interface {
	Delete(ctx context.Context, root, relative string) error
	Trash(ctx context.Context, root, relative string) (string, error)
}

// LibraryRemoval is the use cases that take a media, or a season, out of
// the library (EA-06, ADR 0022).
type LibraryRemoval struct {
	store RemovalStore
	files FileRemover
	// events, when set, is told of each removal (ADR 0043).
	events EventRecorder
	now    func() time.Time
}

// WithEvents makes each removal write a deleted event in the history, dated
// by now. The event of a media removed whole outlives it.
func (l *LibraryRemoval) WithEvents(events EventRecorder, now func() time.Time) *LibraryRemoval {
	l.events, l.now = events, now

	return l
}

// record writes the event of a removal. The removal is done: a failure to
// write it is not one of the removal.
func (l *LibraryRemoval) record(ctx context.Context, event core.Event, deleteFiles bool) {
	if l.events == nil {
		return
	}
	event.Kind, event.At, event.Message = core.EventDeleted, l.now().UTC(), core.DeletedFilesKept
	if deleteFiles {
		event.Message = core.DeletedWithFiles
	}
	_ = l.events.RecordEvent(context.WithoutCancel(ctx), event)
}

// NewLibraryRemoval wires the removal use cases to their ports.
func NewLibraryRemoval(store RemovalStore, files FileRemover) *LibraryRemoval {
	return &LibraryRemoval{store: store, files: files}
}

// RemoveMedia removes a media from the library, with its requests, its
// grabs and its history. With deleteFiles the files it holds are deleted for
// good first, to free their room (ADR 0031); without, they stay where they
// are. It returns
// core.ErrMediaNotFound for an unknown media.
func (l *LibraryRemoval) RemoveMedia(ctx context.Context, id int64, deleteFiles bool) error {
	media, err := l.store.Media(ctx, id)
	if err != nil {
		return fmt.Errorf("remove media %d: %w", id, err)
	}
	if deleteFiles {
		if err := l.delete(ctx, media, media.Files); err != nil {
			return fmt.Errorf("remove media %d: %w", id, err)
		}
	}
	if err := l.store.DeleteMedia(ctx, id); err != nil {
		return fmt.Errorf("remove media %d: %w", id, err)
	}
	l.record(ctx, core.Event{Removed: &core.RemovedMedia{
		ID: media.ID, Kind: media.Kind, Title: media.Title, Year: media.Year, TMDBID: media.TMDBID, TVDBID: media.TVDBID, IMDBID: media.IMDBID,
	}}, deleteFiles)

	return nil
}

// RemoveSeason takes a season of a series out of what the library looks for
// and out of the requests of the series, which go with their last season.
// With deleteFiles the files of its episodes are deleted for good. The series and
// its other seasons stay. It returns core.ErrUnitNotFound for a season the
// series does not have.
func (l *LibraryRemoval) RemoveSeason(ctx context.Context, id int64, season int, deleteFiles bool) (core.Media, error) {
	media, err := l.store.Media(ctx, id)
	if err != nil {
		return core.Media{}, fmt.Errorf("remove season %d of media %d: %w", season, id, err)
	}
	// The season is one of the order the series follows (ADR 0070): season
	// 2 of Blue Box split as streaming platforms split it is its last 12
	// episodes.
	scope := media.SeasonScope(season)
	if media.Kind != core.MediaKindSeries || len(scope) == 0 {
		return core.Media{}, fmt.Errorf("remove season %d of media %d: %w", season, id, core.ErrUnitNotFound)
	}

	if deleteFiles {
		var files []core.MediaFile
		for _, file := range media.Files {
			if slices.Contains(scope, file.UnitID) {
				files = append(files, file)
			}
		}
		if err := l.delete(ctx, media, files); err != nil {
			return core.Media{}, fmt.Errorf("remove season %d of media %d: %w", season, id, err)
		}
	}
	if err := l.store.SetUnitsMonitored(ctx, id, scope, false); err != nil {
		return core.Media{}, fmt.Errorf("remove season %d of media %d: %w", season, id, err)
	}

	requests, err := l.store.ListRequests(ctx, core.RequestFilter{Kind: media.Kind, TMDBID: media.TMDBID}, 0, MaxPageSize)
	if err != nil {
		return core.Media{}, fmt.Errorf("remove season %d of media %d: %w", season, id, err)
	}
	for _, request := range requests {
		if slices.Contains(request.Seasons, season) {
			if err := l.store.RemoveRequestSeasons(ctx, request.ID, []int{season}); err != nil {
				return core.Media{}, fmt.Errorf("remove season %d of media %d: %w", season, id, err)
			}
		}
	}

	// The history names the season unit when one lies wholly in the
	// season, else its first episode.
	named := scope[0]
	for _, unit := range media.Units {
		if unit.Kind == core.UnitKindSeason && slices.Contains(scope, unit.ID) {
			named = unit.ID

			break
		}
	}
	l.record(ctx, core.Event{MediaID: id, UnitID: named}, deleteFiles)

	updated, err := l.store.Media(ctx, id)
	if err != nil {
		return core.Media{}, fmt.Errorf("remove season %d of media %d: %w", season, id, err)
	}

	return updated, nil
}

// RemoveFile takes one file out of the library: it goes to the trash of its
// root folder, where it can be taken back until the trash is emptied at
// midnight (ADR 0031), and the media forgets it. Its film or episode stays
// as it was monitored: a wrong file is replaced by the next search. A file
// holding several episodes is forgotten for each of them. The
// history says it, the message naming the file. It returns
// core.ErrMediaNotFound for an unknown media and core.ErrMediaFileNotFound
// for a file the media does not hold.
func (l *LibraryRemoval) RemoveFile(ctx context.Context, mediaID, fileID int64) (core.Media, error) {
	media, err := l.store.Media(ctx, mediaID)
	if err != nil {
		return core.Media{}, fmt.Errorf("remove file %d of media %d: %w", fileID, mediaID, err)
	}
	i := slices.IndexFunc(media.Files, func(file core.MediaFile) bool { return file.ID == fileID })
	if i < 0 {
		return core.Media{}, fmt.Errorf("remove file %d of media %d: %w", fileID, mediaID, core.ErrMediaFileNotFound)
	}
	file := media.Files[i]
	root, err := l.store.RootFolder(ctx, file.RootFolderID)
	if err != nil && !errors.Is(err, core.ErrRootFolderNotFound) {
		return core.Media{}, fmt.Errorf("remove file %d of media %d: %w", fileID, mediaID, err)
	}
	if root.Path != "" {
		if _, err := l.files.Trash(ctx, root.Path, file.Path); err != nil {
			return core.Media{}, fmt.Errorf("remove file %d of media %d: %w", fileID, mediaID, err)
		}
	}
	// A file of several episodes is one row for each: all go with it.
	for _, other := range media.Files {
		if other.RootFolderID != file.RootFolderID || other.Path != file.Path {
			continue
		}
		if err := l.store.DeleteMediaFile(ctx, mediaID, other.ID); err != nil {
			return core.Media{}, fmt.Errorf("remove file %d of media %d: %w", fileID, mediaID, err)
		}
	}
	if l.events != nil {
		event := core.Event{MediaID: mediaID, UnitID: file.UnitID, Kind: core.EventDeleted, At: l.now().UTC(), Message: file.Path}
		_ = l.events.RecordEvent(context.WithoutCancel(ctx), event)
	}

	updated, err := l.store.Media(ctx, mediaID)
	if err != nil {
		return core.Media{}, fmt.Errorf("remove file %d of media %d: %w", fileID, mediaID, err)
	}

	return updated, nil
}

// delete deletes files for good and forgets them. A file already gone from
// the disk is only forgotten.
func (l *LibraryRemoval) delete(ctx context.Context, media core.Media, files []core.MediaFile) error {
	roots := map[int64]core.RootFolder{}
	for _, file := range files {
		root, ok := roots[file.RootFolderID]
		if !ok {
			var err error
			if root, err = l.store.RootFolder(ctx, file.RootFolderID); err != nil && !errors.Is(err, core.ErrRootFolderNotFound) {
				return err
			}
			roots[file.RootFolderID] = root
		}
		if root.Path != "" {
			if err := l.files.Delete(ctx, root.Path, file.Path); err != nil {
				return err
			}
		}
		if err := l.store.DeleteMediaFile(ctx, media.ID, file.ID); err != nil {
			return err
		}
	}

	return nil
}
