-- name: InsertEvent :exec
INSERT INTO events (media_id, unit_id, kind, release_name, quality, indexer_name, download_client_name, message, at, request_id, detail,
                    removed_media_id, removed_kind, removed_title, removed_year, removed_tmdb_id, removed_tvdb_id, removed_imdb_id)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: ListEvents :many
-- media_id 0 lists the events of every media.
SELECT sqlc.embed(events), media.title AS media_title
FROM events
JOIN media ON media.id = events.media_id
WHERE events.id < sqlc.arg(before_id)
  AND events.kind <> 'request_changed'
  AND (CAST(sqlc.arg(media_id) AS INTEGER) = 0 OR events.media_id = CAST(sqlc.arg(media_id) AS INTEGER))
ORDER BY events.id DESC
LIMIT sqlc.arg(page_size);

-- name: DeleteEvent :execrows
DELETE FROM events
WHERE id = ?;
