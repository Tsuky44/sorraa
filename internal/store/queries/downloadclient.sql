-- name: InsertDownloadClient :one
INSERT INTO download_clients (name, kind, url, username, password, enabled, priority, movie_category, series_category, max_active_downloads)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
RETURNING id;

-- name: UpdateDownloadClient :execrows
UPDATE download_clients
SET name = ?, kind = ?, url = ?, username = ?, password = ?, enabled = ?, priority = ?, movie_category = ?, series_category = ?,
    max_active_downloads = ?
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

-- name: CountDownloadsUnderWay :one
-- The downloads handed to a client and not finished (ADR 0055): sent,
-- queued in the client or downloading; stalled and paused ones hold no place.
SELECT COUNT(*)
FROM grabs
WHERE status IN ('sent', 'queued', 'downloading')
  AND download_client_id = ?;

-- name: ListDownloadLoads :many
-- The downloads under way of each client with a limit, the one used first
-- first (ADR 0055).
SELECT download_clients.id, download_clients.name, download_clients.max_active_downloads,
    (SELECT COUNT(*)
     FROM grabs
     WHERE grabs.status IN ('sent', 'queued', 'downloading')
       AND grabs.download_client_id = download_clients.id) AS under_way
FROM download_clients
WHERE download_clients.enabled = 1
  AND download_clients.max_active_downloads > 0
ORDER BY download_clients.priority, download_clients.name, download_clients.id
LIMIT sqlc.arg(page_size);

-- name: DeleteDownloadClient :execrows
DELETE FROM download_clients
WHERE id = ?;

-- name: InsertGrab :one
INSERT INTO grabs (
    media_id, unit_id, version_id, indexer_id, indexer_name, download_client_id, download_client_name,
    release_name, guid, protocol, size, download_id, status, grabbed_at, choice, status_since, requested_at
)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
RETURNING id;

-- name: ListGrabs :many
-- The criteria of the activity (ADR 0045); an empty one keeps every grab.
-- media_id 0 lists the grabs of every media; scope holds the statuses the
-- tab or the listing keeps (core.ActivitySelection.GrabScope), empty for
-- any. scope, statuses, indexers and clients are their values each between
-- two unit separators (char 31); since and until are Unix seconds, 0 for no
-- bound; search is in lower case.
SELECT sqlc.embed(grabs), media.title AS media_title
FROM grabs
JOIN media ON media.id = grabs.media_id
WHERE grabs.id < sqlc.arg(before_id)
  AND (CAST(sqlc.arg(media_id) AS INTEGER) = 0 OR grabs.media_id = CAST(sqlc.arg(media_id) AS INTEGER))
  AND (CAST(sqlc.arg(scope) AS TEXT) = '' OR instr(CAST(sqlc.arg(scope) AS TEXT), char(31) || grabs.status || char(31)) > 0)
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
  AND (CAST(sqlc.arg(scope) AS TEXT) = '' OR instr(CAST(sqlc.arg(scope) AS TEXT), char(31) || grabs.status || char(31)) > 0)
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
-- status_since moves to changed_at when the status changes, and only then,
-- so that an unknown one stays unknown until then: the status on the right
-- of SET is the one the row had (ADR 0054). downloaded_at is kept from the
-- first time a grab under way completes: one that comes back from an import
-- that failed, or that is followed again, was downloaded at another time
-- (ADR 0064).
UPDATE grabs
SET status = sqlc.arg(status),
    status_since = CASE WHEN status = sqlc.arg(status) THEN status_since ELSE sqlc.arg(changed_at) END,
    downloaded_at = CASE
        WHEN downloaded_at = 0 AND sqlc.arg(status) = 'completed'
            AND status NOT IN ('completed', 'failed', 'missing', 'imported', 'import_failed', 'unneeded') THEN sqlc.arg(changed_at)
        ELSE downloaded_at
    END,
    progress = sqlc.arg(progress),
    left_bytes = sqlc.arg(left_bytes),
    speed = sqlc.arg(speed),
    eta_seconds = sqlc.arg(eta_seconds),
    download_path = sqlc.arg(download_path),
    message = sqlc.arg(message),
    updated_at = sqlc.arg(updated_at),
    client_detail = sqlc.arg(client_detail),
    seeds = sqlc.arg(seeds),
    swarm_seeds = sqlc.arg(swarm_seeds),
    peers = sqlc.arg(peers),
    availability = sqlc.arg(availability),
    last_activity_at = sqlc.arg(last_activity_at),
    import_failure = sqlc.arg(import_failure)
WHERE id = sqlc.arg(id);

-- name: UpdateGrabImport :execrows
UPDATE grabs
SET import_files = ?, import_files_done = ?, import_bytes = ?, import_bytes_done = ?, import_current = ?
WHERE id = ?;

-- name: UpdateGrabImportStarted :execrows
-- An import that goes on after a restart keeps its start; one asked for again
-- has another: its grab came to its status since (ADR 0086).
UPDATE grabs
SET import_started_at = sqlc.arg(at)
WHERE id = sqlc.arg(id)
  AND (import_started_at = 0 OR import_started_at < status_since);

-- name: UpdateGrabRelaunched :execrows
UPDATE grabs
SET relaunched_at = ?
WHERE id = ?;

-- name: DeleteGrab :execrows
DELETE FROM grabs
WHERE id = ?;
