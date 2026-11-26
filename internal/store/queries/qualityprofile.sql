-- name: InsertQualityProfile :one
INSERT INTO quality_profiles (name, cutoff, upgrades_allowed, languages, language_required, min_format_score, subtitle_languages, delay_hours, release_rules, format_score_cutoff, min_format_score_gain)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
RETURNING id;

-- name: UpdateQualityProfile :execrows
UPDATE quality_profiles
SET name = ?, cutoff = ?, upgrades_allowed = ?, languages = ?, language_required = ?, min_format_score = ?, subtitle_languages = ?, delay_hours = ?, release_rules = ?, format_score_cutoff = ?, min_format_score_gain = ?
WHERE id = ?;

-- name: GetQualityProfile :one
SELECT id, name, cutoff, upgrades_allowed, languages, language_required, min_format_score, subtitle_languages, delay_hours, release_rules, format_score_cutoff, min_format_score_gain
FROM quality_profiles
WHERE id = ?;

-- name: ListQualityProfiles :many
SELECT id, name, cutoff, upgrades_allowed, languages, language_required, min_format_score, subtitle_languages, delay_hours, release_rules, format_score_cutoff, min_format_score_gain
FROM quality_profiles
ORDER BY name, id
LIMIT sqlc.arg(page_size);

-- name: DeleteQualityProfile :execrows
DELETE FROM quality_profiles
WHERE id = ?;

-- name: InsertQualityProfileQuality :exec
INSERT INTO quality_profile_qualities (profile_id, position, quality)
VALUES (?, ?, ?);

-- name: DeleteQualityProfileQualities :exec
DELETE FROM quality_profile_qualities
WHERE profile_id = ?;

-- name: ListQualityProfileQualities :many
SELECT profile_id, position, quality
FROM quality_profile_qualities
ORDER BY profile_id, position;

-- name: ListQualityProfileDefaults :many
SELECT kind, profile_id
FROM quality_profile_defaults
ORDER BY kind;

-- name: DeleteQualityProfileDefaults :exec
DELETE FROM quality_profile_defaults
WHERE profile_id = ?;

-- name: UpsertQualityProfileDefault :exec
INSERT INTO quality_profile_defaults (kind, profile_id)
VALUES (?, ?)
ON CONFLICT (kind) DO UPDATE SET profile_id = excluded.profile_id;
