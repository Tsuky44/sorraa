-- name: InsertWebhook :one
INSERT INTO webhooks (name, url, secret, events, enabled, cursor)
VALUES (?, ?, ?, ?, ?, ?)
RETURNING id;

-- name: UpdateWebhook :execrows
UPDATE webhooks
SET name = ?, url = ?, secret = ?, events = ?, enabled = ?
WHERE id = ?;

-- name: GetWebhook :one
SELECT *
FROM webhooks
WHERE id = ?;

-- name: ListWebhooks :many
SELECT *
FROM webhooks
ORDER BY name, id
LIMIT sqlc.arg(page_size);

-- name: DeleteWebhook :execrows
DELETE FROM webhooks
WHERE id = ?;

-- name: AdvanceWebhook :execrows
UPDATE webhooks
SET cursor = ?, last_error = ?
WHERE id = ?;

-- name: LastEventID :one
SELECT CAST(COALESCE(MAX(id), 0) AS INTEGER)
FROM events;

-- name: ListEventsAfter :many
SELECT sqlc.embed(events), media.title AS media_title, media.kind AS media_kind, media.tmdb_id AS media_tmdb_id,
       media.tvdb_id AS media_tvdb_id, media.imdb_id AS media_imdb_id, media.year AS media_year,
       media.poster_path AS media_poster_path, units.title AS unit_title,
       units.kind AS unit_kind, units.season_number AS season_number, units.episode_number AS episode_number,
       requests.requester_name AS requester_name
FROM events
LEFT JOIN media ON media.id = events.media_id
LEFT JOIN units ON units.id = events.unit_id
LEFT JOIN requests ON requests.id = events.request_id
WHERE events.id > sqlc.arg(after_id)
ORDER BY events.id
LIMIT sqlc.arg(page_size);
