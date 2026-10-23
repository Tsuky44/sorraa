package api

import (
	"context"
	"fmt"

	"github.com/Tsuky44/sorraa/internal/api/apigen"
	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
)

// MetadataConfig is the port to the settings of the metadata.
type MetadataConfig interface {
	Settings(ctx context.Context) (app.MetadataSettings, error)
	SetSettings(ctx context.Context, settings app.MetadataSettings) (app.MetadataSettings, error)
}

func (s *server) GetMetadataSettings(ctx context.Context, _ apigen.GetMetadataSettingsRequestObject) (apigen.GetMetadataSettingsResponseObject, error) {
	settings, err := s.Metadata.Settings(ctx)
	if err != nil {
		return nil, err
	}

	return apigen.GetMetadataSettings200JSONResponse{Language: settings.Language}, nil
}

func (s *server) SetMetadataSettings(ctx context.Context, request apigen.SetMetadataSettingsRequestObject) (apigen.SetMetadataSettingsResponseObject, error) {
	if request.Body == nil {
		return nil, fmt.Errorf("%w: no body", core.ErrInvalid)
	}

	settings, err := s.Metadata.SetSettings(ctx, app.MetadataSettings{Language: request.Body.Language})
	if err != nil {
		return nil, err
	}

	return apigen.SetMetadataSettings200JSONResponse{Language: settings.Language}, nil
}
