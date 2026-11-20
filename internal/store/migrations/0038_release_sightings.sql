-- When an accepted release was first seen for a unit of a version while its
-- profile delays (EF-14, ADR 0035). The delay counts from it, so that it does
-- not start again when the release leaves the page of the feed. The row goes
-- when a release is grabbed for the unit, or for its season, or for the
-- whole media.
CREATE TABLE release_sightings (
    media_id      INTEGER NOT NULL REFERENCES media (id) ON DELETE CASCADE,
    unit_id       INTEGER NOT NULL REFERENCES units (id) ON DELETE CASCADE,
    version_id    INTEGER NOT NULL REFERENCES versions (id) ON DELETE CASCADE,
    first_seen_at INTEGER NOT NULL,
    PRIMARY KEY (unit_id, version_id)
) STRICT, WITHOUT ROWID;

-- What a grab for a whole media forgets.
CREATE INDEX release_sightings_media_id ON release_sightings (media_id, version_id);
-- What a grab for a season forgets of its episodes.
CREATE INDEX units_parent_id ON units (parent_id);
