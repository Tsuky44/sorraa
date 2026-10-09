-- The history of a media (EF-41): what was searched, grabbed, imported,
-- upgraded, and what went wrong.

CREATE TABLE events (
    id         INTEGER PRIMARY KEY,
    media_id   INTEGER NOT NULL REFERENCES media (id) ON DELETE CASCADE,
    -- The unit the event is about; NULL for the whole media.
    unit_id    INTEGER REFERENCES units (id) ON DELETE SET NULL,
    kind       TEXT    NOT NULL,
    -- What the event is about, when it is about a release: its name, its
    -- quality, where it came from and went to.
    release_name         TEXT NOT NULL DEFAULT '',
    quality              TEXT NOT NULL DEFAULT '',
    indexer_name         TEXT NOT NULL DEFAULT '',
    download_client_name TEXT NOT NULL DEFAULT '',
    -- What happened, in a sentence: a path, a reason.
    message    TEXT    NOT NULL DEFAULT '',
    at         INTEGER NOT NULL
) STRICT;

CREATE INDEX events_media_id ON events (media_id, id);
