-- name: InsertMedia :one
INSERT INTO media (kind, title, original_title, year, overview, poster_path, tmdb_id, monitored, added_at, refreshed_at,
                   original_language, alternative_titles)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
RETURNING id;

-- name: InsertUnit :one
INSERT INTO units (media_id, parent_id, kind, season_number, episode_number, title, release_date, monitored)
VALUES (?, ?, ?, ?, ?, ?, ?, ?)
RETURNING id;

-- name: InsertVersion :one
INSERT INTO versions (media_id, name, root_folder_id)
VALUES (?, ?, ?)
RETURNING id;

-- name: GetMedia :one
SELECT id, kind, title, original_title, year, overview, poster_path, tmdb_id, monitored, added_at, refreshed_at, original_language, alternative_titles
FROM media
WHERE id = ?;

-- name: ListMedia :many
SELECT id, kind, title, original_title, year, overview, poster_path, tmdb_id, monitored, added_at, refreshed_at, original_language, alternative_titles
FROM media
WHERE id > sqlc.arg(after_id)
ORDER BY id
LIMIT sqlc.arg(page_size);

-- name: ListMediaByKind :many
SELECT id, kind, title, original_title, year, overview, poster_path, tmdb_id, monitored, added_at, refreshed_at, original_language, alternative_titles
FROM media
WHERE kind = sqlc.arg(kind) AND id > sqlc.arg(after_id)
ORDER BY id
LIMIT sqlc.arg(page_size);

-- name: ListUnitsByMedia :many
SELECT id, media_id, parent_id, kind, season_number, episode_number, title, release_date, monitored
FROM units
WHERE media_id = ?
ORDER BY season_number, episode_number, id;

-- name: ListVersionsByMedia :many
SELECT id, media_id, name, root_folder_id, quality_profile_id
FROM versions
WHERE media_id = ?
ORDER BY id;

-- name: SetMediaMonitored :execrows
UPDATE media
SET monitored = ?
WHERE id = ?;

-- name: SetUnitMonitored :execrows
UPDATE units
SET monitored = ?
WHERE id = ? AND media_id = ?;

-- name: UpdateMediaDetails :execrows
UPDATE media
SET title = ?, original_title = ?, year = ?, overview = ?, poster_path = ?, refreshed_at = ?, original_language = ?,
    alternative_titles = ?
WHERE id = ?;

-- name: UpdateUnitDetails :execrows
UPDATE units
SET title = ?, release_date = ?
WHERE id = ? AND media_id = ?;

-- name: SetMediaRefreshedAt :execrows
UPDATE media
SET refreshed_at = ?
WHERE id = ?;

-- name: ListMediaDueForRefresh :many
SELECT id
FROM media
WHERE refreshed_at < sqlc.arg(before)
ORDER BY refreshed_at, id
LIMIT sqlc.arg(batch_size);

-- name: SetVersionQualityProfile :execrows
UPDATE versions
SET quality_profile_id = ?
WHERE id = ? AND media_id = ?;

-- name: SetVersionRootFolder :execrows
UPDATE versions
SET root_folder_id = ?
WHERE id = ? AND media_id = ?;

-- name: ListMediaTitles :many
SELECT id, kind, title, original_title, alternative_titles, year
FROM media
ORDER BY id
LIMIT sqlc.arg(page_size);

-- name: ListCalendar :many
-- The films and episodes that come out from one day to another, with
-- whether a version holds a file of them.
SELECT units.id, units.media_id, units.kind, units.season_number, units.episode_number, units.title, units.release_date,
       units.monitored, media.title AS media_title, media.kind AS media_kind, media.monitored AS media_monitored,
       (SELECT count(*) FROM media_files WHERE media_files.unit_id = units.id) AS held
FROM units
JOIN media ON media.id = units.media_id
WHERE units.kind IN ('movie', 'episode')
  AND units.release_date >= sqlc.arg(from_date)
  AND units.release_date <= sqlc.arg(to_date)
ORDER BY units.release_date, media.title, units.season_number, units.episode_number, units.id
LIMIT sqlc.arg(page_size);

-- name: GetMediaIDByTMDB :one
SELECT id
FROM media
WHERE kind = ? AND tmdb_id = ?;
