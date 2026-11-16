package api

import (
	"context"

	"github.com/Tsuky44/sorraa/internal/api/apigen"
	"github.com/Tsuky44/sorraa/internal/core"
)

// TrashBin is the port to the trash of the root folders (ADR 0031).
type TrashBin interface {
	Contents(ctx context.Context) (core.TrashContents, error)
	Empty(ctx context.Context) (core.TrashContents, error)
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
