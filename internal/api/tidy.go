package api

import (
	"context"
	"fmt"

	"github.com/Tsuky44/sorraa/internal/api/apigen"
	"github.com/Tsuky44/sorraa/internal/app"
	"github.com/Tsuky44/sorraa/internal/core"
)

// LibraryTidy is the port to detecting and removing duplicates and unused
// files across the library (EA-11).
type LibraryTidy interface {
	Scan(ctx context.Context) (app.TidyReport, error)
	Delete(ctx context.Context, req app.TidyDeleteRequest) (app.TidyDeleteReport, error)
}

// LibraryRenamer is the port to previewing and applying bulk naming changes
// across existing library files (EF-31).
type LibraryRenamer interface {
	Run(ctx context.Context, req app.RenameRequest) (app.RenameReport, error)
}

func (s *server) ScanLibraryTidy(ctx context.Context, _ apigen.ScanLibraryTidyRequestObject) (apigen.ScanLibraryTidyResponseObject, error) {
	report, err := s.Tidy.Scan(ctx)
	if err != nil {
		return nil, err
	}

	items := make([]apigen.LibraryTidyItem, 0, len(report.Items))
	for _, item := range report.Items {
		out := apigen.LibraryTidyItem{
			RootFolderId: item.RootFolderID,
			RootPath:     item.RootPath,
			Path:         item.Path,
			IsDir:        item.IsDir,
			Category:     apigen.TidyCategory(item.Category),
			Size:         item.Size,
		}
		if item.MediaID != 0 {
			out.MediaId = &item.MediaID
			kind := apigen.MediaKind(item.MediaKind)
			out.MediaKind = &kind
			out.MediaTitle = &item.MediaTitle
		}
		if item.MediaFileID != 0 {
			out.MediaFileId = &item.MediaFileID
		}
		if item.KeptPath != "" {
			out.KeptPath = &item.KeptPath
			out.KeptSize = &item.KeptSize
		}
		if item.KeptQuality != "" {
			q := string(item.KeptQuality)
			out.KeptQuality = &q
		}
		if item.CandidateQuality != "" {
			q := string(item.CandidateQuality)
			out.CandidateQuality = &q
		}
		if item.NonVideoFiles > 0 {
			out.NonVideoFiles = &item.NonVideoFiles
		}
		items = append(items, out)
	}

	return apigen.ScanLibraryTidy200JSONResponse{
		Items: items,
		Counts: apigen.LibraryTidyCounts{
			Duplicate:        report.Counts[app.TidyDuplicate],
			IdenticalQuality: report.Counts[app.TidyIdenticalVersion],
			Sample:           report.Counts[app.TidySample],
			Extra:            report.Counts[app.TidyExtra],
			Orphan:           report.Counts[app.TidyOrphan],
			EmptyDir:         report.Counts[app.TidyEmptyDir],
		},
		TotalBytes:   report.TotalBytes,
		Truncated:    report.Truncated,
		SkippedRoots: append([]string{}, report.SkippedRoots...),
		RootsScanned: report.RootsScanned,
		MediaScanned: report.MediaScanned,
	}, nil
}

func (s *server) DeleteLibraryTidyItems(ctx context.Context, request apigen.DeleteLibraryTidyItemsRequestObject) (apigen.DeleteLibraryTidyItemsResponseObject, error) {
	if request.Body == nil {
		return nil, fmt.Errorf("%w: no body", core.ErrInvalid)
	}
	asked := app.TidyDeleteRequest{
		Permanent: request.Body.Permanent != nil && *request.Body.Permanent,
		Items:     make([]app.TidyDeleteItem, 0, len(request.Body.Items)),
	}
	for _, item := range request.Body.Items {
		entry := app.TidyDeleteItem{
			RootFolderID: item.RootFolderId,
			Path:         item.Path,
			IsDir:        item.IsDir != nil && *item.IsDir,
		}
		if item.MediaFileId != nil {
			entry.MediaFileID = *item.MediaFileId
		}
		asked.Items = append(asked.Items, entry)
	}

	report, err := s.Tidy.Delete(ctx, asked)
	if err != nil {
		return nil, err
	}

	failed := make([]apigen.LibraryTidyFailure, 0, len(report.Failed))
	for _, f := range report.Failed {
		failed = append(failed, apigen.LibraryTidyFailure{
			RootFolderId: f.RootFolderID,
			Path:         f.Path,
			Error:        f.Error,
		})
	}

	return apigen.DeleteLibraryTidyItems200JSONResponse{
		Deleted:    report.Deleted,
		BytesFreed: report.BytesFreed,
		Failed:     failed,
	}, nil
}

func (s *server) RenameLibrary(ctx context.Context, request apigen.RenameLibraryRequestObject) (apigen.RenameLibraryResponseObject, error) {
	var asked app.RenameRequest
	if body := request.Body; body != nil {
		asked.Apply = body.Apply != nil && *body.Apply
		if body.Kind != nil {
			asked.Kind = core.MediaKind(*body.Kind)
		}
		if body.MediaId != nil {
			asked.MediaID = *body.MediaId
		}
		if body.Targets != nil {
			asked.Targets = make([]app.RenameTarget, 0, len(*body.Targets))
			for _, target := range *body.Targets {
				asked.Targets = append(asked.Targets, app.RenameTarget{
					RootFolderID: target.RootFolderId,
					From:         target.From,
				})
			}
		}
	}

	report, err := s.Renamer.Run(ctx, asked)
	if err != nil {
		return nil, err
	}

	items := make([]apigen.LibraryRenameItem, 0, len(report.Items))
	for _, item := range report.Items {
		out := apigen.LibraryRenameItem{
			MediaId:      item.MediaID,
			MediaKind:    apigen.MediaKind(item.MediaKind),
			MediaTitle:   item.MediaTitle,
			RootFolderId: item.RootFolderID,
			RootPath:     item.RootPath,
			From:         item.From,
			To:           item.To,
			Status:       apigen.RenameStatus(item.Status),
		}
		if item.Reason != "" {
			out.Reason = &item.Reason
		}
		items = append(items, out)
	}

	return apigen.RenameLibrary200JSONResponse{
		Applied:      report.Applied,
		Naming:       fromNaming(report.Naming),
		MediaScanned: report.MediaScanned,
		FilesScanned: report.FilesScanned,
		Unchanged:    report.Unchanged,
		Ready:        report.Ready,
		Conflicts:    report.Conflicts,
		Missing:      report.Missing,
		Renamed:      report.Renamed,
		Failed:       report.Failed,
		Truncated:    report.Truncated,
		SkippedRoots: append([]string{}, report.SkippedRoots...),
		Items:        items,
	}, nil
}
