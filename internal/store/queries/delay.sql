-- name: SightRelease :one
-- The earliest sighting is kept.
INSERT INTO release_sightings (media_id, unit_id, version_id, first_seen_at)
VALUES (?, ?, ?, ?)
ON CONFLICT (unit_id, version_id) DO UPDATE SET first_seen_at = MIN(first_seen_at, excluded.first_seen_at)
RETURNING first_seen_at;

-- name: ForgetSightings :exec
-- A grab for unit 0 is for the whole media; one for a season covers its
-- episodes.
DELETE FROM release_sightings
WHERE release_sightings.media_id = sqlc.arg(media_id)
  AND release_sightings.version_id = sqlc.arg(version_id)
  AND (CAST(sqlc.arg(unit_id) AS INTEGER) = 0
       OR release_sightings.unit_id = CAST(sqlc.arg(unit_id) AS INTEGER)
       OR release_sightings.unit_id IN (SELECT units.id FROM units WHERE units.parent_id = CAST(sqlc.arg(unit_id) AS INTEGER)));
