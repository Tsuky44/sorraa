-- name: InsertEvent :exec
INSERT INTO events (media_id, unit_id, kind, release_name, quality, indexer_name, download_client_name, message, at, request_id, detail,
                    removed_media_id, removed_kind, removed_title, removed_year, removed_tmdb_id, removed_tvdb_id, removed_imdb_id)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: ListEvents :many
-- The criteria of the activity (ADR 0045); an empty one keeps every event.
-- media_id 0 lists the events of every media. kinds, indexers and clients
-- are their values each between two unit separators (char 31); since and
-- until are Unix seconds, 0 for no bound; search is in lower case.
SELECT sqlc.embed(events), media.title AS media_title
FROM events
JOIN media ON media.id = events.media_id
WHERE events.id < sqlc.arg(before_id)
  AND events.kind NOT IN ('request_changed', 'requested', 'import_started')
  AND (CAST(sqlc.arg(media_id) AS INTEGER) = 0 OR events.media_id = CAST(sqlc.arg(media_id) AS INTEGER))
  -- unit_id 0 lists the events of every unit; an episode takes those of
  -- its season along (ADR 0046).
  AND (CAST(sqlc.arg(unit_id) AS INTEGER) = 0 OR events.unit_id = CAST(sqlc.arg(unit_id) AS INTEGER)
       OR events.unit_id IN (SELECT seasons.id FROM units AS episodes
                             JOIN units AS seasons ON seasons.media_id = episodes.media_id AND seasons.kind = 'season'
                                                  AND seasons.season_number = episodes.season_number
                             WHERE episodes.id = CAST(sqlc.arg(unit_id) AS INTEGER) AND episodes.kind = 'episode'))
  AND (CAST(sqlc.arg(kinds) AS TEXT) = '' OR instr(CAST(sqlc.arg(kinds) AS TEXT), char(31) || events.kind || char(31)) > 0)
  AND (CAST(sqlc.arg(media_kind) AS TEXT) = '' OR media.kind = CAST(sqlc.arg(media_kind) AS TEXT))
  AND (CAST(sqlc.arg(indexers) AS TEXT) = '' OR instr(CAST(sqlc.arg(indexers) AS TEXT), char(31) || events.indexer_name || char(31)) > 0)
  AND (CAST(sqlc.arg(clients) AS TEXT) = '' OR instr(CAST(sqlc.arg(clients) AS TEXT), char(31) || events.download_client_name || char(31)) > 0)
  AND (CAST(sqlc.arg(since) AS INTEGER) = 0 OR events.at >= CAST(sqlc.arg(since) AS INTEGER))
  AND (CAST(sqlc.arg(until) AS INTEGER) = 0 OR events.at < CAST(sqlc.arg(until) AS INTEGER))
  AND (CAST(sqlc.arg(search) AS TEXT) = ''
       OR instr(lower(events.release_name), CAST(sqlc.arg(search) AS TEXT)) > 0
       OR instr(lower(media.title), CAST(sqlc.arg(search) AS TEXT)) > 0
       OR instr(lower(events.message), CAST(sqlc.arg(search) AS TEXT)) > 0
       OR instr(lower(events.indexer_name), CAST(sqlc.arg(search) AS TEXT)) > 0
       OR instr(lower(events.download_client_name), CAST(sqlc.arg(search) AS TEXT)) > 0)
ORDER BY events.id DESC
LIMIT sqlc.arg(page_size);

-- name: CountEventKinds :many
-- How many events each kind holds under the criteria of ListEvents, the
-- kinds aside.
SELECT events.kind, COUNT(*) AS events
FROM events
JOIN media ON media.id = events.media_id
WHERE events.kind NOT IN ('request_changed', 'requested', 'import_started')
  AND (CAST(sqlc.arg(media_id) AS INTEGER) = 0 OR events.media_id = CAST(sqlc.arg(media_id) AS INTEGER))
  -- unit_id 0 lists the events of every unit; an episode takes those of
  -- its season along (ADR 0046).
  AND (CAST(sqlc.arg(unit_id) AS INTEGER) = 0 OR events.unit_id = CAST(sqlc.arg(unit_id) AS INTEGER)
       OR events.unit_id IN (SELECT seasons.id FROM units AS episodes
                             JOIN units AS seasons ON seasons.media_id = episodes.media_id AND seasons.kind = 'season'
                                                  AND seasons.season_number = episodes.season_number
                             WHERE episodes.id = CAST(sqlc.arg(unit_id) AS INTEGER) AND episodes.kind = 'episode'))
  AND (CAST(sqlc.arg(media_kind) AS TEXT) = '' OR media.kind = CAST(sqlc.arg(media_kind) AS TEXT))
  AND (CAST(sqlc.arg(indexers) AS TEXT) = '' OR instr(CAST(sqlc.arg(indexers) AS TEXT), char(31) || events.indexer_name || char(31)) > 0)
  AND (CAST(sqlc.arg(clients) AS TEXT) = '' OR instr(CAST(sqlc.arg(clients) AS TEXT), char(31) || events.download_client_name || char(31)) > 0)
  AND (CAST(sqlc.arg(since) AS INTEGER) = 0 OR events.at >= CAST(sqlc.arg(since) AS INTEGER))
  AND (CAST(sqlc.arg(until) AS INTEGER) = 0 OR events.at < CAST(sqlc.arg(until) AS INTEGER))
  AND (CAST(sqlc.arg(search) AS TEXT) = ''
       OR instr(lower(events.release_name), CAST(sqlc.arg(search) AS TEXT)) > 0
       OR instr(lower(media.title), CAST(sqlc.arg(search) AS TEXT)) > 0
       OR instr(lower(events.message), CAST(sqlc.arg(search) AS TEXT)) > 0
       OR instr(lower(events.indexer_name), CAST(sqlc.arg(search) AS TEXT)) > 0
       OR instr(lower(events.download_client_name), CAST(sqlc.arg(search) AS TEXT)) > 0)
GROUP BY events.kind;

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
