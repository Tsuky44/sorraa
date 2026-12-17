package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Tsuky44/sorraa/internal/core"
	"github.com/Tsuky44/sorraa/internal/store/sqlcgen"
)

const (
	// maxPlannedOperations bounds the operations settled at one start.
	maxPlannedOperations = 10000
	// maxPathMappings bounds the list of path mappings.
	maxPathMappings = 500
)

// PlanFileOperation records a file operation about to run (ADR 0016).
func (s *Store) PlanFileOperation(ctx context.Context, operation core.FileOperation, at time.Time) (int64, error) {
	var id int64
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		var err error
		id, err = sqlcgen.New(tx).InsertFileOperation(ctx, sqlcgen.InsertFileOperationParams{
			Kind:        string(operation.Kind),
			Source:      operation.Source,
			Destination: operation.Destination,
			PlannedAt:   at.Unix(),
		})
		if err != nil {
			return fmt.Errorf("insert file operation: %w", err)
		}

		return nil
	})

	return id, err
}

// CloseFileOperation records the end of a file operation: done, or failed
// when failure is not empty.
func (s *Store) CloseFileOperation(ctx context.Context, id int64, failure string, at time.Time) error {
	state := "done"
	if failure != "" {
		state = "failed"
	}

	return s.inTx(ctx, func(tx *sql.Tx) error {
		err := sqlcgen.New(tx).CloseFileOperation(ctx, sqlcgen.CloseFileOperationParams{State: state, Error: failure, EndedAt: at.Unix(), ID: id})
		if err != nil {
			return fmt.Errorf("close file operation %d: %w", id, err)
		}

		return nil
	})
}

// PlannedFileOperations returns the file operations that never ended.
func (s *Store) PlannedFileOperations(ctx context.Context) ([]core.FileOperation, error) {
	rows, err := s.reader().ListPlannedFileOperations(ctx, maxPlannedOperations)
	if err != nil {
		return nil, fmt.Errorf("select planned file operations: %w", err)
	}

	operations := make([]core.FileOperation, 0, len(rows))
	for _, row := range rows {
		operations = append(operations, core.FileOperation{
			ID: row.ID, Kind: core.FileOperationKind(row.Kind), Source: row.Source, Destination: row.Destination,
		})
	}

	return operations, nil
}

// SaveMediaFile records the file a version holds for a unit, in place of
// the one it held before. It returns core.ErrMediaNotFound when the media,
// the unit or the version is gone.
func (s *Store) SaveMediaFile(ctx context.Context, file core.MediaFile) (core.MediaFile, error) {
	err := s.inTx(ctx, func(tx *sql.Tx) (err error) {
		file, err = saveMediaFile(ctx, sqlcgen.New(tx), file)

		return err
	})
	if err != nil {
		return core.MediaFile{}, err
	}

	return file, nil
}

// RelinkMediaFiles forgets the rows of files, then records files for the
// units they come to hold, in one transaction: the files of a season joined
// anew (ADR 0080). It returns core.ErrMediaNotFound when the media, a unit or
// the version is gone.
func (s *Store) RelinkMediaFiles(ctx context.Context, mediaID int64, forget []int64, files []core.MediaFile) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		q := sqlcgen.New(tx)
		for _, id := range forget {
			if _, err := q.DeleteMediaFile(ctx, sqlcgen.DeleteMediaFileParams{ID: id, MediaID: mediaID}); err != nil {
				return fmt.Errorf("delete media file %d: %w", id, err)
			}
		}
		for _, file := range files {
			if _, err := saveMediaFile(ctx, q, file); err != nil {
				return err
			}
		}

		return nil
	})
}

// saveMediaFile records a file in a transaction under way.
func saveMediaFile(ctx context.Context, q *sqlcgen.Queries, file core.MediaFile) (core.MediaFile, error) {
	file.ImportedAt = time.Unix(file.ImportedAt.Unix(), 0).UTC()
	mediaInfo, err := encodeMediaInfo(file.MediaInfo)
	if err != nil {
		return core.MediaFile{}, err
	}
	id, err := q.UpsertMediaFile(ctx, sqlcgen.UpsertMediaFileParams{
		MediaID:      file.MediaID,
		UnitID:       file.UnitID,
		VersionID:    file.VersionID,
		RootFolderID: file.RootFolderID,
		Path:         file.Path,
		Size:         file.Size,
		Quality:      string(file.Quality),
		Revision:     int64(file.Revision),
		Languages:    strings.Join(file.Languages, ","),
		FormatScore:  int64(file.FormatScore),
		ReleaseName:  file.ReleaseName,
		GrabID:       file.GrabID,
		ImportedAt:   file.ImportedAt.Unix(),

		SubtitleLanguages: strings.Join(file.SubtitleLanguages, ","),
		TracksProbed:      boolToInt(file.TracksProbed),
		MediaInfo:         mediaInfo,
	})
	if isForeignKeyViolation(err) {
		return core.MediaFile{}, core.ErrMediaNotFound
	}
	if err != nil {
		return core.MediaFile{}, fmt.Errorf("upsert media file: %w", err)
	}
	file.ID = id

	return file, nil
}

