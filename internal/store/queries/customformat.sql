-- name: InsertCustomFormat :one
INSERT INTO custom_formats (name)
VALUES (?)
RETURNING id;

-- name: UpdateCustomFormat :execrows
UPDATE custom_formats
SET name = ?
WHERE id = ?;

-- name: GetCustomFormat :one
SELECT id, name
FROM custom_formats
WHERE id = ?;

-- name: ListCustomFormats :many
SELECT id, name
FROM custom_formats
ORDER BY name, id
LIMIT sqlc.arg(page_size);

-- name: DeleteCustomFormat :execrows
DELETE FROM custom_formats
WHERE id = ?;

-- name: InsertCustomFormatCondition :exec
INSERT INTO custom_format_conditions (format_id, position, kind, value, negate)
VALUES (?, ?, ?, ?, ?);

-- name: DeleteCustomFormatConditions :exec
DELETE FROM custom_format_conditions
WHERE format_id = ?;

-- name: ListCustomFormatConditions :many
SELECT format_id, position, kind, value, negate
FROM custom_format_conditions
ORDER BY format_id, position;

-- name: InsertQualityProfileFormatScore :exec
INSERT INTO quality_profile_format_scores (profile_id, format_id, score)
VALUES (?, ?, ?);

-- name: DeleteQualityProfileFormatScores :exec
DELETE FROM quality_profile_format_scores
WHERE profile_id = ?;

-- name: ListQualityProfileFormatScores :many
SELECT profile_id, format_id, score
FROM quality_profile_format_scores
ORDER BY profile_id, format_id;
