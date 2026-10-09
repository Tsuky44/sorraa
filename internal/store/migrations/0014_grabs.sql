-- Grabs: the releases handed to a download client (ADR 0015). The queue,
-- the blacklist and the history build on them.

CREATE TABLE grabs (
    id         INTEGER PRIMARY KEY,
    media_id   INTEGER NOT NULL REFERENCES media (id) ON DELETE CASCADE,
    -- The unit the release was searched for; NULL for the whole media.
    unit_id    INTEGER REFERENCES units (id) ON DELETE SET NULL,
    version_id INTEGER NOT NULL,
    -- Where the release came from and went to. The names are kept: they
    -- outlive an indexer or a client that is removed.
    indexer_id           INTEGER NOT NULL,
    indexer_name         TEXT    NOT NULL,
    download_client_id   INTEGER NOT NULL,
    download_client_name TEXT    NOT NULL,
    release_name TEXT    NOT NULL,
    guid         TEXT    NOT NULL,
    protocol     TEXT    NOT NULL CHECK (protocol IN ('usenet', 'torrent')),
    size         INTEGER NOT NULL DEFAULT 0,
    -- What the download client knows the release by: the info hash of a
    -- torrent.
    download_id  TEXT    NOT NULL,
    status       TEXT    NOT NULL,
    grabbed_at   INTEGER NOT NULL
) STRICT;

CREATE INDEX grabs_media_id ON grabs (media_id, id);
CREATE INDEX grabs_download_id ON grabs (download_id);
