-- Format ladders, required conditions, forbidden formats and the score
-- thresholds of a profile (ADR 0038).

-- A ladder is an ordered list of custom formats, its tiers, of which a
-- release has at most one: the first that matches.
CREATE TABLE format_ladders (
    id          INTEGER PRIMARY KEY,
    name        TEXT    NOT NULL UNIQUE COLLATE NOCASE,
    per_episode INTEGER NOT NULL DEFAULT 0 CHECK (per_episode IN (0, 1))
) STRICT;

-- A tier is a custom format that names its ladder and its place in it; a
-- ladder that is removed takes its tiers, and their scores, with it.
ALTER TABLE custom_formats ADD COLUMN ladder_id INTEGER REFERENCES format_ladders (id) ON DELETE CASCADE;
ALTER TABLE custom_formats ADD COLUMN position INTEGER NOT NULL DEFAULT 0;
ALTER TABLE custom_formats ADD COLUMN in_filename INTEGER NOT NULL DEFAULT 0 CHECK (in_filename IN (0, 1));

CREATE INDEX custom_formats_ladder_id ON custom_formats (ladder_id, position);

ALTER TABLE custom_format_conditions ADD COLUMN required INTEGER NOT NULL DEFAULT 0 CHECK (required IN (0, 1));

-- A profile scores a format or forbids it; the score of a forbidden one is 0.
ALTER TABLE quality_profile_format_scores ADD COLUMN forbidden INTEGER NOT NULL DEFAULT 0 CHECK (forbidden IN (0, 1));

-- 0 for no cutoff; a gain of 1 is any better score, as before.
ALTER TABLE quality_profiles ADD COLUMN format_score_cutoff INTEGER NOT NULL DEFAULT 0;
ALTER TABLE quality_profiles ADD COLUMN min_format_score_gain INTEGER NOT NULL DEFAULT 1;
