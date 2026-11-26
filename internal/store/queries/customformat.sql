-- name: InsertCustomFormat :one
INSERT INTO custom_formats (name, ladder_id, position, in_filename)
VALUES (?, ?, ?, ?)
RETURNING id;

-- name: UpdateCustomFormat :execrows
UPDATE custom_formats
SET name = ?, in_filename = ?
WHERE id = ? AND ladder_id IS NULL;

-- name: UpdateLadderTier :execrows
UPDATE custom_formats
SET name = ?, position = ?, in_filename = ?
WHERE id = ? AND ladder_id = ?;

-- name: GetCustomFormat :one
SELECT id, name, ladder_id, position, in_filename
FROM custom_formats
WHERE id = ?;

-- name: ListCustomFormats :many
SELECT id, name, ladder_id, position, in_filename
FROM custom_formats
ORDER BY name, id
LIMIT sqlc.arg(page_size);

-- name: DeleteCustomFormat :execrows
DELETE FROM custom_formats
WHERE id = ? AND ladder_id IS NULL;

-- name: DeleteLadderTier :exec
DELETE FROM custom_formats
WHERE id = ? AND ladder_id = ?;

-- name: ListLadderTierIDs :many
SELECT id
FROM custom_formats
WHERE ladder_id = ?
ORDER BY position, id;

-- name: InsertCustomFormatCondition :exec
INSERT INTO custom_format_conditions (format_id, position, kind, value, negate, required)
VALUES (?, ?, ?, ?, ?, ?);

-- name: DeleteCustomFormatConditions :exec
DELETE FROM custom_format_conditions
WHERE format_id = ?;

-- name: ListCustomFormatConditions :many
SELECT format_id, position, kind, value, negate, required
FROM custom_format_conditions
ORDER BY format_id, position;

-- name: InsertQualityProfileFormatScore :exec
INSERT INTO quality_profile_format_scores (profile_id, format_id, score, forbidden)
VALUES (?, ?, ?, ?);

-- name: DeleteQualityProfileFormatScores :exec
DELETE FROM quality_profile_format_scores
WHERE profile_id = ?;

-- name: ListQualityProfileFormatScores :many
SELECT profile_id, format_id, score, forbidden
FROM quality_profile_format_scores
ORDER BY profile_id, format_id;

-- name: InsertFormatLadder :one
INSERT INTO format_ladders (name, per_episode)
VALUES (?, ?)
RETURNING id;

-- name: UpdateFormatLadder :execrows
UPDATE format_ladders
SET name = ?, per_episode = ?
WHERE id = ?;

-- name: ListFormatLadders :many
SELECT id, name, per_episode
FROM format_ladders
ORDER BY name, id
LIMIT sqlc.arg(page_size);

-- name: DeleteFormatLadder :execrows
DELETE FROM format_ladders
WHERE id = ?;
