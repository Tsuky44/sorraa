-- name: InsertIndexer :one
INSERT INTO indexers (name, protocol, url, api_key, enabled, priority, daily_limit, min_interval_seconds, multi_languages)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
RETURNING id;

-- name: UpdateIndexer :execrows
UPDATE indexers
SET name = ?, protocol = ?, url = ?, api_key = ?, enabled = ?, priority = ?, daily_limit = ?, min_interval_seconds = ?,
    multi_languages = ?
WHERE id = ?;

-- name: SetIndexerUsage :execrows
UPDATE indexers
SET window_started_at = ?, window_calls = ?, last_call_at = ?, blocked_until = ?
WHERE id = ?;

-- name: GetIndexer :one
SELECT *
FROM indexers
WHERE id = ?;

-- name: ListIndexers :many
SELECT *
FROM indexers
ORDER BY priority, name, id
LIMIT sqlc.arg(page_size);

-- name: DeleteIndexer :execrows
DELETE FROM indexers
WHERE id = ?;
