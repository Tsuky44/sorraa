-- When the metadata of a media were last read from the source (EF-07). A
-- media added before this migration counts as refreshed when it was added.

ALTER TABLE media ADD COLUMN refreshed_at INTEGER NOT NULL DEFAULT 0;

UPDATE media SET refreshed_at = added_at;

-- Picks the media that have waited longest for a refresh.
CREATE INDEX media_refreshed_at ON media (refreshed_at, id);
