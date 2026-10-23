-- name: InsertAPIKey :one
INSERT INTO api_keys (name, prefix, hash, created_at)
VALUES (?, ?, ?, ?)
RETURNING id;

-- name: ListAPIKeys :many
SELECT id, name, prefix, created_at, last_used_at
FROM api_keys
ORDER BY name, id
LIMIT sqlc.arg(page_size);

-- name: GetAPIKeyByHash :one
SELECT id, name, prefix, created_at, last_used_at
FROM api_keys
WHERE hash = ?;

-- name: TouchAPIKey :exec
UPDATE api_keys
SET last_used_at = ?
WHERE id = ?;

-- name: DeleteAPIKey :execrows
DELETE FROM api_keys
WHERE id = ?;

-- name: CountAPIKeys :one
SELECT count(*)
FROM api_keys;
