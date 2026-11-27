-- name: InsertJob :exec
INSERT INTO jobs (kind, key, run_at)
VALUES (?, ?, ?)
ON CONFLICT (kind, key) DO NOTHING;

-- name: NextDueJob :one
SELECT id, kind, key, run_at, attempts, last_error
FROM jobs
WHERE run_at <= sqlc.arg(now)
ORDER BY run_at, id
LIMIT 1;

-- name: RescheduleJob :exec
UPDATE jobs
SET run_at = ?, attempts = ?, last_error = ?
WHERE id = ?;

-- name: DeleteJob :exec
DELETE FROM jobs
WHERE id = ?;

-- name: ListQueuedJobs :many
-- The jobs of one kind waiting in the queue, in the order they were queued.
SELECT key, run_at, attempts, last_error
FROM jobs
WHERE kind = ?
ORDER BY id
LIMIT sqlc.arg(page_size);
