-- name: InsertNotification :one
INSERT INTO notifications (name, provider, settings, secrets, events, enabled, cursor)
VALUES (?, ?, ?, ?, ?, ?, ?)
RETURNING id;

-- name: UpdateNotification :execrows
UPDATE notifications
SET name = ?, provider = ?, settings = ?, secrets = ?, events = ?, enabled = ?
WHERE id = ?;

-- name: GetNotification :one
SELECT *
FROM notifications
WHERE id = ?;

-- name: ListNotifications :many
SELECT *
FROM notifications
ORDER BY name, id
LIMIT sqlc.arg(page_size);

-- name: DeleteNotification :execrows
DELETE FROM notifications
WHERE id = ?;

-- name: AdvanceNotification :execrows
UPDATE notifications
SET cursor = ?, last_error = ?
WHERE id = ?;

-- name: UpsertLiveMessage :exec
-- A message that follows its download (ADR 0053), written whole.
INSERT INTO notification_live (notification_id, grab_id, event_id, ref, stage, progress, files, upgraded, file, reason, since, updated_at,
                               phase, request_event_id)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (notification_id, grab_id) DO UPDATE
SET event_id = excluded.event_id, ref = excluded.ref, stage = excluded.stage, progress = excluded.progress,
    files = excluded.files, upgraded = excluded.upgraded, file = excluded.file, reason = excluded.reason,
    since = excluded.since, updated_at = excluded.updated_at,
    phase = excluded.phase, request_event_id = excluded.request_event_id;

-- name: GetLiveMessage :one
SELECT *
FROM notification_live
WHERE notification_id = ? AND grab_id = ?;

-- name: ListLiveMessages :many
-- The messages a connection follows, the longest unchanged first.
SELECT *
FROM notification_live
WHERE notification_id = ?
ORDER BY updated_at, grab_id
LIMIT sqlc.arg(page_size);

-- name: DeleteLiveMessage :exec
DELETE FROM notification_live
WHERE notification_id = ? AND grab_id = ?;

-- name: UpsertHealthMessage :exec
-- A message that told a health problem (ADR 0071).
INSERT INTO notification_health (notification_id, event_id, ref)
VALUES (?, ?, ?)
ON CONFLICT (notification_id, event_id) DO UPDATE SET ref = excluded.ref;

-- name: ListHealthMessages :many
-- Those of a connection, the oldest first.
SELECT *
FROM notification_health
WHERE notification_id = ?
ORDER BY event_id
LIMIT sqlc.arg(page_size);

-- name: DeleteHealthMessage :exec
DELETE FROM notification_health
WHERE notification_id = ? AND event_id = ?;

-- name: GetOutageStart :one
-- The first health problem since the return to health before an event.
SELECT id, at
FROM events
WHERE kind = 'health_degraded'
  AND id < CAST(sqlc.arg(before_id) AS INTEGER)
  AND id > COALESCE((SELECT MAX(restored.id) FROM events AS restored
                     WHERE restored.kind = 'health_restored' AND restored.id < CAST(sqlc.arg(before_id) AS INTEGER)), 0)
ORDER BY id
LIMIT 1;
