-- name: ListMissingUnits :many
-- The monitored films and episodes already out that a version holds no file
-- of. An empty kind, a media_id, a profile_id of 0 or an empty date keeps
-- everything. A unit with two versions is listed once for each.
SELECT units.id AS unit_id, units.media_id, units.kind AS unit_kind, units.season_number, units.episode_number,
       units.title AS unit_title, units.release_date,
       media.title AS media_title, media.kind AS media_kind, media.poster_path,
       versions.id AS version_id, versions.name AS version_name,
       CAST(COALESCE(versions.quality_profile_id, (SELECT d.profile_id FROM quality_profile_defaults d WHERE d.kind = media.kind), 0) AS INTEGER) AS profile_id,
       decisions.searched_at AS decision_at, decisions.outcome AS decision_outcome
FROM units
JOIN media ON media.id = units.media_id
JOIN versions ON versions.media_id = units.media_id
LEFT JOIN unit_decisions decisions ON decisions.media_id = units.media_id AND decisions.unit_id = units.id
WHERE units.kind IN ('movie', 'episode')
  AND units.monitored = 1 AND media.monitored = 1
  AND units.release_date <> '' AND units.release_date <= sqlc.arg(today)
  AND NOT EXISTS (SELECT 1 FROM media_files WHERE media_files.unit_id = units.id AND media_files.version_id = versions.id)
  AND (units.id > sqlc.arg(after_unit_id) OR (units.id = sqlc.arg(after_unit_id) AND versions.id > sqlc.arg(after_version_id)))
  AND (CAST(sqlc.arg(kind) AS TEXT) = '' OR media.kind = CAST(sqlc.arg(kind) AS TEXT))
  AND (CAST(sqlc.arg(media_id) AS INTEGER) = 0 OR units.media_id = CAST(sqlc.arg(media_id) AS INTEGER))
  AND (CAST(sqlc.arg(profile_id) AS INTEGER) = 0
       OR COALESCE(versions.quality_profile_id, (SELECT d.profile_id FROM quality_profile_defaults d WHERE d.kind = media.kind), 0) = CAST(sqlc.arg(profile_id) AS INTEGER))
  AND (CAST(sqlc.arg(from_date) AS TEXT) = '' OR units.release_date >= CAST(sqlc.arg(from_date) AS TEXT))
  AND (CAST(sqlc.arg(to_date) AS TEXT) = '' OR units.release_date <= CAST(sqlc.arg(to_date) AS TEXT))
ORDER BY units.id, versions.id
LIMIT sqlc.arg(page_size);

-- name: ListHeldUnits :many
-- The files the library holds of monitored films and episodes, with the
-- profile that applies to their version; the caller keeps those whose
-- quality is below the cutoff. Same filters as the missing units.
SELECT media_files.id AS file_id, media_files.quality AS file_quality, media_files.size AS file_size,
       units.id AS unit_id, units.media_id, units.kind AS unit_kind, units.season_number, units.episode_number,
       units.title AS unit_title, units.release_date,
       media.title AS media_title, media.kind AS media_kind, media.poster_path,
       versions.id AS version_id, versions.name AS version_name,
       CAST(COALESCE(versions.quality_profile_id, (SELECT d.profile_id FROM quality_profile_defaults d WHERE d.kind = media.kind), 0) AS INTEGER) AS profile_id,
       decisions.searched_at AS decision_at, decisions.outcome AS decision_outcome
FROM media_files
JOIN units ON units.id = media_files.unit_id
JOIN media ON media.id = media_files.media_id
JOIN versions ON versions.id = media_files.version_id
LEFT JOIN unit_decisions decisions ON decisions.media_id = units.media_id AND decisions.unit_id = units.id
WHERE media_files.id > sqlc.arg(after_file_id)
  AND units.monitored = 1 AND media.monitored = 1
  AND (CAST(sqlc.arg(kind) AS TEXT) = '' OR media.kind = CAST(sqlc.arg(kind) AS TEXT))
  AND (CAST(sqlc.arg(media_id) AS INTEGER) = 0 OR units.media_id = CAST(sqlc.arg(media_id) AS INTEGER))
  AND (CAST(sqlc.arg(profile_id) AS INTEGER) = 0
       OR COALESCE(versions.quality_profile_id, (SELECT d.profile_id FROM quality_profile_defaults d WHERE d.kind = media.kind), 0) = CAST(sqlc.arg(profile_id) AS INTEGER))
  AND (CAST(sqlc.arg(from_date) AS TEXT) = '' OR units.release_date >= CAST(sqlc.arg(from_date) AS TEXT))
  AND (CAST(sqlc.arg(to_date) AS TEXT) = '' OR units.release_date <= CAST(sqlc.arg(to_date) AS TEXT))
ORDER BY media_files.id
LIMIT sqlc.arg(page_size);
