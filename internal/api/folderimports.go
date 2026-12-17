package api

import (
	"context"
	"encoding/base64"
	"fmt"

	"github.com/Tsuky44/sorraa/internal/api/apigen"
	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
)

// FolderImporter is the port to the use cases around the folders a root
// folder had before the library knew of them.
type FolderImporter interface {
	Folders(ctx context.Context, rootFolderID int64, kind core.MediaKind, after string, limit int) (app.ExistingFolderPage, error)
	Import(ctx context.Context, request app.FolderImport) (app.FolderImportResult, error)
}

func (s *server) ListExistingFolders(
	ctx context.Context, request apigen.ListExistingFoldersRequestObject,
) (apigen.ListExistingFoldersResponseObject, error) {
	var after string
	if request.Params.Cursor != nil {
		raw, err := base64.RawURLEncoding.DecodeString(*request.Params.Cursor)
		if err != nil || len(raw) == 0 {
			return nil, fmt.Errorf("%w: cursor", core.ErrInvalid)
		}
		after = string(raw)
	}
	var limit int
	if request.Params.Limit != nil {
		limit = *request.Params.Limit
		if limit == 0 {
			return nil, fmt.Errorf("%w: limit must be at least 1", core.ErrInvalid)
		}
	}

	page, err := s.FolderImporter.Folders(ctx, request.RootFolderId, core.MediaKind(request.Params.Kind), after, limit)
	if err != nil {
		return nil, err
	}

	total := page.Total
	response := apigen.ListExistingFolders200JSONResponse{
		Items: make([]apigen.ExistingFolder, 0, len(page.Items)),
		Total: &total,
	}
	for _, folder := range page.Items {
		out := apigen.ExistingFolder{
			Name: folder.Name, Title: folder.Title, Exact: folder.Exact, Candidates: make([]apigen.FolderCandidate, 0, len(folder.Candidates)),
		}
		if folder.Year != 0 {
			out.Year = &folder.Year
		}
		for _, candidate := range folder.Candidates {
			item := apigen.FolderCandidate{Title: toTitle(candidate.Title)}
			if candidate.MediaID != 0 {
				item.MediaId = &candidate.MediaID
			}
			if preview := candidate.Preview; preview != nil {
				item.Preview = &apigen.FolderPreview{
					Brings: preview.Brings, Held: preview.Held, Skipped: preview.Skipped,
					SkippedFiles: make([]apigen.SkippedFile, 0, len(preview.SkippedFiles)),
				}
				for _, skipped := range preview.SkippedFiles {
					item.Preview.SkippedFiles = append(item.Preview.SkippedFiles,
						apigen.SkippedFile{Path: skipped.Path, Reason: apigen.SkippedFileReason(skipped.Reason)})
				}
				if preview.MediaFolder != "" {
					item.Preview.MediaFolder = &preview.MediaFolder
				}
			}
			out.Candidates = append(out.Candidates, item)
		}
		response.Items = append(response.Items, out)
	}
	if page.NextAfter != "" {
		cursor := base64.RawURLEncoding.EncodeToString([]byte(page.NextAfter))
		response.NextCursor = &cursor
	}

	return response, nil
}

func (s *server) ImportFolder(ctx context.Context, request apigen.ImportFolderRequestObject) (apigen.ImportFolderResponseObject, error) {
	if request.Body == nil {
		return nil, fmt.Errorf("%w: no body", core.ErrInvalid)
	}
	var monitoring core.ImportMonitoring
	if request.Body.Monitoring != nil {
		monitoring = core.ImportMonitoring(*request.Body.Monitoring)
	}

	result, err := s.FolderImporter.Import(ctx, app.FolderImport{
		RootFolderID: request.RootFolderId,
		Folder:       request.Body.Folder,
		Kind:         core.MediaKind(request.Body.Kind),
		TMDBID:       request.Body.TmdbId,
		Monitoring:   monitoring,
	})
	if err != nil {
		return nil, err
	}

	response := apigen.ImportFolder200JSONResponse{
		Media:      toMedia(result.Media),
		Created:    result.Created,
		Registered: make([]apigen.RegisteredFile, 0, len(result.Registered)),
		Skipped:    make([]apigen.SkippedFile, 0, len(result.Skipped)),
	}
	for _, registered := range result.Registered {
		out := apigen.RegisteredFile{Path: registered.Path, Quality: string(registered.Quality), UnitIds: make([]int64, 0, len(registered.Units))}
		for _, unit := range registered.Units {
			out.UnitIds = append(out.UnitIds, unit.ID)
		}
		response.Registered = append(response.Registered, out)
	}
	for _, skipped := range result.Skipped {
		response.Skipped = append(response.Skipped, apigen.SkippedFile{Path: skipped.Path, Reason: apigen.SkippedFileReason(skipped.Reason)})
	}

	return response, nil
}
