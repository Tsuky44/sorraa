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
    release_name, guid, protocol, size, download_id, status, grabbed_at
)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
RETURNING id;

-- name: ListGrabs :many
SELECT *
FROM grabs
WHERE id < sqlc.arg(before_id)
ORDER BY id DESC
LIMIT sqlc.arg(page_size);

-- name: ListGrabsByMedia :many
SELECT *
FROM grabs
WHERE media_id = sqlc.arg(media_id) AND id < sqlc.arg(before_id)
ORDER BY id DESC
LIMIT sqlc.arg(page_size);
