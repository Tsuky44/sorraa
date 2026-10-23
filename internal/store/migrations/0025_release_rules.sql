-- Rules about the size and the health of releases and about how upgrades
-- are handled (EF-11, EF-14): kept on the quality profile as one document,
-- since they are read and written together. The default is what a profile
-- that says nothing of them follows.
ALTER TABLE quality_profiles ADD COLUMN release_rules TEXT NOT NULL
    DEFAULT '{"size_limits":[],"min_seeders":0,"reject_undersized":false,"pack_upgrade_min_episodes":2,"upgrade_pause_hours":24}';

-- The length of a film, or of an episode of a series, in minutes; 0 when
-- the metadata do not say. The size rules are ignored without it.
ALTER TABLE media ADD COLUMN runtime_minutes INTEGER NOT NULL DEFAULT 0;

-- A unit whose upgrade went wrong rests for a while before it is tried
-- again. Only the moment and the reason are kept: how long it rests is a
-- rule of the profile.
CREATE TABLE upgrade_pauses (
    media_id   INTEGER NOT NULL REFERENCES media (id) ON DELETE CASCADE,
    unit_id    INTEGER NOT NULL REFERENCES units (id) ON DELETE CASCADE,
    version_id INTEGER NOT NULL REFERENCES versions (id) ON DELETE CASCADE,
    reason     TEXT    NOT NULL,
    paused_at  INTEGER NOT NULL,
    PRIMARY KEY (media_id, unit_id, version_id)
) STRICT;
