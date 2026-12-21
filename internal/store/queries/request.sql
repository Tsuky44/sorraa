-- name: InsertRequest :one
INSERT INTO requests (media_id, requester_name, requester_ref, created_at)
VALUES (?, ?, ?, ?)
RETURNING id;

-- name: InsertRequestSeason :exec
INSERT INTO request_seasons (request_id, season_number)
VALUES (?, ?);

-- name: GetRequest :one
SELECT requests.id, requests.media_id, media.kind, media.tmdb_id, requests.requester_name, requests.requester_ref,
       requests.created_at, requests.state_digest
FROM requests
JOIN media ON media.id = requests.media_id
WHERE requests.id = ?;

-- name: ListRequests :many
-- An empty kind, a tmdb_id of 0 or an empty requester_ref keeps every request.
SELECT requests.id, requests.media_id, media.kind, media.tmdb_id, requests.requester_name, requests.requester_ref,
       requests.created_at, requests.state_digest
FROM requests
JOIN media ON media.id = requests.media_id
WHERE requests.id > sqlc.arg(after_id)
  AND (CAST(sqlc.arg(kind) AS TEXT) = '' OR media.kind = CAST(sqlc.arg(kind) AS TEXT))
  AND (CAST(sqlc.arg(tmdb_id) AS INTEGER) = 0 OR media.tmdb_id = CAST(sqlc.arg(tmdb_id) AS INTEGER))
  AND (CAST(sqlc.arg(requester_ref) AS TEXT) = '' OR requests.requester_ref = CAST(sqlc.arg(requester_ref) AS TEXT))
ORDER BY requests.id
LIMIT sqlc.arg(page_size);

-- name: ListRequestSeasons :many
SELECT season_number
FROM request_seasons
WHERE request_id = ?
ORDER BY season_number;

-- name: DeleteRequest :execrows
DELETE FROM requests
WHERE id = ?;

-- name: SetRequestDigest :exec
UPDATE requests
SET state_digest = ?
WHERE id = ?;

-- name: CountRequestEventsBefore :one
-- How many events of a request before another say the same thing of it.
SELECT COUNT(*)
FROM events
WHERE media_id = sqlc.arg(media_id) AND id < sqlc.arg(before_id) AND request_id = sqlc.arg(request_id)
  AND kind = sqlc.arg(kind) AND message = sqlc.arg(message);
