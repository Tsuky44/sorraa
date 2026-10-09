-- The blocklist: releases that failed for a media and are not to be taken
-- for it again (EF-15).

CREATE TABLE blocked_releases (
    id           INTEGER PRIMARY KEY,
    media_id     INTEGER NOT NULL REFERENCES media (id) ON DELETE CASCADE,
    release_name TEXT    NOT NULL COLLATE NOCASE,
    -- Where the release came from, and what the download client knew it by.
    indexer_name TEXT    NOT NULL DEFAULT '',
    download_id  TEXT    NOT NULL DEFAULT '',
    -- Why it was blocked.
    reason       TEXT    NOT NULL DEFAULT '',
    blocked_at   INTEGER NOT NULL
) STRICT;

-- A release is blocked once for a media.
CREATE UNIQUE INDEX blocked_releases_media_id_release_name ON blocked_releases (media_id, release_name);
