-- name: InsertTidyIgnore :execrows
-- A finding ignored already stays as it was.
INSERT INTO tidy_ignores (root_folder_id, path, is_dir, category, media_title, kept_path, ignored_at)
VALUES (?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (root_folder_id, path, is_dir) DO NOTHING;

-- name: ListTidyIgnores :many
-- The latest ignored first; before_id 0 starts from the latest.
SELECT tidy_ignores.id, tidy_ignores.root_folder_id, root_folders.path AS root_path, tidy_ignores.path,
    tidy_ignores.is_dir, tidy_ignores.category, tidy_ignores.media_title, tidy_ignores.kept_path, tidy_ignores.ignored_at
FROM tidy_ignores
JOIN root_folders ON root_folders.id = tidy_ignores.root_folder_id
WHERE CAST(sqlc.arg(before_id) AS INTEGER) = 0 OR tidy_ignores.id < CAST(sqlc.arg(before_id) AS INTEGER)
ORDER BY tidy_ignores.id DESC
LIMIT sqlc.arg(page_size);

-- name: CountTidyIgnores :one
SELECT COUNT(*) FROM tidy_ignores;

-- name: ListTidyIgnoreKeys :many
-- What a scan leaves out, by pages in the order they were ignored.
SELECT id, root_folder_id, path, is_dir
FROM tidy_ignores
WHERE id > sqlc.arg(after_id)
ORDER BY id
LIMIT sqlc.arg(page_size);

-- name: DeleteTidyIgnore :execrows
DELETE FROM tidy_ignores
WHERE id = ?;

-- name: DeleteTidyIgnores :exec
DELETE FROM tidy_ignores;
