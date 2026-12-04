package api

import (
	"context"

	"github.com/Tsuky44/sorraa/internal/api/apigen"
	"github.com/Tsuky44/sorraa/internal/core"
)

// Removal is the port to the use cases that take a media or a season out of
// the library.
type Removal interface {
	RemoveMedia(ctx context.Context, id int64, deleteFiles bool) error
	RemoveSeason(ctx context.Context, id int64, season int, deleteFiles bool) (core.Media, error)
	RemoveFile(ctx context.Context, mediaID, fileID int64) (core.Media, error)
}

func (s *server) RemoveMediaFile(ctx context.Context, request apigen.RemoveMediaFileRequestObject) (apigen.RemoveMediaFileResponseObject, error) {
	media, err := s.Removal.RemoveFile(ctx, request.MediaId, request.FileId)
	if err != nil {
		return nil, err
	}

	return apigen.RemoveMediaFile200JSONResponse(toMedia(media)), nil
}

func (s *server) RemoveMedia(ctx context.Context, request apigen.RemoveMediaRequestObject) (apigen.RemoveMediaResponseObject, error) {
	deleteFiles := request.Params.DeleteFiles != nil && *request.Params.DeleteFiles
	if err := s.Removal.RemoveMedia(ctx, request.MediaId, deleteFiles); err != nil {
		return nil, err
	}

	return apigen.RemoveMedia204Response{}, nil
}

func (s *server) RemoveSeason(ctx context.Context, request apigen.RemoveSeasonRequestObject) (apigen.RemoveSeasonResponseObject, error) {
	deleteFiles := request.Params.DeleteFiles != nil && *request.Params.DeleteFiles
	media, err := s.Removal.RemoveSeason(ctx, request.MediaId, request.Season, deleteFiles)
	if err != nil {
		return nil, err
	}

	return apigen.RemoveSeason200JSONResponse(toMedia(media)), nil
}
