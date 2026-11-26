-- What a probe read in a file of the library (ADR 0046): its streams and
-- its length, as a JSON document that starts with its version. Empty for a
-- file never probed; nothing filters on it, the languages keep their
-- columns.
ALTER TABLE media_files ADD COLUMN media_info TEXT NOT NULL DEFAULT '';
