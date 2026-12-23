-- name: InsertCleanupRule :one
INSERT INTO cleanup_rules (
    name, download_client_id, enabled, dry_run, interval_minutes, free_below_gb, free_target_gb,
    min_age_hours, min_inactive_hours, cross_seed_tag, categories, keep_tags
)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
RETURNING id;

-- name: UpdateCleanupRule :execrows
UPDATE cleanup_rules
SET name = ?, download_client_id = ?, enabled = ?, dry_run = ?, interval_minutes = ?, free_below_gb = ?,
    free_target_gb = ?, min_age_hours = ?, min_inactive_hours = ?, cross_seed_tag = ?, categories = ?, keep_tags = ?
WHERE id = ?;

-- name: GetCleanupRule :one
SELECT *
FROM cleanup_rules
WHERE id = ?;

-- name: ListCleanupRules :many
SELECT *
FROM cleanup_rules
ORDER BY name, id
LIMIT sqlc.arg(page_size);

-- name: DeleteCleanupRule :execrows
DELETE FROM cleanup_rules
WHERE id = ?;

-- name: TouchCleanupRule :execrows
UPDATE cleanup_rules
SET last_run_at = ?
WHERE id = ?;

-- name: InsertCleanupRun :one
INSERT INTO cleanup_runs (rule_id, ran_at, dry_run, triggered, free_bytes, target_bytes, freed_bytes, reached, items, error)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
RETURNING id;

-- name: PruneCleanupRuns :exec
-- Forgets the runs of a rule older than the keep latest ones.
DELETE FROM cleanup_runs
WHERE cleanup_runs.rule_id = sqlc.arg(rule_id)
  AND cleanup_runs.id <= (
      SELECT oldest.id
      FROM cleanup_runs AS oldest
      WHERE oldest.rule_id = sqlc.arg(rule_id)
      ORDER BY oldest.id DESC
      LIMIT 1 OFFSET sqlc.arg(keep)
  );

-- name: ListCleanupRuns :many
SELECT *
FROM cleanup_runs
WHERE rule_id = sqlc.arg(rule_id)
  AND id < sqlc.arg(before_id)
ORDER BY id DESC
LIMIT sqlc.arg(page_size);

-- name: ListUnimportedDownloadIDs :many
-- The torrents of a download client that are grabs of sorraa not yet in the
-- library: downloading, waiting for their import, or whose import failed;
-- one that brings nothing better is not needed (ADR 0084).
SELECT download_id
FROM grabs
WHERE download_client_id = ?
  AND status IN ('sent', 'queued', 'downloading', 'paused', 'stalled', 'completed', 'import_failed')
LIMIT sqlc.arg(page_size);
