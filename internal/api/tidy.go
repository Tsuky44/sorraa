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
	StartScan(ctx context.Context, scheduled bool) app.TidyScan
	LatestScan() (app.TidyScan, bool)
	Delete(ctx context.Context, req app.TidyDeleteRequest) (app.TidyDeleteReport, error)
	Schedule(ctx context.Context) (app.TidySchedule, error)
	SetSchedule(ctx context.Context, every app.TidyEvery) (app.TidySchedule, error)
}

// LibraryRenamer is the port to previewing and applying bulk naming changes
// across existing library files (EF-31).
type LibraryRenamer interface {
	Run(ctx context.Context, req app.RenameRequest) (app.RenameReport, error)
}

func (s *server) ScanLibraryTidy(ctx context.Context, _ apigen.ScanLibraryTidyRequestObject) (apigen.ScanLibraryTidyResponseObject, error) {
	return apigen.ScanLibraryTidy202JSONResponse(tidyScanOut(s.Tidy.StartScan(ctx, false))), nil
}

func (s *server) GetLatestLibraryTidyScan(_ context.Context, _ apigen.GetLatestLibraryTidyScanRequestObject) (apigen.GetLatestLibraryTidyScanResponseObject, error) {
	scan, ok := s.Tidy.LatestScan()
	if !ok {
		return nil, core.ErrTidyScanNotFound
	}

	return apigen.GetLatestLibraryTidyScan200JSONResponse(tidyScanOut(scan)), nil
}

func (s *server) GetLibraryTidySchedule(ctx context.Context, _ apigen.GetLibraryTidyScheduleRequestObject) (apigen.GetLibraryTidyScheduleResponseObject, error) {
	schedule, err := s.Tidy.Schedule(ctx)
	if err != nil {
		return nil, err
	}

	return apigen.GetLibraryTidySchedule200JSONResponse(tidyScheduleOut(schedule)), nil
}

func (s *server) SetLibraryTidySchedule(ctx context.Context, request apigen.SetLibraryTidyScheduleRequestObject) (apigen.SetLibraryTidyScheduleResponseObject, error) {
	if request.Body == nil {
		return nil, fmt.Errorf("%w: no body", core.ErrInvalid)
	}
	schedule, err := s.Tidy.SetSchedule(ctx, app.TidyEvery(request.Body.Every))
	if err != nil {
		return nil, err
	}

	return apigen.SetLibraryTidySchedule200JSONResponse(tidyScheduleOut(schedule)), nil
}

func tidyScheduleOut(schedule app.TidySchedule) apigen.LibraryTidySchedule {
	out := apigen.LibraryTidySchedule{Every: apigen.TidyScanEvery(schedule.Every)}
	if !schedule.LastScanAt.IsZero() {
		out.LastScanAt = &schedule.LastScanAt
	}
	if !schedule.NextScanAt.IsZero() {
		out.NextScanAt = &schedule.NextScanAt
	}

	return out
}

func tidyScanOut(scan app.TidyScan) apigen.LibraryTidyScan {
	out := apigen.LibraryTidyScan{
		Id:         scan.ID,
		Status:     apigen.TidyScanStatus(scan.Status),
		Step:       apigen.TidyScanStep(scan.Step),
		Scheduled:  scan.Scheduled,
		StartedAt:  scan.StartedAt,
		DurationMs: scan.Elapsed.Milliseconds(),
		MediaRead:  scan.Media,
		Roots:      make([]apigen.LibraryTidyRootProgress, 0, len(scan.Roots)),
		Found:      tidyCountsOut(scan.Found),
		FoundBytes: scan.FoundBytes,
	}
	if !scan.EndedAt.IsZero() {
		out.EndedAt = &scan.EndedAt
	}
	for _, root := range scan.Roots {
		out.Roots = append(out.Roots, apigen.LibraryTidyRootProgress{
			RootFolderId: root.RootFolderID, Path: root.Path, Folders: root.Folders,
			FoldersDone: root.FoldersDone, Files: root.Files, Skipped: root.Skipped,
		})
	}
	if scan.Current != "" {
		out.Current = &scan.Current
	}
	if scan.Error != "" {
		out.Error = &scan.Error
	}
	if scan.Report != nil {
		report := tidyReportOut(*scan.Report)
		out.Report = &report
	}

	return out
}

func tidyCountsOut(counts map[app.TidyCategory]int) apigen.LibraryTidyCounts {
	return apigen.LibraryTidyCounts{
		Duplicate:        counts[app.TidyDuplicate],
		IdenticalQuality: counts[app.TidyIdenticalVersion],
		Sample:           counts[app.TidySample],
		Extra:            counts[app.TidyExtra],
		Orphan:           counts[app.TidyOrphan],
		EmptyDir:         counts[app.TidyEmptyDir],
	}
}

func tidyReportOut(report app.TidyReport) apigen.LibraryTidyReport {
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

	return apigen.LibraryTidyReport{
		Items:        items,
		Counts:       tidyCountsOut(report.Counts),
		TotalBytes:   report.TotalBytes,
		Truncated:    report.Truncated,
		SkippedRoots: append([]string{}, report.SkippedRoots...),
		RootsScanned: report.RootsScanned,
		MediaScanned: report.MediaScanned,
	}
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
