package api

import (
	"context"

	"github.com/Tsuky44/sorraa/internal/api/apigen"
	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
)

// TrashBin is the port to the trash of the root folders (ADR 0031).
type TrashBin interface {
	Contents(ctx context.Context) (core.TrashContents, error)
	Empty(ctx context.Context) (core.TrashContents, error)
	// Files lists what the trash holds, and Restore puts one of its files
	// back as the file of a media (ADR 0056).
	Files(ctx context.Context) ([]core.TrashedFile, error)
	Restore(ctx context.Context, request app.TrashRestore) (app.TrashRestored, error)
}

func (s *server) GetTrash(ctx context.Context, _ apigen.GetTrashRequestObject) (apigen.GetTrashResponseObject, error) {
	contents, err := s.Trash.Contents(ctx)
	if err != nil {
		return nil, err
	}

	return apigen.GetTrash200JSONResponse(trashContents(contents)), nil
}

func (s *server) EmptyTrash(ctx context.Context, _ apigen.EmptyTrashRequestObject) (apigen.EmptyTrashResponseObject, error) {
	freed, err := s.Trash.Empty(ctx)
	if err != nil {
		return nil, err
	}

	return apigen.EmptyTrash200JSONResponse(trashContents(freed)), nil
}

func trashContents(contents core.TrashContents) apigen.TrashContents {
	return apigen.TrashContents{Files: contents.Files, Bytes: contents.Bytes}
}

func (s *server) ListTrashFiles(ctx context.Context, _ apigen.ListTrashFilesRequestObject) (apigen.ListTrashFilesResponseObject, error) {
	files, err := s.Trash.Files(ctx)
	if err != nil {
		return nil, err
	}
	items := make([]apigen.TrashedFile, 0, len(files))
	for _, file := range files {
		items = append(items, apigen.TrashedFile{
			RootFolderId: file.RootFolderID, RootFolder: file.RootFolder, Path: file.Path, Day: file.Day, Size: file.Size,
		})
	}

	return apigen.ListTrashFiles200JSONResponse{Items: items}, nil
}

func (s *server) RestoreTrashedFile(ctx context.Context, request apigen.RestoreTrashedFileRequestObject) (apigen.RestoreTrashedFileResponseObject, error) {
	restored, err := s.Trash.Restore(ctx, app.TrashRestore{
		RootFolderID: request.Body.RootFolderId, Path: request.Body.Path, MediaID: request.Body.MediaId,
	})
	if err != nil {
		return nil, err
	}
	units := make([]int64, 0, len(restored.Units))
	for _, unit := range restored.Units {
		units = append(units, unit.ID)
	}
	displaced := restored.Displaced
	if displaced == nil {
		displaced = []string{}
	}

	return apigen.RestoreTrashedFile200JSONResponse{
		MediaId: restored.MediaID, Path: restored.Path, UnitIds: units, Quality: string(restored.Quality), Displaced: displaced,
	}, nil
}
