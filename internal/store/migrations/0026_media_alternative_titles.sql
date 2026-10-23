-- The other names a title goes by (ADR 0025): releases are often named in
-- the language of the country that makes them, not the one the library is in.
-- A JSON array of strings; the periodic refresh fills it, and every media is
-- due for one now.

ALTER TABLE media ADD COLUMN alternative_titles TEXT NOT NULL DEFAULT '[]';

UPDATE media SET refreshed_at = 0;
