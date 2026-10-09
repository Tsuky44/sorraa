-- The unified library model: a media (film or series) made of units (a film,
-- or seasons and episodes), kept in one or more versions (EF-01, EA-03).
-- Timestamps are Unix seconds in UTC; dates are ISO 8601 text (YYYY-MM-DD).

CREATE TABLE media (
    id             INTEGER PRIMARY KEY,
    kind           TEXT    NOT NULL CHECK (kind IN ('movie', 'series')),
    title          TEXT    NOT NULL,
    original_title TEXT    NOT NULL DEFAULT '',
    year           INTEGER NOT NULL DEFAULT 0,
    overview       TEXT    NOT NULL DEFAULT '',
    poster_path    TEXT    NOT NULL DEFAULT '',
    tmdb_id        INTEGER NOT NULL,
    monitored      INTEGER NOT NULL DEFAULT 1 CHECK (monitored IN (0, 1)),
    added_at       INTEGER NOT NULL
) STRICT;

-- A title is in the library once per kind.
CREATE UNIQUE INDEX media_kind_tmdb_id ON media (kind, tmdb_id);

CREATE TABLE units (
    id             INTEGER PRIMARY KEY,
    media_id       INTEGER NOT NULL REFERENCES media (id) ON DELETE CASCADE,
    parent_id      INTEGER REFERENCES units (id) ON DELETE CASCADE,
    kind           TEXT    NOT NULL CHECK (kind IN ('movie', 'season', 'episode')),
    season_number  INTEGER NOT NULL DEFAULT 0,
    episode_number INTEGER NOT NULL DEFAULT 0,
    title          TEXT    NOT NULL DEFAULT '',
    release_date   TEXT    NOT NULL DEFAULT '',
    monitored      INTEGER NOT NULL DEFAULT 1 CHECK (monitored IN (0, 1))
) STRICT;

CREATE INDEX units_media_id ON units (media_id, season_number, episode_number);

CREATE TABLE versions (
    id       INTEGER PRIMARY KEY,
    media_id INTEGER NOT NULL REFERENCES media (id) ON DELETE CASCADE,
    name     TEXT    NOT NULL
) STRICT;

CREATE UNIQUE INDEX versions_media_id_name ON versions (media_id, name);
