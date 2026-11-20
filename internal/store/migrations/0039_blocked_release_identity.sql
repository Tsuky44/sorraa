-- What identifies a blocked release whatever its name (EF-15, ADR 0035): the
-- info hash of a torrent, in lower case, and the identifier the indexer gave
-- it. Both stay empty for the releases blocked before they were kept, which
-- are matched by their name.
ALTER TABLE blocked_releases ADD COLUMN info_hash TEXT NOT NULL DEFAULT '';
ALTER TABLE blocked_releases ADD COLUMN guid TEXT NOT NULL DEFAULT '';
