-- Seeing why (phase 5): the last decision of the engine for each film,
-- season or episode, the health of the installation, and health changes in
-- the history so that the webhooks tell them (ADR 0024).

-- The last automatic search of a unit and what the engine concluded.
CREATE TABLE unit_decisions (
    media_id    INTEGER NOT NULL REFERENCES media (id) ON DELETE CASCADE,
    -- The film, season or episode searched for; 0 for the whole media.
    unit_id     INTEGER NOT NULL,
    searched_at INTEGER NOT NULL,
    -- accepted: the engine took a release; rejected: it found some and
    -- refused them all; nothing_found: the indexers had none.
    outcome     TEXT    NOT NULL CHECK (outcome IN ('accepted', 'rejected', 'nothing_found')),
    -- How many releases were weighed.
    releases    INTEGER NOT NULL DEFAULT 0,
    -- The release closest to being taken, as JSON; empty when none.
    candidate   TEXT    NOT NULL DEFAULT '',
    PRIMARY KEY (media_id, unit_id)
) STRICT, WITHOUT ROWID;

-- What is wrong now: one row per problem, kept while it lasts.
CREATE TABLE health_issues (
    key      TEXT    PRIMARY KEY,
    code     TEXT    NOT NULL,
    severity TEXT    NOT NULL CHECK (severity IN ('error', 'warning', 'info')),
    -- What the problem is about: an indexer, a download client, a root
    -- folder; subject_id is 0 when it is about none in particular.
    subject_kind TEXT NOT NULL,
    subject_id   INTEGER NOT NULL DEFAULT 0,
    subject_name TEXT NOT NULL DEFAULT '',
    detail   TEXT    NOT NULL DEFAULT '',
    since    INTEGER NOT NULL
) STRICT, WITHOUT ROWID;

-- The history now also tells what is not about a media (health changes):
-- media_id may be NULL. SQLite cannot relax a column in place.
CREATE TABLE events_next (
    id         INTEGER PRIMARY KEY,
    media_id   INTEGER REFERENCES media (id) ON DELETE CASCADE,
    unit_id    INTEGER REFERENCES units (id) ON DELETE SET NULL,
    kind       TEXT    NOT NULL,
    release_name         TEXT NOT NULL DEFAULT '',
    quality              TEXT NOT NULL DEFAULT '',
    indexer_name         TEXT NOT NULL DEFAULT '',
    download_client_name TEXT NOT NULL DEFAULT '',
    message    TEXT    NOT NULL DEFAULT '',
    at         INTEGER NOT NULL
) STRICT;

INSERT INTO events_next (id, media_id, unit_id, kind, release_name, quality, indexer_name, download_client_name, message, at)
SELECT id, media_id, unit_id, kind, release_name, quality, indexer_name, download_client_name, message, at
FROM events;

DROP TABLE events;
ALTER TABLE events_next RENAME TO events;

CREATE INDEX events_media_id ON events (media_id, id);
