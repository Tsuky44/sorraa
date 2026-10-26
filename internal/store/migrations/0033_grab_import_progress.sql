-- How far the import of a grab has come: the files placed in the library
-- and the ones left to place. Kept once the import ended, to say how far
-- a failed one got.

ALTER TABLE grabs ADD COLUMN import_files INTEGER NOT NULL DEFAULT 0;
ALTER TABLE grabs ADD COLUMN import_files_done INTEGER NOT NULL DEFAULT 0;
ALTER TABLE grabs ADD COLUMN import_bytes INTEGER NOT NULL DEFAULT 0;
ALTER TABLE grabs ADD COLUMN import_bytes_done INTEGER NOT NULL DEFAULT 0;
-- The file being placed now, from its root folder; empty between files.
ALTER TABLE grabs ADD COLUMN import_current TEXT NOT NULL DEFAULT '';
