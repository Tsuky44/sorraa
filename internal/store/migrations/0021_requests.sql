-- Requests (EA-06, ADR 0017): who asked for a film or for some seasons of a
-- series. Whether a request is served is read from the media, not stored.

CREATE TABLE requests (
    id             INTEGER PRIMARY KEY,
    media_id       INTEGER NOT NULL REFERENCES media (id) ON DELETE CASCADE,
    -- How the requester is shown, and what the calling application knows
    -- them by; both are kept as given.
    requester_name TEXT    NOT NULL,
    requester_ref  TEXT    NOT NULL DEFAULT '',
    created_at     INTEGER NOT NULL
) STRICT;

CREATE INDEX requests_media_id ON requests (media_id, id);
CREATE INDEX requests_requester_ref ON requests (requester_ref, id);

-- The seasons a request asks for; none for a film.
CREATE TABLE request_seasons (
    request_id    INTEGER NOT NULL REFERENCES requests (id) ON DELETE CASCADE,
    season_number INTEGER NOT NULL CHECK (season_number >= 0),
    PRIMARY KEY (request_id, season_number)
) STRICT, WITHOUT ROWID;
