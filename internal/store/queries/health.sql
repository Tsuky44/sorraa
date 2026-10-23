-- name: ListHealthIssues :many
SELECT key, code, severity, subject_kind, subject_id, subject_name, detail, since
FROM health_issues
ORDER BY key;

-- name: UpsertHealthIssue :exec
INSERT INTO health_issues (key, code, severity, subject_kind, subject_id, subject_name, detail, since)
VALUES (?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (key) DO UPDATE
SET severity = excluded.severity, subject_name = excluded.subject_name, detail = excluded.detail;

-- name: DeleteHealthIssue :exec
DELETE FROM health_issues
WHERE key = ?;

-- name: ListMediaFilesOfRootFolder :many
SELECT id, path
FROM media_files
WHERE root_folder_id = sqlc.arg(root_folder_id) AND id > sqlc.arg(after_id)
ORDER BY id
LIMIT sqlc.arg(page_size);
