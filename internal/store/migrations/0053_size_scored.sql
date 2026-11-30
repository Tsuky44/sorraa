-- The format score kept with a file counts its size (ADR 0059). A file
-- recorded before does not: it is marked as such, and given once what its
-- size is worth.
ALTER TABLE media_files ADD COLUMN size_scored INTEGER NOT NULL DEFAULT 0 CHECK (size_scored IN (0, 1));

-- The files left to complete, of which there are none once the pass ran.
CREATE INDEX media_files_size_not_scored ON media_files (id) WHERE size_scored = 0;