// MoveMediaFiles records that the file at path `from` of a root folder is
// now at path `to`, for every unit that holds it. It returns
// core.ErrMediaNotFound when no file was there.
func (s *Store) MoveMediaFiles(ctx context.Context, rootFolderID int64, from, to string) error {
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		moved, err := sqlcgen.New(tx).MoveMediaFiles(ctx, sqlcgen.MoveMediaFilesParams{Path: to, RootFolderID: rootFolderID, Path_2: from})
		if err != nil {
			return fmt.Errorf("move media files: %w", err)
		}
		if moved == 0 {
			return core.ErrMediaNotFound
		}

		return nil
	})

	return err
}

// CountMediaFilesUnder returns how many files the library holds under a
// folder of a root folder, given with slashes from the root folder; a file
// held for several units counts once.
func (s *Store) CountMediaFilesUnder(ctx context.Context, rootFolderID int64, folder string) (int, error) {
	count, err := s.reader().CountMediaFilesUnder(ctx, sqlcgen.CountMediaFilesUnderParams{RootFolderID: rootFolderID, Folder: folder})
	if err != nil {
		return 0, fmt.Errorf("count files under %q: %w", folder, err)
	}

	return int(count), nil
}

// MoveMediaFolder records that the folder `from` of a root folder is now
// `to`: each file the library holds under it is at the same place under
// `to` (ADR 0081).
func (s *Store) MoveMediaFolder(ctx context.Context, rootFolderID int64, from, to string) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		if _, err := sqlcgen.New(tx).MoveMediaFolder(ctx, sqlcgen.MoveMediaFolderParams{ToFolder: to, FromFolder: from, RootFolderID: rootFolderID}); err != nil {
			return fmt.Errorf("move media folder %q: %w", from, err)
		}

		return nil
	})
}

// maxMediaFilePage bounds the files read at once when the library is walked.
const maxMediaFilePage = 500

// MediaFilesAfter returns the files of the library whose identifier is
// above the given one, in identifier order, one page at a time.
func (s *Store) MediaFilesAfter(ctx context.Context, afterID int64) ([]core.MediaFile, error) {
	rows, err := s.reader().ListMediaFilesAfter(ctx, sqlcgen.ListMediaFilesAfterParams{ID: afterID, PageSize: maxMediaFilePage})
	if err != nil {
		return nil, fmt.Errorf("select media files after %d: %w", afterID, err)
	}

	files := make([]core.MediaFile, 0, len(rows))
	for _, row := range rows {
		files = append(files, toMediaFile(row))
	}

	return files, nil
}

// SaveMediaFileTracks records the audio and subtitle languages read in a
// file, and everything else its probe read, in place of what it held. It
// returns core.ErrMediaNotFound when the file is gone.
func (s *Store) SaveMediaFileTracks(ctx context.Context, file core.MediaFile) error {
	mediaInfo, err := encodeMediaInfo(file.MediaInfo)
	if err != nil {
		return err
	}
	err = s.inTx(ctx, func(tx *sql.Tx) error {
		changed, err := sqlcgen.New(tx).UpdateMediaFileTracks(ctx, sqlcgen.UpdateMediaFileTracksParams{
			Languages:         strings.Join(file.Languages, ","),
			SubtitleLanguages: strings.Join(file.SubtitleLanguages, ","),
			TracksProbed:      boolToInt(file.TracksProbed),
			MediaInfo:         mediaInfo,
			ID:                file.ID,
		})
		if err != nil {
			return fmt.Errorf("update tracks of media file %d: %w", file.ID, err)
		}
		if changed == 0 {
			return core.ErrMediaNotFound
		}

		return nil
	})

	return err
}

