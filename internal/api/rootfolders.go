package api

import (
	"context"
	"fmt"
	"strconv"

	"github.com/Tsuky44/sorraa/internal/api/apigen"
	"github.com/Tsuky44/sorraa/internal/core"
)

// RootFolders is the port to the root folder use cases.
type RootFolders interface {
	Add(ctx context.Context, path string, defaultFor []core.MediaKind) (core.RootFolder, error)
	List(ctx context.Context) ([]core.RootFolder, error)
	SetDefaults(ctx context.Context, id int64, kinds []core.MediaKind) (core.RootFolder, error)
	Remove(ctx context.Context, id int64) error
}

func (s *server) ListRootFolders(ctx context.Context, _ apigen.ListRootFoldersRequestObject) (apigen.ListRootFoldersResponseObject, error) {
	folders, err := s.rootFolders.List(ctx)
	if err != nil {
		return nil, err
	}

	response := apigen.ListRootFolders200JSONResponse{Items: make([]apigen.RootFolder, 0, len(folders))}
	for _, folder := range folders {
		response.Items = append(response.Items, toRootFolder(folder))
	}

	return response, nil
}

func (s *server) AddRootFolder(ctx context.Context, request apigen.AddRootFolderRequestObject) (apigen.AddRootFolderResponseObject, error) {
	if request.Body == nil {
		return nil, fmt.Errorf("%w: no body", core.ErrInvalid)
	}
	var defaultFor []apigen.MediaKind
	if request.Body.DefaultFor != nil {
		defaultFor = *request.Body.DefaultFor
	}

	folder, err := s.rootFolders.Add(ctx, request.Body.Path, toKinds(defaultFor))
	if err != nil {
		return nil, err
	}
	location := BasePath + "/root-folders/" + strconv.FormatInt(folder.ID, 10)

	return apigen.AddRootFolder201JSONResponse{
		Body:    toRootFolder(folder),
		Headers: apigen.AddRootFolder201ResponseHeaders{Location: &location},
	}, nil
}

func (s *server) UpdateRootFolder(ctx context.Context, request apigen.UpdateRootFolderRequestObject) (apigen.UpdateRootFolderResponseObject, error) {
	if request.Body == nil || request.Body.DefaultFor == nil {
		return nil, fmt.Errorf("%w: nothing to change", core.ErrInvalid)
	}

	folder, err := s.rootFolders.SetDefaults(ctx, request.RootFolderId, toKinds(*request.Body.DefaultFor))
	if err != nil {
		return nil, err
	}

	return apigen.UpdateRootFolder200JSONResponse(toRootFolder(folder)), nil
}

func (s *server) RemoveRootFolder(ctx context.Context, request apigen.RemoveRootFolderRequestObject) (apigen.RemoveRootFolderResponseObject, error) {
	if err := s.rootFolders.Remove(ctx, request.RootFolderId); err != nil {
		return nil, err
	}

	return apigen.RemoveRootFolder204Response{}, nil
}

func toKinds(kinds []apigen.MediaKind) []core.MediaKind {
	out := make([]core.MediaKind, 0, len(kinds))
	for _, kind := range kinds {
		out = append(out, core.MediaKind(kind))
	}

	return out
}

func toRootFolder(folder core.RootFolder) apigen.RootFolder {
	out := apigen.RootFolder{Id: folder.ID, Path: folder.Path, DefaultFor: make([]apigen.MediaKind, 0, len(folder.DefaultFor))}
	for _, kind := range folder.DefaultFor {
		out.DefaultFor = append(out.DefaultFor, apigen.MediaKind(kind))
	}

	return out
}
