-- name: InsertBlockedRelease :exec
-- A release already blocked for the media stays as it is.
INSERT INTO blocked_releases (media_id, release_name, indexer_name, download_id, info_hash, guid, reason, blocked_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (media_id, release_name) DO NOTHING;

-- name: ListBlockedReleases :many
-- media_id 0 lists the blocked releases of every media.
SELECT sqlc.embed(blocked_releases), media.title AS media_title
FROM blocked_releases
JOIN media ON media.id = blocked_releases.media_id
WHERE blocked_releases.id < sqlc.arg(before_id)
  AND (CAST(sqlc.arg(media_id) AS INTEGER) = 0 OR blocked_releases.media_id = CAST(sqlc.arg(media_id) AS INTEGER))
ORDER BY blocked_releases.id DESC
LIMIT sqlc.arg(page_size);

-- name: ListBlockedIdentities :many
SELECT release_name, indexer_name, info_hash, guid
FROM blocked_releases
WHERE media_id = ?
ORDER BY id
LIMIT sqlc.arg(page_size);

-- name: DeleteBlockedRelease :execrows
DELETE FROM blocked_releases
WHERE id = ?;

-- name: DeleteBlockedReleasesOfGrab :execrows
-- The blocklist entry a failed grab left: of its media, by its name or the
-- identifier its download client knew it by.
DELETE FROM blocked_releases
WHERE media_id = sqlc.arg(media_id)
  AND (release_name = sqlc.arg(release_name) OR (CAST(sqlc.arg(download_id) AS TEXT) <> '' AND download_id = CAST(sqlc.arg(download_id) AS TEXT)));

-- name: GetGrab :one
SELECT sqlc.embed(grabs), media.title AS media_title
FROM grabs
JOIN media ON media.id = grabs.media_id
WHERE grabs.id = ?;
