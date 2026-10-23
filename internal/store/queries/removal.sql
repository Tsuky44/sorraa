-- name: DeleteMedia :execrows
-- The units, versions, files, grabs, history and requests of the media go
-- with it.
DELETE FROM media
WHERE id = ?;

-- name: DeleteRequestSeason :execrows
DELETE FROM request_seasons
WHERE request_id = ? AND season_number = ?;

-- name: CountRequestSeasons :one
SELECT count(*)
FROM request_seasons
WHERE request_id = ?;

-- name: DeleteMediaFile :execrows
DELETE FROM media_files
WHERE id = ? AND media_id = ?;
