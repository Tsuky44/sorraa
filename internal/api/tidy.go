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
	// The removal run in the background (ADR 0075).
	StartDeletion(ctx context.Context, req app.TidyDeleteRequest) (app.TidyDeletion, error)
	LatestDeletion() (app.TidyDeletion, bool)
	StopDeletion(id int64) (app.TidyDeletion, error)
	Schedule(ctx context.Context) (app.TidySchedule, error)
	SetSchedule(ctx context.Context, every app.TidyEvery) (app.TidySchedule, error)
	Ignore(ctx context.Context, items []app.TidyIgnoreItem) (int, error)
	Ignored(ctx context.Context, before int64, limit int) (app.TidyIgnorePage, error)
	Unignore(ctx context.Context, id int64) error
	ClearIgnored(ctx context.Context) error
}

// tidyIgnoresPage is how many ignored findings a page holds when the
// client does not say.
const tidyIgnoresPage = 50

func (s *server) ListLibraryTidyIgnores(ctx context.Context, request apigen.ListLibraryTidyIgnoresRequestObject) (apigen.ListLibraryTidyIgnoresResponseObject, error) {
	before, err := decodeCursor(request.Params.Cursor)
	if err != nil {
		return nil, err
	}
	limit := tidyIgnoresPage
	if request.Params.Limit != nil {
		limit = *request.Params.Limit
	}
	page, err := s.Tidy.Ignored(ctx, before, limit)
	if err != nil {
		return nil, err
	}

	out := apigen.ListLibraryTidyIgnores200JSONResponse{Items: make([]apigen.LibraryTidyIgnore, 0, len(page.Items)), Total: page.Total}
	for _, ignore := range page.Items {
		out.Items = append(out.Items, apigen.LibraryTidyIgnore{
			Id: ignore.ID, RootFolderId: ignore.RootFolderID, RootPath: ignore.RootPath, Path: ignore.Path, IsDir: ignore.IsDir,
			Category: apigen.TidyCategory(ignore.Category), MediaTitle: optional(ignore.MediaTitle), KeptPath: optional(ignore.KeptPath),
			IgnoredAt: ignore.IgnoredAt,
		})
	}
	if page.Next != 0 {
		next := encodeCursor(page.Next)
		out.NextCursor = &next
	}

	return out, nil
}

func (s *server) IgnoreLibraryTidyItems(ctx context.Context, request apigen.IgnoreLibraryTidyItemsRequestObject) (apigen.IgnoreLibraryTidyItemsResponseObject, error) {
	if request.Body == nil {
		return nil, fmt.Errorf("%w: no body", core.ErrInvalid)
	}
	items := make([]app.TidyIgnoreItem, 0, len(request.Body.Items))
	for _, item := range request.Body.Items {
		entry := app.TidyIgnoreItem{RootFolderID: item.RootFolderId, Path: item.Path, Category: app.TidyCategory(item.Category)}
		if item.IsDir != nil {
			entry.IsDir = *item.IsDir
		}
		if item.MediaTitle != nil {
			entry.MediaTitle = *item.MediaTitle
		}
		if item.KeptPath != nil {
			entry.KeptPath = *item.KeptPath
		}
		items = append(items, entry)
	}
	ignored, err := s.Tidy.Ignore(ctx, items)
	if err != nil {
		return nil, err
	}

	return apigen.IgnoreLibraryTidyItems200JSONResponse{Ignored: ignored}, nil
}

func (s *server) DeleteLibraryTidyIgnore(ctx context.Context, request apigen.DeleteLibraryTidyIgnoreRequestObject) (apigen.DeleteLibraryTidyIgnoreResponseObject, error) {
	if err := s.Tidy.Unignore(ctx, request.TidyIgnoreId); err != nil {
		return nil, err
	}

	return apigen.DeleteLibraryTidyIgnore204Response{}, nil
}

func (s *server) ClearLibraryTidyIgnores(ctx context.Context, _ apigen.ClearLibraryTidyIgnoresRequestObject) (apigen.ClearLibraryTidyIgnoresResponseObject, error) {
	if err := s.Tidy.ClearIgnored(ctx); err != nil {
		return nil, err
	}

	return apigen.ClearLibraryTidyIgnores204Response{}, nil
}

