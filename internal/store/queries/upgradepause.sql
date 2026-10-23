-- name: UpsertUpgradePause :exec
-- A new pause replaces the one the unit was under.
INSERT INTO upgrade_pauses (media_id, unit_id, version_id, reason, paused_at)
VALUES (?, ?, ?, ?, ?)
ON CONFLICT (media_id, unit_id, version_id) DO UPDATE SET reason = excluded.reason, paused_at = excluded.paused_at;

-- name: ListUpgradePauses :many
SELECT media_id, unit_id, version_id, reason, paused_at
FROM upgrade_pauses
WHERE media_id = ?;
