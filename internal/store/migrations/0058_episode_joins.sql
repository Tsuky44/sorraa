-- The seasons of a series whose releases number one episode for several of
-- the order it follows (ADR 0080). per is how many; 1 keeps the numbering
-- as it is, by the user's choice, and stops the season from being joined by
-- evidence. season_number is the season in that order.

CREATE TABLE media_episode_joins (
    media_id      INTEGER NOT NULL REFERENCES media (id) ON DELETE CASCADE,
    season_number INTEGER NOT NULL,
    per           INTEGER NOT NULL CHECK (per BETWEEN 1 AND 4),
    PRIMARY KEY (media_id, season_number)
) STRICT;