// LibraryRenamer is the port to previewing and applying bulk naming changes
// across existing library files (EF-31).
type LibraryRenamer interface {
	Run(ctx context.Context, req app.RenameRequest) (app.RenameReport, error)
	StartRun(ctx context.Context, req app.RenameRequest) (app.RenameRun, error)
	LatestRun() (app.RenameRun, bool)
	StopRun(id int64) (app.RenameRun, error)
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
		tidyFactsOut(&out, item)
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
		Ignored:      report.Ignored,
	}
}

// tidyFactsOut adds what a finding says of its two files and why one is kept
// (ADR 0052); what is not known is left out.
func tidyFactsOut(out *apigen.LibraryTidyItem, item app.TidyItem) {
	positive := func(value int) *int {
		if value <= 0 {
			return nil
		}

		return &value
	}
	languages := func(list []string) *[]string {
		if len(list) == 0 {
			return nil
		}
		clone := append([]string{}, list...)

		return &clone
	}

	if item.UnitID != 0 {
		out.UnitTitle = optional(item.UnitTitle)
		if item.EpisodeNumber > 0 {
			season, episode := item.SeasonNumber, item.EpisodeNumber
			out.SeasonNumber, out.EpisodeNumber = &season, &episode
		}
	}
	out.CandidateResolution = positive(item.CandidateResolution)
	out.CandidateLanguages = languages(item.CandidateLanguages)
	if item.CandidateScored {
		score := item.CandidateFormatScore
		out.CandidateFormatScore = &score
	}
	out.ProfileName = optional(item.ProfileName)

	if item.KeptPath == "" {
		return
	}
	if item.KeptRootFolderID != 0 {
		root := item.KeptRootFolderID
		out.KeptRootFolderId = &root
		out.KeptRootPath = optional(item.KeptRootPath)
	}
	out.KeptResolution = positive(item.KeptResolution)
	out.KeptLanguages = languages(item.KeptLanguages)
	if item.KeptMediaFileID != 0 {
		id, score := item.KeptMediaFileID, item.KeptFormatScore
		out.KeptMediaFileId, out.KeptFormatScore = &id, &score
	}
	if item.KeptBecause != "" {
		reason := apigen.TidyKeptReason(item.KeptBecause)
		out.KeptBecause = &reason
	}
	if item.KeptBecause == app.TidyKeptLibraryFile && item.CandidateScored {
		better := item.FoundBetter
		out.FoundBetter = &better
		rejections := make([]apigen.Rejection, 0, len(item.FoundRejections))
		for _, rejection := range item.FoundRejections {
			rejections = append(rejections, rejectionOut(rejection))
		}
		out.FoundRejections = &rejections
	}
}

func (s *server) DeleteLibraryTidyItems(ctx context.Context, request apigen.DeleteLibraryTidyItemsRequestObject) (apigen.DeleteLibraryTidyItemsResponseObject, error) {
	asked, err := tidyDeleteRequestIn(request.Body)
	if err != nil {
		return nil, err
	}
	report, err := s.Tidy.Delete(ctx, asked)
	if err != nil {
		return nil, err
	}

	return apigen.DeleteLibraryTidyItems200JSONResponse(tidyDeleteReportOut(report)), nil
}

func (s *server) StartLibraryTidyDeletion(
	ctx context.Context, request apigen.StartLibraryTidyDeletionRequestObject,
) (apigen.StartLibraryTidyDeletionResponseObject, error) {
	asked, err := tidyDeleteRequestIn(request.Body)
	if err != nil {
		return nil, err
	}
	run, err := s.Tidy.StartDeletion(ctx, asked)
	if err != nil {
		return nil, err
	}

	return apigen.StartLibraryTidyDeletion202JSONResponse(tidyDeletionOut(run)), nil
}

func (s *server) GetLatestLibraryTidyDeletion(
	context.Context, apigen.GetLatestLibraryTidyDeletionRequestObject,
) (apigen.GetLatestLibraryTidyDeletionResponseObject, error) {
	run, ok := s.Tidy.LatestDeletion()
	if !ok {
		return nil, core.ErrTidyDeletionNotFound
	}

	return apigen.GetLatestLibraryTidyDeletion200JSONResponse(tidyDeletionOut(run)), nil
}

