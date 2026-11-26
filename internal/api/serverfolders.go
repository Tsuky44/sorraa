package api

import (
	"context"
	"encoding/base64"
	"fmt"

	"github.com/Tsuky44/sorraa/internal/api/apigen"
	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
)

// ServerFolders is the port to the folders of the server: the browser and
// the root folder suggestions (ADR 0041).
type ServerFolders interface {
	Browse(ctx context.Context, path, after string, limit int) (app.ServerFolderPage, error)
	Suggest(ctx context.Context) (app.RootFolderSuggestions, error)
}

func (s *server) ListServerFolders(
	ctx context.Context, request apigen.ListServerFoldersRequestObject,
) (apigen.ListServerFoldersResponseObject, error) {
	var path, after string
	if request.Params.Path != nil {
		path = *request.Params.Path
	}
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
		if limit < 1 {
			return nil, fmt.Errorf("%w: limit must be at least 1", core.ErrInvalid)
		}
	}

	page, err := s.ServerFolders.Browse(ctx, path, after, limit)
	if err != nil {
		return nil, err
	}

	response := apigen.ListServerFolders200JSONResponse{Total: page.Total, Items: make([]apigen.ServerFolder, 0, len(page.Items))}
	if page.Path != "" {
		response.Path = &page.Path
	}
	if page.Parent != "" {
		response.Parent = &page.Parent
	}
	if page.FreeKnown {
		response.FreeBytes = &page.Free
	}
	if page.Next != "" {
		next := base64.RawURLEncoding.EncodeToString([]byte(page.Next))
		response.NextCursor = &next
	}
	for _, folder := range page.Items {
		item := apigen.ServerFolder{Name: folder.Name, Path: folder.Path}
		if folder.Place != "" {
			place := apigen.ServerPlaceKind(folder.Place)
			item.Place = &place
		}
		if folder.RootFolderID != 0 {
			item.RootFolderId = &folder.RootFolderID
		}
		response.Items = append(response.Items, item)
	}

	return response, nil
}

func (s *server) ListRootFolderSuggestions(
	ctx context.Context, _ apigen.ListRootFolderSuggestionsRequestObject,
) (apigen.ListRootFolderSuggestionsResponseObject, error) {
	suggestions, err := s.ServerFolders.Suggest(ctx)
	if err != nil {
		return nil, err
	}

	response := apigen.ListRootFolderSuggestions200JSONResponse{
		Items:   make([]apigen.RootFolderSuggestion, 0, len(suggestions.Items)),
		Skipped: make([]apigen.SkippedFolder, 0, len(suggestions.Skipped)),
	}
	for _, suggestion := range suggestions.Items {
		item := apigen.RootFolderSuggestion{
			Path:      suggestion.Path,
			Name:      suggestion.Name,
			Place:     suggestion.Place.Path,
			PlaceKind: apigen.ServerPlaceKind(suggestion.Place.Kind),
			Videos:    suggestion.Videos,
			Episodes:  suggestion.Episodes,
			Titles:    suggestion.Titles,
			AtLeast:   suggestion.AtLeast,
			Reasons:   make([]apigen.RootFolderSuggestionReason, 0, len(suggestion.Reasons)),
		}
		if suggestion.Kind != "" {
			kind := apigen.MediaKind(suggestion.Kind)
			item.Kind = &kind
		}
		if suggestion.FreeKnown {
			item.FreeBytes = &suggestion.Free
		}
		for _, reason := range suggestion.Reasons {
			item.Reasons = append(item.Reasons, apigen.RootFolderSuggestionReason(reason))
		}
		response.Items = append(response.Items, item)
	}
	for _, skipped := range suggestions.Skipped {
		response.Skipped = append(response.Skipped, apigen.SkippedFolder{Path: skipped.Path, Reason: apigen.SkippedFolderReason(skipped.Reason)})
	}

	return response, nil
}
