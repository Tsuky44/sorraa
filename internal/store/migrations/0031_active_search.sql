-- Active search by unit (EF-10): when a film or an episode was last looked
-- for, how many times, and when it may be looked for again. A unit that is
-- never found is asked about less and less often.

CREATE TABLE unit_searches (
    unit_id  INTEGER PRIMARY KEY REFERENCES units (id) ON DELETE CASCADE,
    attempts INTEGER NOT NULL CHECK (attempts >= 0),
    last_at  INTEGER NOT NULL,
    next_at  INTEGER NOT NULL
) STRICT;

-- Where the feed of each indexer was read up to: the publication date of
-- the most recent release seen. A feed whose oldest release is more recent
-- has dropped releases in between (EF-10).
CREATE TABLE feed_cursors (
    indexer_id INTEGER PRIMARY KEY REFERENCES indexers (id) ON DELETE CASCADE,
    newest_at  INTEGER NOT NULL
) STRICT;
