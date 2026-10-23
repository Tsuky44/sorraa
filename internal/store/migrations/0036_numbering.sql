-- Hard numbering (EF-05): the other titles a media goes by, and the other
-- orders a series is numbered in.

-- Aliases: those the metadata source lists ('tmdb', replaced at each
-- refresh) and those added by hand ('manual', never touched by a refresh).
CREATE TABLE media_aliases (
    media_id INTEGER NOT NULL REFERENCES media (id) ON DELETE CASCADE,
    title    TEXT    NOT NULL COLLATE NOCASE,
    source   TEXT    NOT NULL CHECK (source IN ('tmdb', 'manual')),
    PRIMARY KEY (media_id, title)
) STRICT;

-- Episode groups of a series, as the metadata source lists them.
CREATE TABLE episode_groups (
    media_id INTEGER NOT NULL REFERENCES media (id) ON DELETE CASCADE,
    group_id TEXT    NOT NULL,
    name     TEXT    NOT NULL,
    PRIMARY KEY (media_id, group_id)
) STRICT;

-- Where each episode of a group sits in the aired order.
CREATE TABLE episode_group_entries (
    media_id      INTEGER NOT NULL,
    group_id      TEXT    NOT NULL,
    group_season  INTEGER NOT NULL,
    group_episode INTEGER NOT NULL,
    season        INTEGER NOT NULL,
    episode       INTEGER NOT NULL,
    PRIMARY KEY (media_id, group_id, group_season, group_episode),
    FOREIGN KEY (media_id, group_id) REFERENCES episode_groups (media_id, group_id) ON DELETE CASCADE
) STRICT;

-- The group releases of a series follow; no row is the aired order.
CREATE TABLE media_episode_order (
    media_id INTEGER NOT NULL PRIMARY KEY REFERENCES media (id) ON DELETE CASCADE,
    group_id TEXT    NOT NULL
) STRICT;
