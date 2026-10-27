package api

import (
	"context"

	"github.com/Tsuky44/sorraa/internal/api/apigen"
	"github.com/Tsuky44/sorraa/internal/app"
)

// Rescan is the port to the comparison of the whole library with the disk.
type Rescan interface {
	Rescan(ctx context.Context, request app.RescanRequest) (app.RescanReport, error)
}

func (s *server) RescanLibrary(ctx context.Context, request apigen.RescanLibraryRequestObject) (apigen.RescanLibraryResponseObject, error) {
	var asked app.RescanRequest
	if body := request.Body; body != nil {
		asked.Apply = body.Apply != nil && *body.Apply
		asked.AddTitles = body.AddTitles != nil && *body.AddTitles
	}
	report, err := s.Rescan.Rescan(ctx, asked)
	if err != nil {
		return nil, err
	}
	// The files were looked at again: the health says what is left.
	if asked.Apply {
		if _, err := s.Health.Check(ctx); err != nil {
			return nil, err
		}
	}

	out := apigen.RescanLibrary200JSONResponse{
		Applied: report.Applied, FilesGone: report.FilesGone, MediaScanned: report.MediaScanned, RootsScanned: report.RootsScanned,
		SkippedRoots:      append([]string{}, report.SkippedRoots...),
		GoneExamples:      make([]apigen.RescanGoneFile, 0, len(report.GoneExamples)),
		MediaRemoved:      make([]apigen.RescanRemovedMedia, 0, len(report.MediaRemoved)),
		FilesLinked:       report.FilesLinked,
		MediaLinked:       make([]apigen.RescanLinkedMedia, 0, len(report.MediaLinked)),
		MediaUnmatched:    make([]apigen.RescanUnmatchedFolder, 0, len(report.MediaUnmatched)),
		TitlesAdded:       make([]apigen.RescanAddedTitle, 0, len(report.TitlesAdded)),
		FoldersUnresolved: make([]apigen.RescanUnresolvedFolder, 0, len(report.FoldersUnresolved)),
		Titles:            apigen.RescanTitleCounts{Movies: report.Movies, Series: report.Series},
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
	for _, unmatched := range report.MediaUnmatched {
		item := apigen.RescanUnmatchedFolder{
			MediaId: unmatched.MediaID, Kind: apigen.MediaKind(unmatched.Kind), Title: unmatched.Title, Folder: unmatched.Folder,
			Videos: unmatched.Videos, Examples: append([]string{}, unmatched.Examples...),
		}
		if unmatched.Error != "" {
			item.Error = &unmatched.Error
		}
		out.MediaUnmatched = append(out.MediaUnmatched, item)
	}
	for _, added := range report.TitlesAdded {
		item := apigen.RescanAddedTitle{
			Kind: apigen.MediaKind(added.Kind), TmdbId: added.TMDBID, Title: added.Title, Folders: append([]string{}, added.Folders...), Exact: added.Exact,
		}
		if added.Year != 0 {
			item.Year = &added.Year
		}
		if added.MediaID != 0 {
			item.MediaId, item.Files = &added.MediaID, &added.Files
		}
		out.TitlesAdded = append(out.TitlesAdded, item)
	}
	for _, unresolved := range report.FoldersUnresolved {
		item := apigen.RescanUnresolvedFolder{
			RootFolderId: unresolved.RootFolderID, Folder: unresolved.Folder, Reason: apigen.RescanUnresolvedFolderReason(unresolved.Reason),
		}
		if unresolved.Likely != "" {
			item.Likely = &unresolved.Likely
		}
		if unresolved.Error != "" {
			item.Error = &unresolved.Error
		}
		out.FoldersUnresolved = append(out.FoldersUnresolved, item)
	}

	return out, nil
}
