-- name: InsertFileOperation :one
INSERT INTO file_operations (kind, source, destination, planned_at)
VALUES (?, ?, ?, ?)
RETURNING id;

-- name: CloseFileOperation :exec
UPDATE file_operations
SET state = ?, error = ?, ended_at = ?
WHERE id = ?;

-- name: ListPlannedFileOperations :many
SELECT id, kind, source, destination
FROM file_operations
WHERE state = 'planned'
ORDER BY id
LIMIT sqlc.arg(page_size);

-- name: UpsertMediaFile :one
INSERT INTO media_files (
    media_id, unit_id, version_id, root_folder_id, path, size, quality, revision, languages, format_score,
    release_name, grab_id, imported_at, subtitle_languages, tracks_probed, media_info, size_scored
)
-- The score of a file recorded counts its size (ADR 0059).
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1)
ON CONFLICT (unit_id, version_id) DO UPDATE SET
    root_folder_id = excluded.root_folder_id,
    path = excluded.path,
    size = excluded.size,
    quality = excluded.quality,
    revision = excluded.revision,
    languages = excluded.languages,
    format_score = excluded.format_score,
    release_name = excluded.release_name,
    grab_id = excluded.grab_id,
    imported_at = excluded.imported_at,
    subtitle_languages = excluded.subtitle_languages,
    tracks_probed = excluded.tracks_probed,
    media_info = excluded.media_info,
    size_scored = 1
RETURNING id;

-- name: ListMediaFilesByMedia :many
SELECT *
FROM media_files
WHERE media_id = ?
ORDER BY unit_id, version_id;

-- name: ListMediaFilesAfter :many
SELECT *
FROM media_files
WHERE id > ?
ORDER BY id
LIMIT sqlc.arg(page_size);

-- name: UpdateMediaFileTracks :execrows
UPDATE media_files
SET languages = ?, subtitle_languages = ?, tracks_probed = ?, media_info = ?
WHERE id = ?;

-- name: UpdateMediaFileReading :execrows
-- What the name of a file says, read again (ADR 0047): only for a file
-- whose tracks were never probed, the tracks saying more than a name.
UPDATE media_files
SET languages = ?, format_score = ?, size_scored = 1
WHERE id = ? AND tracks_probed = 0;

-- name: ListMediaFilesSizeNotScored :many
-- The files recorded before their score counted their size (ADR 0059).
SELECT *
FROM media_files
WHERE size_scored = 0 AND id > ?
ORDER BY id
LIMIT sqlc.arg(page_size);

-- name: ScoreMediaFileSize :exec
-- What its size is worth, added once: the mark is set with the points.
UPDATE media_files
SET format_score = format_score + sqlc.arg(points), size_scored = 1
WHERE id = sqlc.arg(id) AND size_scored = 0;

-- name: MoveMediaFiles :execrows
UPDATE media_files
SET path = ?
WHERE root_folder_id = ? AND path = ?;

-- name: CountMediaFilesAtPath :one
SELECT count(*)
FROM media_files
WHERE root_folder_id = ? AND path = ?;

-- name: CountMediaFilesUnder :one
-- The paths under a folder begin with it and a slash, and sort before the
-- folder followed by '0', the character after the slash: the index on
-- (root_folder_id, path) finds them.
SELECT count(DISTINCT path)
FROM media_files
WHERE root_folder_id = sqlc.arg(root_folder_id)
  AND path >= CAST(sqlc.arg(folder) AS TEXT) || '/'
  AND path < CAST(sqlc.arg(folder) AS TEXT) || '0';

-- name: MoveMediaFolder :execrows
-- length and substr both count characters.
UPDATE media_files
SET path = CAST(sqlc.arg(to_folder) AS TEXT) || substr(path, length(CAST(sqlc.arg(from_folder) AS TEXT)) + 1)
WHERE root_folder_id = sqlc.arg(root_folder_id)
  AND path >= CAST(sqlc.arg(from_folder) AS TEXT) || '/'
  AND path < CAST(sqlc.arg(from_folder) AS TEXT) || '0';

-- name: InsertPathMapping :one
INSERT INTO path_mappings (download_client_id, remote_path, local_path, remote_share_id)
VALUES (?, ?, ?, ?)
RETURNING id;

-- name: ListPathMappings :many
SELECT *
FROM path_mappings
ORDER BY download_client_id, remote_path
LIMIT sqlc.arg(page_size);

-- name: UpdatePathMapping :execrows
UPDATE path_mappings
SET download_client_id = ?, remote_path = ?, local_path = ?, remote_share_id = ?
WHERE id = ?;

-- name: DeletePathMapping :execrows
DELETE FROM path_mappings
WHERE id = ?;

-- name: GetSetting :one
SELECT value
FROM settings
WHERE key = ?;

-- name: UpsertSetting :exec
INSERT INTO settings (key, value)
VALUES (?, ?)
ON CONFLICT (key) DO UPDATE SET value = excluded.value;

-- name: ListMediaFolders :many
-- The first folder of the path of each file held in a root folder: the
-- name of the file itself for one that is in no folder.
SELECT DISTINCT CAST(substr(path, 1, instr(path || '/', '/') - 1) AS TEXT) AS folder
FROM media_files
WHERE root_folder_id = ?
ORDER BY folder
LIMIT sqlc.arg(page_size);
