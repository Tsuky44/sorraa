-- name: InsertRootFolder :one
INSERT INTO root_folders (path)
VALUES (?)
RETURNING id;

-- name: GetRootFolder :one
SELECT id, path
FROM root_folders
WHERE id = ?;

-- name: ListRootFolders :many
SELECT id, path
FROM root_folders
ORDER BY path
LIMIT sqlc.arg(page_size);

-- name: DetachRootFolderVersions :exec
UPDATE versions
SET root_folder_id = NULL
WHERE root_folder_id = ?;

-- name: DeleteRootFolderFiles :exec
DELETE FROM media_files
WHERE root_folder_id = ?;

-- name: DeleteRootFolder :execrows
DELETE FROM root_folders
WHERE id = ?;

-- name: ListRootFolderDefaults :many
SELECT kind, root_folder_id
FROM root_folder_defaults
ORDER BY kind;

-- name: DeleteRootFolderDefaults :exec
DELETE FROM root_folder_defaults
WHERE root_folder_id = ?;

-- name: UpsertRootFolderDefault :exec
INSERT INTO root_folder_defaults (kind, root_folder_id)
VALUES (?, ?)
ON CONFLICT (kind) DO UPDATE SET root_folder_id = excluded.root_folder_id;
