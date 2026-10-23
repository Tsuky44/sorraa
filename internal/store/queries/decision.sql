-- name: UpsertUnitDecision :exec
INSERT INTO unit_decisions (media_id, unit_id, searched_at, outcome, releases, candidate)
VALUES (?, ?, ?, ?, ?, ?)
ON CONFLICT (media_id, unit_id) DO UPDATE
SET searched_at = excluded.searched_at, outcome = excluded.outcome, releases = excluded.releases, candidate = excluded.candidate;

-- name: GetUnitDecision :one
SELECT media_id, unit_id, searched_at, outcome, releases, candidate
FROM unit_decisions
WHERE media_id = ? AND unit_id = ?;

-- name: GetQueuedJob :one
SELECT id, kind, key, run_at, attempts, last_error
FROM jobs
WHERE kind = ? AND key = ?;
