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
-- The criteria of the activity (ADR 0045); an empty one keeps every grab.
-- media_id 0 lists the grabs of every media; active_only 1 keeps those
-- still followed in their download client, ended_only 1 the others.
-- statuses, indexers and clients are their values each between two unit
-- separators (char 31); since and until are Unix seconds, 0 for no bound;
-- search is in lower case.
SELECT sqlc.embed(grabs), media.title AS media_title
FROM grabs
JOIN media ON media.id = grabs.media_id
WHERE grabs.id < sqlc.arg(before_id)
  AND (CAST(sqlc.arg(media_id) AS INTEGER) = 0 OR grabs.media_id = CAST(sqlc.arg(media_id) AS INTEGER))
  AND (CAST(sqlc.arg(active_only) AS INTEGER) = 0 OR grabs.status IN ('sent', 'queued', 'downloading', 'paused', 'stalled'))
  AND (CAST(sqlc.arg(ended_only) AS INTEGER) = 0 OR grabs.status NOT IN ('sent', 'queued', 'downloading', 'paused', 'stalled'))
  AND (CAST(sqlc.arg(statuses) AS TEXT) = '' OR instr(CAST(sqlc.arg(statuses) AS TEXT), char(31) || grabs.status || char(31)) > 0)
  AND (CAST(sqlc.arg(media_kind) AS TEXT) = '' OR media.kind = CAST(sqlc.arg(media_kind) AS TEXT))
  AND (CAST(sqlc.arg(indexers) AS TEXT) = '' OR instr(CAST(sqlc.arg(indexers) AS TEXT), char(31) || grabs.indexer_name || char(31)) > 0)
  AND (CAST(sqlc.arg(clients) AS TEXT) = '' OR instr(CAST(sqlc.arg(clients) AS TEXT), char(31) || grabs.download_client_name || char(31)) > 0)
  AND (CAST(sqlc.arg(since) AS INTEGER) = 0 OR grabs.grabbed_at >= CAST(sqlc.arg(since) AS INTEGER))
  AND (CAST(sqlc.arg(until) AS INTEGER) = 0 OR grabs.grabbed_at < CAST(sqlc.arg(until) AS INTEGER))
  AND (CAST(sqlc.arg(search) AS TEXT) = ''
       OR instr(lower(grabs.release_name), CAST(sqlc.arg(search) AS TEXT)) > 0
       OR instr(lower(media.title), CAST(sqlc.arg(search) AS TEXT)) > 0
       OR instr(lower(grabs.message), CAST(sqlc.arg(search) AS TEXT)) > 0
       OR instr(lower(grabs.indexer_name), CAST(sqlc.arg(search) AS TEXT)) > 0
       OR instr(lower(grabs.download_client_name), CAST(sqlc.arg(search) AS TEXT)) > 0)
ORDER BY grabs.id DESC
LIMIT sqlc.arg(page_size);

-- name: CountGrabStatuses :many
-- How many grabs each status holds under the criteria of ListGrabs, the
-- statuses aside.
SELECT grabs.status, COUNT(*) AS grabs
FROM grabs
JOIN media ON media.id = grabs.media_id
WHERE (CAST(sqlc.arg(media_id) AS INTEGER) = 0 OR grabs.media_id = CAST(sqlc.arg(media_id) AS INTEGER))
  AND (CAST(sqlc.arg(active_only) AS INTEGER) = 0 OR grabs.status IN ('sent', 'queued', 'downloading', 'paused', 'stalled'))
  AND (CAST(sqlc.arg(ended_only) AS INTEGER) = 0 OR grabs.status NOT IN ('sent', 'queued', 'downloading', 'paused', 'stalled'))
  AND (CAST(sqlc.arg(media_kind) AS TEXT) = '' OR media.kind = CAST(sqlc.arg(media_kind) AS TEXT))
  AND (CAST(sqlc.arg(indexers) AS TEXT) = '' OR instr(CAST(sqlc.arg(indexers) AS TEXT), char(31) || grabs.indexer_name || char(31)) > 0)
  AND (CAST(sqlc.arg(clients) AS TEXT) = '' OR instr(CAST(sqlc.arg(clients) AS TEXT), char(31) || grabs.download_client_name || char(31)) > 0)
  AND (CAST(sqlc.arg(since) AS INTEGER) = 0 OR grabs.grabbed_at >= CAST(sqlc.arg(since) AS INTEGER))
  AND (CAST(sqlc.arg(until) AS INTEGER) = 0 OR grabs.grabbed_at < CAST(sqlc.arg(until) AS INTEGER))
  AND (CAST(sqlc.arg(search) AS TEXT) = ''
       OR instr(lower(grabs.release_name), CAST(sqlc.arg(search) AS TEXT)) > 0
       OR instr(lower(media.title), CAST(sqlc.arg(search) AS TEXT)) > 0
       OR instr(lower(grabs.message), CAST(sqlc.arg(search) AS TEXT)) > 0
       OR instr(lower(grabs.indexer_name), CAST(sqlc.arg(search) AS TEXT)) > 0
       OR instr(lower(grabs.download_client_name), CAST(sqlc.arg(search) AS TEXT)) > 0)
GROUP BY grabs.status;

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
