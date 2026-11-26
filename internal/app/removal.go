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
// with the folder it leaves without a video.
type FileRemover interface {
	Delete(ctx context.Context, root, relative string) error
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
	i := slices.IndexFunc(media.Units, func(unit core.Unit) bool {
		return unit.Kind == core.UnitKindSeason && unit.SeasonNumber == season
	})
	if media.Kind != core.MediaKindSeries || i < 0 {
		return core.Media{}, fmt.Errorf("remove season %d of media %d: %w", season, id, core.ErrUnitNotFound)
	}
	scope, err := media.MonitoringScope(media.Units[i].ID)
	if err != nil {
		return core.Media{}, err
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

	l.record(ctx, core.Event{MediaID: id, UnitID: media.Units[i].ID}, deleteFiles)

	updated, err := l.store.Media(ctx, id)
	if err != nil {
		return core.Media{}, fmt.Errorf("remove season %d of media %d: %w", season, id, err)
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
