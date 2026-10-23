-- name: ListUnitSearches :many
SELECT unit_id, attempts, last_at, next_at
FROM unit_searches
WHERE unit_id IN (SELECT units.id FROM units WHERE units.media_id = ?);

-- name: UpsertUnitSearch :exec
INSERT INTO unit_searches (unit_id, attempts, last_at, next_at)
VALUES (?, ?, ?, ?)
ON CONFLICT (unit_id) DO UPDATE
SET attempts = excluded.attempts, last_at = excluded.last_at, next_at = excluded.next_at;

-- name: ResetUnitSearches :exec
UPDATE unit_searches
SET next_at = ?
WHERE next_at > ?;

-- name: DeleteUnitSearch :exec
DELETE FROM unit_searches
WHERE unit_id = ?;

-- name: GetFeedCursor :one
SELECT newest_at
FROM feed_cursors
WHERE indexer_id = ?;

-- name: UpsertFeedCursor :exec
INSERT INTO feed_cursors (indexer_id, newest_at)
VALUES (?, ?)
ON CONFLICT (indexer_id) DO UPDATE
SET newest_at = excluded.newest_at;
