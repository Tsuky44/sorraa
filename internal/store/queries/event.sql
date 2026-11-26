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
  -- unit_id 0 lists the events of every unit; an episode takes those of
  -- its season along (ADR 0044).
  AND (CAST(sqlc.arg(unit_id) AS INTEGER) = 0 OR events.unit_id = CAST(sqlc.arg(unit_id) AS INTEGER)
       OR events.unit_id IN (SELECT seasons.id FROM units AS episodes
                             JOIN units AS seasons ON seasons.media_id = episodes.media_id AND seasons.kind = 'season'
                                                  AND seasons.season_number = episodes.season_number
                             WHERE episodes.id = CAST(sqlc.arg(unit_id) AS INTEGER) AND episodes.kind = 'episode'))
ORDER BY events.id DESC
LIMIT sqlc.arg(page_size);

-- name: DeleteEvent :execrows
DELETE FROM events
WHERE id = ?;

-- name: ListArrivalEvents :many
-- The imports of the units of a media, the latest first: the first one of
-- a unit tells whether its file filled an empty place or replaced one.
SELECT CAST(unit_id AS INTEGER) AS unit_id, kind
FROM events
WHERE media_id = ? AND unit_id IS NOT NULL AND kind IN ('imported', 'upgraded')
ORDER BY id DESC
LIMIT sqlc.arg(page_size);
