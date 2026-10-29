-- External identifiers and request watching (API-04, ADR 0029): a companion
-- that knows a title by its TVDB or IMDb number finds it in the library, and
-- is told when a request changes without a download.

-- The numbers of the title at TVDB (series) and IMDb. 0 and '' while unknown:
-- the source does not always have them.
ALTER TABLE media ADD COLUMN tvdb_id INTEGER NOT NULL DEFAULT 0;
ALTER TABLE media ADD COLUMN imdb_id TEXT    NOT NULL DEFAULT '';

CREATE INDEX media_tvdb_id ON media (tvdb_id) WHERE tvdb_id <> 0;
CREATE INDEX media_imdb_id ON media (imdb_id) WHERE imdb_id <> '';

-- Every media is read again from the source at the next pass of the refresh,
-- which brings in the numbers the media added before this migration lack.
UPDATE media SET refreshed_at = 0;

-- How far the request was served when its companion was last told, as a
-- digest of its state and the states of its seasons. Empty: not seen yet.
ALTER TABLE requests ADD COLUMN state_digest TEXT NOT NULL DEFAULT '';

-- The request a history event is about, for the events that are about one.
-- Not a foreign key: the event outlives a request that is withdrawn.
ALTER TABLE events ADD COLUMN request_id INTEGER;
