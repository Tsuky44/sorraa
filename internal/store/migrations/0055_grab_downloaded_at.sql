-- When the download of a grab was complete, in Unix seconds (ADR 0064); 0 is
-- "not known", as for what was downloaded before it was kept.
ALTER TABLE grabs ADD COLUMN downloaded_at INTEGER NOT NULL DEFAULT 0;
