package api

import (
	"context"

	"github.com/Tsuky44/sorraa/internal/api/apigen"
	"github.com/Tsuky44/sorraa/internal/app"
)

// Rescan is the port to the comparison of the whole library with the disk.
type Rescan interface {
	Rescan(ctx context.Context, apply bool) (app.RescanReport, error)
}

func (s *server) RescanLibrary(ctx context.Context, request apigen.RescanLibraryRequestObject) (apigen.RescanLibraryResponseObject, error) {
	apply := request.Body != nil && request.Body.Apply != nil && *request.Body.Apply
	report, err := s.Rescan.Rescan(ctx, apply)
	if err != nil {
		return nil, err
	}
	// The files were looked at again: the health says what is left.
	if apply {
		if _, err := s.Health.Check(ctx); err != nil {
			return nil, err
		}
	}

	out := apigen.RescanLibrary200JSONResponse{
		Applied: report.Applied, FilesGone: report.FilesGone, MediaScanned: report.MediaScanned, RootsScanned: report.RootsScanned,
		SkippedRoots: append([]string{}, report.SkippedRoots...),
		GoneExamples: make([]apigen.RescanGoneFile, 0, len(report.GoneExamples)),
		MediaRemoved: make([]apigen.RescanRemovedMedia, 0, len(report.MediaRemoved)),
		FilesLinked:  report.FilesLinked,
		MediaLinked:  make([]apigen.RescanLinkedMedia, 0, len(report.MediaLinked)),
	}
	for _, gone := range report.GoneExamples {
		out.GoneExamples = append(out.GoneExamples, apigen.RescanGoneFile{MediaId: gone.MediaID, Path: gone.Path, Title: gone.Title})
	}
	for _, orphan := range report.MediaRemoved {
		item := apigen.RescanRemovedMedia{Id: orphan.MediaID, Kind: apigen.MediaKind(orphan.Kind), Title: orphan.Title}
		if orphan.Year != 0 {
			item.Year = &orphan.Year
		}
		out.MediaRemoved = append(out.MediaRemoved, item)
	}

	for _, linked := range report.MediaLinked {
		item := apigen.RescanLinkedMedia{Id: linked.MediaID, Kind: apigen.MediaKind(linked.Kind), Title: linked.Title, Files: linked.Files}
		if linked.Order != "" {
			item.Order = &linked.Order
		}
		out.MediaLinked = append(out.MediaLinked, item)
	}

	return out, nil
}
