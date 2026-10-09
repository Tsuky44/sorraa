-- Quality profiles: which qualities are accepted, in which order, and how
-- far to go (EF-11). They are shared by every media (EA-01), with at most
-- one default profile per kind of media.

CREATE TABLE quality_profiles (
    id               INTEGER PRIMARY KEY,
    name             TEXT    NOT NULL UNIQUE COLLATE NOCASE,
    cutoff           TEXT    NOT NULL,
    upgrades_allowed INTEGER NOT NULL DEFAULT 1 CHECK (upgrades_allowed IN (0, 1))
) STRICT;

-- The accepted qualities of a profile, the most wanted at position 0.
CREATE TABLE quality_profile_qualities (
    profile_id INTEGER NOT NULL REFERENCES quality_profiles (id) ON DELETE CASCADE,
    position   INTEGER NOT NULL,
    quality    TEXT    NOT NULL,
    PRIMARY KEY (profile_id, position),
    UNIQUE (profile_id, quality)
) STRICT, WITHOUT ROWID;

CREATE TABLE quality_profile_defaults (
    kind       TEXT PRIMARY KEY CHECK (kind IN ('movie', 'series')),
    profile_id INTEGER NOT NULL REFERENCES quality_profiles (id) ON DELETE CASCADE
) STRICT, WITHOUT ROWID;

CREATE INDEX quality_profile_defaults_profile_id ON quality_profile_defaults (profile_id);

-- Three profiles to start from; they are the user's to change or remove.
INSERT INTO quality_profiles (id, name, cutoff, upgrades_allowed)
VALUES (1, 'HD 1080p', 'bluray-1080p', 1),
       (2, 'Ultra HD 2160p', 'bluray-2160p', 1),
       (3, 'Any', 'bluray-1080p', 1);

INSERT INTO quality_profile_qualities (profile_id, position, quality)
VALUES (1, 0, 'bluray-1080p'), (1, 1, 'webdl-1080p'), (1, 2, 'webrip-1080p'), (1, 3, 'hdtv-1080p'),
       (1, 4, 'bluray-720p'), (1, 5, 'webdl-720p'), (1, 6, 'webrip-720p'), (1, 7, 'hdtv-720p'),

       (2, 0, 'bluray-2160p'), (2, 1, 'webdl-2160p'), (2, 2, 'webrip-2160p'), (2, 3, 'hdtv-2160p'),
       (2, 4, 'bluray-1080p'), (2, 5, 'webdl-1080p'), (2, 6, 'webrip-1080p'), (2, 7, 'hdtv-1080p'),

       (3, 0, 'bluray-2160p'), (3, 1, 'webdl-2160p'), (3, 2, 'webrip-2160p'), (3, 3, 'hdtv-2160p'),
       (3, 4, 'bluray-1080p'), (3, 5, 'webdl-1080p'), (3, 6, 'webrip-1080p'), (3, 7, 'hdtv-1080p'),
       (3, 8, 'bluray-720p'), (3, 9, 'webdl-720p'), (3, 10, 'webrip-720p'), (3, 11, 'hdtv-720p'),
       (3, 12, 'bluray-480p'), (3, 13, 'webdl-480p'), (3, 14, 'webrip-480p'), (3, 15, 'dvd'), (3, 16, 'sdtv');

INSERT INTO quality_profile_defaults (kind, profile_id)
VALUES ('movie', 1), ('series', 1);
