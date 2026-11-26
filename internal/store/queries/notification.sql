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
