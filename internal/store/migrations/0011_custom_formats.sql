-- Custom formats: named sets of conditions on a release, shared by every
-- media (EF-12, EA-01), and the score each quality profile gives them.

CREATE TABLE custom_formats (
    id   INTEGER PRIMARY KEY,
    name TEXT NOT NULL UNIQUE COLLATE NOCASE
) STRICT;

CREATE TABLE custom_format_conditions (
    format_id INTEGER NOT NULL REFERENCES custom_formats (id) ON DELETE CASCADE,
    position  INTEGER NOT NULL,
    kind      TEXT    NOT NULL,
    value     TEXT    NOT NULL,
    negate    INTEGER NOT NULL DEFAULT 0 CHECK (negate IN (0, 1)),
    PRIMARY KEY (format_id, position)
) STRICT, WITHOUT ROWID;

-- A format that is removed takes its scores with it.
CREATE TABLE quality_profile_format_scores (
    profile_id INTEGER NOT NULL REFERENCES quality_profiles (id) ON DELETE CASCADE,
    format_id  INTEGER NOT NULL REFERENCES custom_formats (id) ON DELETE CASCADE,
    score      INTEGER NOT NULL,
    PRIMARY KEY (profile_id, format_id)
) STRICT, WITHOUT ROWID;

CREATE INDEX quality_profile_format_scores_format_id ON quality_profile_format_scores (format_id);

ALTER TABLE quality_profiles ADD COLUMN min_format_score INTEGER NOT NULL DEFAULT 0;
