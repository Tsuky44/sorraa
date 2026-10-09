-- Download clients: the programs grabbed releases are handed to (EF-21),
-- shared by every media (EA-01), with one category per kind of media
-- (EF-22).

CREATE TABLE download_clients (
    id       INTEGER PRIMARY KEY,
    name     TEXT    NOT NULL UNIQUE COLLATE NOCASE,
    kind     TEXT    NOT NULL CHECK (kind IN ('qbittorrent')),
    url      TEXT    NOT NULL,
    username TEXT    NOT NULL DEFAULT '',
    -- Sealed (NF-05, ADR 0014); empty when the client asks for none.
    password TEXT    NOT NULL DEFAULT '',
    enabled  INTEGER NOT NULL DEFAULT 1 CHECK (enabled IN (0, 1)),
    -- 1 is used first.
    priority INTEGER NOT NULL DEFAULT 1,
    movie_category  TEXT NOT NULL,
    series_category TEXT NOT NULL
) STRICT;

CREATE INDEX download_clients_priority ON download_clients (priority, name, id);
