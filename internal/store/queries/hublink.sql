-- name: ListActiveDownloads :many
-- The grabs still followed in their download client, with what OnyxHub
-- needs to know of their media and season.
SELECT sqlc.embed(grabs), media.title AS media_title, media.kind AS media_kind, media.tmdb_id AS media_tmdb_id,
       CAST(COALESCE(units.season_number, 0) AS INTEGER) AS season_number
FROM grabs
JOIN media ON media.id = grabs.media_id
LEFT JOIN units ON units.id = grabs.unit_id
WHERE grabs.status IN ('sent', 'queued', 'downloading', 'paused', 'stalled')
ORDER BY grabs.id
LIMIT sqlc.arg(page_size);