func (s *server) StopLibraryTidyDeletion(
	_ context.Context, request apigen.StopLibraryTidyDeletionRequestObject,
) (apigen.StopLibraryTidyDeletionResponseObject, error) {
	run, err := s.Tidy.StopDeletion(request.TidyDeletionRunId)
	if err != nil {
		return nil, err
	}

	return apigen.StopLibraryTidyDeletion202JSONResponse(tidyDeletionOut(run)), nil
}

func tidyDeleteRequestIn(body *apigen.LibraryTidyDeleteRequest) (app.TidyDeleteRequest, error) {
	if body == nil {
		return app.TidyDeleteRequest{}, fmt.Errorf("%w: no body", core.ErrInvalid)
	}
	asked := app.TidyDeleteRequest{
		Permanent: body.Permanent != nil && *body.Permanent,
		Items:     make([]app.TidyDeleteItem, 0, len(body.Items)),
	}
	for _, item := range body.Items {
		entry := app.TidyDeleteItem{
			RootFolderID: item.RootFolderId,
			Path:         item.Path,
			IsDir:        item.IsDir != nil && *item.IsDir,
		}
		if item.MediaFileId != nil {
			entry.MediaFileID = *item.MediaFileId
		}
		if item.Replacement != nil {
			entry.Replacement = &app.TidyReplacement{RootFolderID: item.Replacement.RootFolderId, Path: item.Replacement.Path}
		}
		asked.Items = append(asked.Items, entry)
	}

	return asked, nil
}

func tidyDeleteReportOut(report app.TidyDeleteReport) apigen.LibraryTidyDeleteReport {
	failed := make([]apigen.LibraryTidyFailure, 0, len(report.Failed))
	for _, f := range report.Failed {
		failed = append(failed, apigen.LibraryTidyFailure{
			RootFolderId: f.RootFolderID,
			Path:         f.Path,
			Error:        f.Error,
		})
	}

	return apigen.LibraryTidyDeleteReport{
		Deleted:    report.Deleted,
		Replaced:   report.Replaced,
		BytesFreed: report.BytesFreed,
		Failed:     failed,
	}
}

func tidyDeleteItemOut(item app.TidyDeleteItem) apigen.LibraryTidyDeleteItem {
	out := apigen.LibraryTidyDeleteItem{RootFolderId: item.RootFolderID, Path: item.Path}
	if item.IsDir {
		out.IsDir = &item.IsDir
	}
	if item.MediaFileID != 0 {
		out.MediaFileId = &item.MediaFileID
	}
	if item.Replacement != nil {
		out.Replacement = &apigen.LibraryTidyReplacement{RootFolderId: item.Replacement.RootFolderID, Path: item.Replacement.Path}
	}

	return out
}

func tidyDeletionOut(run app.TidyDeletion) apigen.LibraryTidyDeletionRun {
	out := apigen.LibraryTidyDeletionRun{
		Id:         run.ID,
		Status:     apigen.TidyDeletionRunStatus(run.Status),
		Permanent:  run.Permanent,
		Stopping:   run.Stopping,
		StartedAt:  run.StartedAt,
		DurationMs: run.Elapsed.Milliseconds(),
		Done:       run.Done,
		Total:      run.Total,
		Deleted:    run.Deleted,
		Replaced:   run.Replaced,
		Failed:     run.Failed,
		BytesFreed: run.BytesFreed,
		Copied:     run.Copied,
		Recent:     make([]apigen.LibraryTidyDeletionEntry, 0, len(run.Recent)),
	}
	if !run.EndedAt.IsZero() {
		out.EndedAt = &run.EndedAt
	}
	if run.Current != nil {
		current := tidyDeleteItemOut(*run.Current)
		taken := run.CurrentElapsed.Milliseconds()
		out.Current, out.CurrentDurationMs = &current, &taken
	}
	if run.Copy != nil {
		out.Copy = &apigen.TrashCopy{Written: run.Copy.Written, Size: run.Copy.Size, Flushing: run.Copy.Flushing}
	}
	for _, entry := range run.Recent {
		recent := apigen.LibraryTidyDeletionEntry{
			RootFolderId: entry.Item.RootFolderID, Path: entry.Item.Path, IsDir: entry.Item.IsDir,
			Replaced: entry.Item.Replacement != nil && entry.Error == "", BytesFreed: entry.BytesFreed,
			DurationMs: entry.Elapsed.Milliseconds(), Copied: entry.Copied,
		}
		if entry.Error != "" {
			recent.Error = &entry.Error
		}
		out.Recent = append(out.Recent, recent)
	}
	if run.Report != nil {
		report := tidyDeleteReportOut(*run.Report)
		out.Report = &report
	}

	return out
}

