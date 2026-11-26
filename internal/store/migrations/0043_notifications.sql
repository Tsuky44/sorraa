-- Notifications (EF-42, ADR 0043): connections to a service (Discord,
-- Telegram, e-mail…) that follow the history as webhooks do, each with its
-- cursor.

CREATE TABLE notifications (
    id         INTEGER PRIMARY KEY,
    name       TEXT    NOT NULL UNIQUE COLLATE NOCASE,
    -- The service: discord, telegram, slack, signal, ntfy, gotify,
    -- pushover, email, webhook.
    provider   TEXT    NOT NULL,
    -- The fields that are not secret: a JSON object of strings.
    settings   TEXT    NOT NULL DEFAULT '{}',
    -- The secret fields: a JSON object of strings, each sealed on its own
    -- (NF-05, ADR 0014).
    secrets    TEXT    NOT NULL DEFAULT '{}',
    -- The kinds of event delivered, separated by commas; empty means all
    -- those the service takes.
    events     TEXT    NOT NULL DEFAULT '',
    enabled    INTEGER NOT NULL DEFAULT 1 CHECK (enabled IN (0, 1)),
    -- The last event of the history the connection went through.
    cursor     INTEGER NOT NULL DEFAULT 0,
    last_error TEXT    NOT NULL DEFAULT ''
) STRICT;

-- The history is rebuilt for two things (ADR 0043).
--
-- The event of the removal of a media outlives it (its history goes with
-- it): it is kept without a media and says what the media was (removed_*).
--
-- An event number is never given twice (AUTOINCREMENT). Without it SQLite
-- gives the next event the number after the highest left: removing a media
-- whose events were the latest handed their numbers again to the next
-- events, which every webhook and notification had already gone past, and
-- they were never told. The sequence starts above every number a cursor has
-- reached.
CREATE TABLE events_next (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    media_id   INTEGER REFERENCES media (id) ON DELETE CASCADE,
    unit_id    INTEGER REFERENCES units (id) ON DELETE SET NULL,
    kind       TEXT    NOT NULL,
    release_name         TEXT NOT NULL DEFAULT '',
    quality              TEXT NOT NULL DEFAULT '',
    indexer_name         TEXT NOT NULL DEFAULT '',
    download_client_name TEXT NOT NULL DEFAULT '',
    message    TEXT    NOT NULL DEFAULT '',
    at         INTEGER NOT NULL,
    request_id INTEGER,
    detail     TEXT    NOT NULL DEFAULT '',
    removed_media_id INTEGER NOT NULL DEFAULT 0,
    removed_kind     TEXT    NOT NULL DEFAULT '',
    removed_title    TEXT    NOT NULL DEFAULT '',
    removed_year     INTEGER NOT NULL DEFAULT 0,
    removed_tmdb_id  INTEGER NOT NULL DEFAULT 0,
    removed_tvdb_id  INTEGER NOT NULL DEFAULT 0,
    removed_imdb_id  TEXT    NOT NULL DEFAULT ''
) STRICT;

INSERT INTO events_next (id, media_id, unit_id, kind, release_name, quality, indexer_name, download_client_name, message, at, request_id, detail)
SELECT id, media_id, unit_id, kind, release_name, quality, indexer_name, download_client_name, message, at, request_id, detail
FROM events;

DROP TABLE events;
ALTER TABLE events_next RENAME TO events;

CREATE INDEX events_media_id ON events (media_id, id);

DELETE FROM sqlite_sequence WHERE name = 'events';
INSERT INTO sqlite_sequence (name, seq)
VALUES ('events', MAX(
    (SELECT COALESCE(MAX(id), 0) FROM events),
    (SELECT COALESCE(MAX(cursor), 0) FROM webhooks)
));
