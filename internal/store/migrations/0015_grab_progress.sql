-- What the download client says of a grab (EF-23): followed while the
-- download is under way, kept once it ended.

ALTER TABLE grabs ADD COLUMN progress REAL NOT NULL DEFAULT 0;
ALTER TABLE grabs ADD COLUMN left_bytes INTEGER NOT NULL DEFAULT 0;
ALTER TABLE grabs ADD COLUMN speed INTEGER NOT NULL DEFAULT 0;
-- 0 when the client gives no estimate.
ALTER TABLE grabs ADD COLUMN eta_seconds INTEGER NOT NULL DEFAULT 0;
-- Where the client put the download, as the client sees it.
ALTER TABLE grabs ADD COLUMN download_path TEXT NOT NULL DEFAULT '';
-- Why the grab failed or went missing.
ALTER TABLE grabs ADD COLUMN message TEXT NOT NULL DEFAULT '';
-- When the client was last heard about this grab; 0 is "never".
ALTER TABLE grabs ADD COLUMN updated_at INTEGER NOT NULL DEFAULT 0;

-- The grabs still followed are found by their status.
CREATE INDEX grabs_status ON grabs (status, id);
