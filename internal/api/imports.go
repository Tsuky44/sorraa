package api

import (
	"context"
	"fmt"

	"github.com/Tsuky44/sorraa/internal/api/apigen"
	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
)

// Importer is the port to the import use cases.
type Importer interface {
	Import(ctx context.Context, grabID int64) (app.ImportResult, error)
	Settings(ctx context.Context) (app.ImportSettings, error)
	SetSettings(ctx context.Context, settings app.ImportSettings) (app.ImportSettings, error)
}

// PathMappings is the port to the path mapping use cases.
type PathMappings interface {
	List(ctx context.Context) ([]core.PathMapping, error)
	Add(ctx context.Context, clientID int64, remote, local string) (core.PathMapping, error)
	Remove(ctx context.Context, id int64) error
}

func (s *server) ImportGrab(ctx context.Context, request apigen.ImportGrabRequestObject) (apigen.ImportGrabResponseObject, error) {
	result, err := s.Importer.Import(ctx, request.GrabId)
	if err != nil {
		return nil, err
	}

	response := apigen.ImportGrab200JSONResponse{
		Grab:     toGrab(result.Grab),
		Imported: make([]apigen.ImportedFile, 0, len(result.Imported)),
		Skipped:  make([]apigen.SkippedFile, 0, len(result.Skipped)),
	}
	for _, imported := range result.Imported {
		out := apigen.ImportedFile{
			Path:     imported.Path,
			Kind:     apigen.ImportedFileKind(imported.Kind),
			UnitIds:  make([]int64, 0, len(imported.Units)),
			Replaced: optional(imported.Replaced),
		}
		for _, unit := range imported.Units {
			out.UnitIds = append(out.UnitIds, unit.ID)
		}
		response.Imported = append(response.Imported, out)
	}
	for _, skipped := range result.Skipped {
		response.Skipped = append(response.Skipped, apigen.SkippedFile{Path: skipped.Path, Reason: apigen.SkippedFileReason(skipped.Reason)})
	}

	return response, nil
}

func (s *server) GetImportSettings(ctx context.Context, _ apigen.GetImportSettingsRequestObject) (apigen.GetImportSettingsResponseObject, error) {
	settings, err := s.Importer.Settings(ctx)
	if err != nil {
		return nil, err
	}
	out, err := toImportSettings(settings)
	if err != nil {
		return nil, err
	}

	return apigen.GetImportSettings200JSONResponse(out), nil
}

func (s *server) SetImportSettings(ctx context.Context, request apigen.SetImportSettingsRequestObject) (apigen.SetImportSettingsResponseObject, error) {
	if request.Body == nil {
		return nil, fmt.Errorf("%w: no body", core.ErrInvalid)
	}

	settings, err := s.Importer.SetSettings(ctx, app.ImportSettings{
		Mode:   core.ImportMode(request.Body.Mode),
		Naming: toNaming(request.Body.Naming),
	})
	if err != nil {
		return nil, err
	}
	out, err := toImportSettings(settings)
	if err != nil {
		return nil, err
	}

	return apigen.SetImportSettings200JSONResponse(out), nil
}

func (s *server) PreviewNaming(_ context.Context, request apigen.PreviewNamingRequestObject) (apigen.PreviewNamingResponseObject, error) {
	if request.Body == nil {
		return nil, fmt.Errorf("%w: no body", core.ErrInvalid)
	}

	examples, err := app.PreviewNaming(toNaming(*request.Body))
	if err != nil {
		return nil, err
	}

	return apigen.PreviewNaming200JSONResponse(toExamples(examples)), nil
}

func (s *server) ListPathMappings(ctx context.Context, _ apigen.ListPathMappingsRequestObject) (apigen.ListPathMappingsResponseObject, error) {
	mappings, err := s.PathMappings.List(ctx)
	if err != nil {
		return nil, err
	}

	response := apigen.ListPathMappings200JSONResponse{Items: make([]apigen.PathMapping, 0, len(mappings))}
	for _, mapping := range mappings {
		response.Items = append(response.Items, toPathMapping(mapping))
	}

	return response, nil
}

func (s *server) AddPathMapping(ctx context.Context, request apigen.AddPathMappingRequestObject) (apigen.AddPathMappingResponseObject, error) {
	if request.Body == nil {
		return nil, fmt.Errorf("%w: no body", core.ErrInvalid)
	}

	mapping, err := s.PathMappings.Add(ctx, request.Body.DownloadClientId, request.Body.RemotePath, request.Body.LocalPath)
	if err != nil {
		return nil, err
	}

	return apigen.AddPathMapping201JSONResponse(toPathMapping(mapping)), nil
}

func (s *server) RemovePathMapping(ctx context.Context, request apigen.RemovePathMappingRequestObject) (apigen.RemovePathMappingResponseObject, error) {
	if err := s.PathMappings.Remove(ctx, request.PathMappingId); err != nil {
		return nil, err
	}

	return apigen.RemovePathMapping204Response{}, nil
}

func toPathMapping(mapping core.PathMapping) apigen.PathMapping {
	return apigen.PathMapping{Id: mapping.ID, DownloadClientId: mapping.DownloadClientID, RemotePath: mapping.Remote, LocalPath: mapping.Local}
}

func toNaming(naming apigen.NamingTemplates) core.NamingTemplates {
	return core.NamingTemplates{
		MovieFolder:  naming.MovieFolder,
		MovieFile:    naming.MovieFile,
		SeriesFolder: naming.SeriesFolder,
		SeasonFolder: naming.SeasonFolder,
		EpisodeFile:  naming.EpisodeFile,
	}
}

func toExamples(examples app.NamingExamples) apigen.NamingExamples {
	return apigen.NamingExamples{Movie: examples.Movie, Episode: examples.Episode, MultiEpisode: examples.MultiEpisode}
}

func toImportSettings(settings app.ImportSettings) (apigen.ImportSettings, error) {
	examples, err := app.PreviewNaming(settings.Naming)
	if err != nil {
		return apigen.ImportSettings{}, err
	}

	return apigen.ImportSettings{
		Mode: apigen.ImportMode(settings.Mode),
		Naming: apigen.NamingTemplates{
			MovieFolder:  settings.Naming.MovieFolder,
			MovieFile:    settings.Naming.MovieFile,
			SeriesFolder: settings.Naming.SeriesFolder,
			SeasonFolder: settings.Naming.SeasonFolder,
			EpisodeFile:  settings.Naming.EpisodeFile,
		},
		Examples: toExamples(examples),
	}, nil
}
