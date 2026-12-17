-- name: InsertMedia :one
INSERT INTO media (kind, title, original_title, year, overview, poster_path, tmdb_id, monitored, added_at, refreshed_at,
                   original_language, alternative_titles, runtime_minutes, tvdb_id, imdb_id, series_status)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
RETURNING id;

-- name: InsertUnit :one
INSERT INTO units (media_id, parent_id, kind, season_number, episode_number, title, release_date, monitored)
VALUES (?, ?, ?, ?, ?, ?, ?, ?)
RETURNING id;

-- name: InsertVersion :one
INSERT INTO versions (media_id, name, root_folder_id, quality_profile_id)
VALUES (?, ?, ?, ?)
RETURNING id;

-- name: GetMedia :one
SELECT id, kind, title, original_title, year, overview, poster_path, tmdb_id, monitored, added_at, refreshed_at, original_language, alternative_titles, runtime_minutes, tvdb_id, imdb_id, series_status
FROM media
WHERE id = ?;

-- name: ListMedia :many
SELECT id, kind, title, original_title, year, overview, poster_path, tmdb_id, monitored, added_at, refreshed_at, original_language, alternative_titles, runtime_minutes, tvdb_id, imdb_id, series_status
FROM media
WHERE (sqlc.arg(kind) = '' OR kind = sqlc.arg(kind))
  AND (sqlc.arg(search) = '' OR instr(lower(title), sqlc.arg(search)) > 0 OR instr(lower(original_title), sqlc.arg(search)) > 0)
  AND (CAST(sqlc.arg(tmdb_id) AS INTEGER) = 0 OR tmdb_id = CAST(sqlc.arg(tmdb_id) AS INTEGER))
  AND (CAST(sqlc.arg(tvdb_id) AS INTEGER) = 0 OR tvdb_id = CAST(sqlc.arg(tvdb_id) AS INTEGER))
  AND (CAST(sqlc.arg(imdb_id) AS TEXT) = '' OR imdb_id = CAST(sqlc.arg(imdb_id) AS TEXT))
  AND id > sqlc.arg(after_id)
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
    alternative_titles = ?, runtime_minutes = ?, tvdb_id = ?, imdb_id = ?, series_status = ?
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
SELECT id, kind, title, original_title, alternative_titles, year, tmdb_id, tvdb_id, imdb_id
FROM media
ORDER BY id
LIMIT sqlc.arg(page_size);

-- name: ListCalendar :many
-- The films and episodes that come out from one day to another, with
-- whether a version holds a file of them.
SELECT units.id, units.media_id, units.kind, units.season_number, units.episode_number, units.title, units.release_date,
       units.monitored, media.title AS media_title, media.kind AS media_kind, media.monitored AS media_monitored,
       media.tmdb_id AS media_tmdb_id, media.tvdb_id AS media_tvdb_id, media.imdb_id AS media_imdb_id,
       (SELECT count(*) FROM media_files WHERE media_files.unit_id = units.id) AS held
FROM units
JOIN media ON media.id = units.media_id
WHERE units.kind IN ('movie', 'episode')
  AND units.release_date >= sqlc.arg(from_date)
  AND units.release_date <= sqlc.arg(to_date)
ORDER BY units.release_date, media.title, units.season_number, units.episode_number, units.id
LIMIT sqlc.arg(page_size);

-- name: GetMediaIDByTVDB :one
SELECT id
FROM media
WHERE kind = ? AND tvdb_id = ?;

-- name: GetMediaIDByIMDB :one
SELECT id
FROM media
WHERE kind = ? AND imdb_id = ?;

-- name: GetMediaIDByTMDB :one
SELECT id
FROM media
WHERE kind = ? AND tmdb_id = ?;

-- name: ListAllMediaAliases :many
SELECT media_id, title
FROM media_aliases
ORDER BY media_id, title;

-- name: ListMediaAliases :many
SELECT title
FROM media_aliases
WHERE media_id = ?
ORDER BY title;

-- name: InsertMediaAlias :exec
INSERT OR IGNORE INTO media_aliases (media_id, title) VALUES (?, ?);

-- name: DeleteMediaAlias :execrows
DELETE FROM media_aliases WHERE media_id = ? AND title = ?;

-- name: DeleteEpisodeGroups :exec
DELETE FROM episode_groups WHERE media_id = ?;

-- name: InsertEpisodeGroup :exec
INSERT INTO episode_groups (media_id, group_id, name) VALUES (?, ?, ?);

-- name: InsertEpisodeGroupEntry :exec
INSERT OR IGNORE INTO episode_group_entries (media_id, group_id, group_season, group_episode, season, episode)
VALUES (?, ?, ?, ?, ?, ?);

-- name: ListEpisodeGroups :many
SELECT group_id, name FROM episode_groups WHERE media_id = ? ORDER BY name, group_id;

-- name: ListEpisodeGroupEntries :many
SELECT group_id, group_season, group_episode, season, episode
FROM episode_group_entries
WHERE media_id = ?
ORDER BY group_id, group_season, group_episode;

-- name: GetEpisodeOrder :one
SELECT group_id FROM media_episode_order WHERE media_id = ?;

-- name: SetEpisodeOrder :exec
INSERT INTO media_episode_order (media_id, group_id) VALUES (?, ?)
ON CONFLICT (media_id) DO UPDATE SET group_id = excluded.group_id;

-- name: ClearEpisodeOrder :exec
DELETE FROM media_episode_order WHERE media_id = ?;

-- name: HasEpisodeGroup :one
SELECT count(*) FROM episode_groups WHERE media_id = ? AND group_id = ?;

-- name: GetMediaTitleKind :one
SELECT kind FROM media WHERE id = ?;

-- name: ListEpisodeJoins :many
SELECT season_number, per FROM media_episode_joins WHERE media_id = ? ORDER BY season_number;

-- name: SetEpisodeJoin :exec
INSERT INTO media_episode_joins (media_id, season_number, per) VALUES (?, ?, ?)
ON CONFLICT (media_id, season_number) DO UPDATE SET per = excluded.per;

-- name: AddEpisodeJoin :exec
-- A join found by evidence never replaces a join or a choice recorded.
INSERT OR IGNORE INTO media_episode_joins (media_id, season_number, per) VALUES (?, ?, ?);