func (s *server) RenameLibrary(ctx context.Context, request apigen.RenameLibraryRequestObject) (apigen.RenameLibraryResponseObject, error) {
	report, err := s.Renamer.Run(ctx, renameRequestIn(request.Body))
	if err != nil {
		return nil, err
	}

	return apigen.RenameLibrary200JSONResponse(renameReportOut(report)), nil
}

func (s *server) StartLibraryRename(ctx context.Context, request apigen.StartLibraryRenameRequestObject) (apigen.StartLibraryRenameResponseObject, error) {
	run, err := s.Renamer.StartRun(ctx, renameRequestIn(request.Body))
	if err != nil {
		return nil, err
	}

	return apigen.StartLibraryRename202JSONResponse(renameRunOut(run)), nil
}

func (s *server) GetLatestLibraryRename(_ context.Context, _ apigen.GetLatestLibraryRenameRequestObject) (apigen.GetLatestLibraryRenameResponseObject, error) {
	run, ok := s.Renamer.LatestRun()
	if !ok {
		return nil, core.ErrRenameRunNotFound
	}

	return apigen.GetLatestLibraryRename200JSONResponse(renameRunOut(run)), nil
}

func (s *server) StopLibraryRename(_ context.Context, request apigen.StopLibraryRenameRequestObject) (apigen.StopLibraryRenameResponseObject, error) {
	run, err := s.Renamer.StopRun(request.RenameRunId)
	if err != nil {
		return nil, err
	}

	return apigen.StopLibraryRename202JSONResponse(renameRunOut(run)), nil
}

func renameRequestIn(body *apigen.LibraryRenameRequest) app.RenameRequest {
	var asked app.RenameRequest
	if body == nil {
		return asked
	}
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
			asked.Targets = append(asked.Targets, app.RenameTarget{RootFolderID: target.RootFolderId, From: target.From})
		}
	}

	return asked
}

func renameRunOut(run app.RenameRun) apigen.LibraryRenameRun {
	out := apigen.LibraryRenameRun{
		Id:            run.ID,
		Status:        apigen.RenameRunStatus(run.Status),
		Step:          apigen.RenameRunStep(run.Step),
		Apply:         run.Apply,
		Stopping:      run.Stopping,
		StartedAt:     run.StartedAt,
		StepStartedAt: run.StepStartedAt,
		DurationMs:    run.Elapsed.Milliseconds(),
		Done:          run.Done,
		Total:         run.Total,
		Renamed:       run.Renamed,
		Failed:        run.Failed,
		Movies:        run.Movies,
		Series:        run.Series,
		Episodes:      run.Episodes,
		Recent:        make([]apigen.LibraryRenameItem, 0, len(run.Recent)),
	}
	if !run.EndedAt.IsZero() {
		out.EndedAt = &run.EndedAt
	}
	if run.Current != nil {
		current := renameItemOut(*run.Current)
		out.Current = &current
	}
	for _, item := range run.Recent {
		out.Recent = append(out.Recent, renameItemOut(item))
	}
	if run.Report != nil {
		report := renameReportOut(*run.Report)
		out.Report = &report
	}
	if run.Error != "" {
		out.Error = &run.Error
	}

	return out
}

func renameReportOut(report app.RenameReport) apigen.LibraryRenameReport {
	items := make([]apigen.LibraryRenameItem, 0, len(report.Items))
	for _, item := range report.Items {
		items = append(items, renameItemOut(item))
	}

	return apigen.LibraryRenameReport{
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
	}
}

func renameItemOut(item app.RenameItem) apigen.LibraryRenameItem {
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
	if item.Episodes > 0 {
		out.Episodes = &item.Episodes
	}

	return out
}
