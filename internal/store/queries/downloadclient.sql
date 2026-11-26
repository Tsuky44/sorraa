-- name: InsertDownloadClient :one
INSERT INTO download_clients (name, kind, url, username, password, enabled, priority, movie_category, series_category)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
RETURNING id;

-- name: UpdateDownloadClient :execrows
UPDATE download_clients
SET name = ?, kind = ?, url = ?, username = ?, password = ?, enabled = ?, priority = ?, movie_category = ?, series_category = ?
WHERE id = ?;

-- name: GetDownloadClient :one
SELECT *
FROM download_clients
WHERE id = ?;

-- name: ListDownloadClients :many
SELECT *
FROM download_clients
ORDER BY priority, name, id
LIMIT sqlc.arg(page_size);

-- name: DeleteDownloadClient :execrows
DELETE FROM download_clients
WHERE id = ?;

-- name: InsertGrab :one
INSERT INTO grabs (
    media_id, unit_id, version_id, indexer_id, indexer_name, download_client_id, download_client_name,
    release_name, guid, protocol, size, download_id, status, grabbed_at, choice
)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
RETURNING id;

-- name: ListGrabs :many
-- media_id 0 lists the grabs of every media; active_only 1 keeps those
-- still followed in their download client.
SELECT sqlc.embed(grabs), media.title AS media_title
FROM grabs
JOIN media ON media.id = grabs.media_id
WHERE grabs.id < sqlc.arg(before_id)
  AND (CAST(sqlc.arg(media_id) AS INTEGER) = 0 OR grabs.media_id = CAST(sqlc.arg(media_id) AS INTEGER))
  AND (CAST(sqlc.arg(active_only) AS INTEGER) = 0 OR grabs.status IN ('sent', 'queued', 'downloading', 'paused', 'stalled'))
ORDER BY grabs.id DESC
LIMIT sqlc.arg(page_size);

-- name: UpdateGrabState :execrows
UPDATE grabs
SET status = ?, progress = ?, left_bytes = ?, speed = ?, eta_seconds = ?, download_path = ?, message = ?, updated_at = ?
WHERE id = ?;

-- name: UpdateGrabImport :execrows
UPDATE grabs
SET import_files = ?, import_files_done = ?, import_bytes = ?, import_bytes_done = ?, import_current = ?
WHERE id = ?;

-- name: DeleteGrab :execrows
DELETE FROM grabs
WHERE id = ?;