// SaveMediaFileReading records the languages and the format score read
// again in the name of a file whose tracks were never probed. It returns
// core.ErrMediaNotFound when the file is gone or its tracks were probed.
func (s *Store) SaveMediaFileReading(ctx context.Context, file core.MediaFile) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		changed, err := sqlcgen.New(tx).UpdateMediaFileReading(ctx, sqlcgen.UpdateMediaFileReadingParams{
			Languages:   strings.Join(file.Languages, ","),
			FormatScore: int64(file.FormatScore),
			ID:          file.ID,
		})
		if err != nil {
			return fmt.Errorf("update reading of media file %d: %w", file.ID, err)
		}
		if changed == 0 {
			return core.ErrMediaNotFound
		}

		return nil
	})
}

// MediaFilesSizeNotScored returns the files recorded before their score
// counted their size (ADR 0059) whose identifier is above the given one, in
// identifier order, one page at a time.
func (s *Store) MediaFilesSizeNotScored(ctx context.Context, afterID int64) ([]core.MediaFile, error) {
	rows, err := s.reader().ListMediaFilesSizeNotScored(ctx, sqlcgen.ListMediaFilesSizeNotScoredParams{ID: afterID, PageSize: maxMediaFilePage})
	if err != nil {
		return nil, fmt.Errorf("select media files whose size is not scored after %d: %w", afterID, err)
	}

	files := make([]core.MediaFile, 0, len(rows))
	for _, row := range rows {
		files = append(files, toMediaFile(row))
	}

	return files, nil
}

// ScoreMediaFileSize adds to the format score of a file what its size is
// worth, and records that the score counts it. It changes nothing for a
// file whose score already does, or that is gone.
func (s *Store) ScoreMediaFileSize(ctx context.Context, fileID int64, points int) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		if err := sqlcgen.New(tx).ScoreMediaFileSize(ctx, sqlcgen.ScoreMediaFileSizeParams{Points: int64(points), ID: fileID}); err != nil {
			return fmt.Errorf("score the size of media file %d: %w", fileID, err)
		}

		return nil
	})
}

// MediaFilesAt counts the units whose file is at a path of a root folder:
// more than one for a file that holds several episodes.
func (s *Store) MediaFilesAt(ctx context.Context, rootFolderID int64, path string) (int, error) {
	count, err := s.reader().CountMediaFilesAtPath(ctx, sqlcgen.CountMediaFilesAtPathParams{RootFolderID: rootFolderID, Path: path})
	if err != nil {
		return 0, fmt.Errorf("count media files at %s: %w", path, err)
	}

	return int(count), nil
}

func toMediaFile(row sqlcgen.MediaFile) core.MediaFile {
	languages := []string{}
	if row.Languages != "" {
		languages = strings.Split(row.Languages, ",")
	}

	subtitles := []string{}
	if row.SubtitleLanguages != "" {
		subtitles = strings.Split(row.SubtitleLanguages, ",")
	}

	return core.MediaFile{
		SubtitleLanguages: subtitles,
		TracksProbed:      row.TracksProbed != 0,
		ID:                row.ID,
		MediaID:           row.MediaID,
		UnitID:            row.UnitID,
		VersionID:         row.VersionID,
		RootFolderID:      row.RootFolderID,
		Path:              row.Path,
		Size:              row.Size,
		Quality:           core.Quality(row.Quality),
		Revision:          int(row.Revision),
		Languages:         languages,
		FormatScore:       int(row.FormatScore),
		ReleaseName:       row.ReleaseName,
		GrabID:            row.GrabID,
		ImportedAt:        time.Unix(row.ImportedAt, 0).UTC(),
		MediaInfo:         decodeMediaInfo(row.MediaInfo),
	}
}

// CreatePathMapping stores a path mapping. It returns
// core.ErrPathMappingExists for a remote path the client already maps, and
// core.ErrDownloadClientNotFound for an unknown client.
func (s *Store) CreatePathMapping(ctx context.Context, mapping core.PathMapping) (core.PathMapping, error) {
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		id, err := sqlcgen.New(tx).InsertPathMapping(ctx, sqlcgen.InsertPathMappingParams{
			DownloadClientID: mapping.DownloadClientID, RemotePath: mapping.Remote, LocalPath: mapping.Local,
			RemoteShareID: sql.NullInt64{Int64: mapping.RemoteShareID, Valid: mapping.RemoteShareID != 0},
		})
		if err != nil {
			return pathMappingError(ctx, tx, mapping, "insert", err)
		}
		mapping.ID = id

		return nil
	})
	if err != nil {
		return core.PathMapping{}, err
	}

	return mapping, nil
}

// ReplacePathMapping changes the path mapping of mapping.ID into mapping. It
// returns core.ErrPathMappingNotFound for an unknown id, and the errors of
// CreatePathMapping.
func (s *Store) ReplacePathMapping(ctx context.Context, mapping core.PathMapping) (core.PathMapping, error) {
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		changed, err := sqlcgen.New(tx).UpdatePathMapping(ctx, sqlcgen.UpdatePathMappingParams{
			DownloadClientID: mapping.DownloadClientID, RemotePath: mapping.Remote, LocalPath: mapping.Local,
			RemoteShareID: sql.NullInt64{Int64: mapping.RemoteShareID, Valid: mapping.RemoteShareID != 0},
			ID:            mapping.ID,
		})
		if err != nil {
			return pathMappingError(ctx, tx, mapping, "update", err)
		}
		if changed == 0 {
			return core.ErrPathMappingNotFound
		}

		return nil
	})
	if err != nil {
		return core.PathMapping{}, err
	}

	return mapping, nil
}

// pathMappingError names why a path mapping could not be written: a remote
// path the client already maps, or an unknown client or share.
func pathMappingError(ctx context.Context, tx *sql.Tx, mapping core.PathMapping, action string, err error) error {
	switch {
	case isUniqueViolation(err):
		return core.ErrPathMappingExists
	case isForeignKeyViolation(err):
		// The client, or the share, is unknown.
		if mapping.RemoteShareID != 0 {
			if _, shareErr := sqlcgen.New(tx).GetRemoteShare(ctx, mapping.RemoteShareID); errors.Is(shareErr, sql.ErrNoRows) {
				return core.ErrRemoteShareNotFound
			}
		}

		return core.ErrDownloadClientNotFound
	default:
		return fmt.Errorf("%s path mapping: %w", action, err)
	}
}

// PathMappings returns the path mappings, by client then remote path.
func (s *Store) PathMappings(ctx context.Context) ([]core.PathMapping, error) {
	rows, err := s.reader().ListPathMappings(ctx, maxPathMappings)
	if err != nil {
		return nil, fmt.Errorf("select path mappings: %w", err)
	}

	mappings := make([]core.PathMapping, 0, len(rows))
	for _, row := range rows {
		mappings = append(mappings, core.PathMapping{ID: row.ID, DownloadClientID: row.DownloadClientID, Remote: row.RemotePath, Local: row.LocalPath, RemoteShareID: row.RemoteShareID.Int64})
	}

	return mappings, nil
}

// DeletePathMapping forgets a path mapping, or returns
// core.ErrPathMappingNotFound.
func (s *Store) DeletePathMapping(ctx context.Context, id int64) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		deleted, err := sqlcgen.New(tx).DeletePathMapping(ctx, id)
		if err != nil {
			return fmt.Errorf("delete path mapping %d: %w", id, err)
		}
		if deleted == 0 {
			return core.ErrPathMappingNotFound
		}

		return nil
	})
}

// Setting returns the value stored under key, and whether there is one.
func (s *Store) Setting(ctx context.Context, key string) (string, bool, error) {
	value, err := s.reader().GetSetting(ctx, key)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("select setting %s: %w", key, err)
	}

	return value, true, nil
}

// SetSetting stores a value under key.
func (s *Store) SetSetting(ctx context.Context, key, value string) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		if err := sqlcgen.New(tx).UpsertSetting(ctx, sqlcgen.UpsertSettingParams{Key: key, Value: value}); err != nil {
			return fmt.Errorf("upsert setting %s: %w", key, err)
		}

		return nil
	})
}

// maxMediaFolders bounds the folders of one root folder the library holds
// files in.
const maxMediaFolders = 100000

// MediaFolders returns the folders of a root folder the library holds
// files in: the first folder of their path, or the name of a file that is
// in none.
func (s *Store) MediaFolders(ctx context.Context, rootFolderID int64) ([]string, error) {
	folders, err := s.reader().ListMediaFolders(ctx, sqlcgen.ListMediaFoldersParams{RootFolderID: rootFolderID, PageSize: maxMediaFolders})
	if err != nil {
		return nil, fmt.Errorf("select media folders of root folder %d: %w", rootFolderID, err)
	}

	return folders, nil
}
