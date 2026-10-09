-- The language a title was made in, as an ISO 639-1 code (EF-11): a release
-- that states no language is taken to be in it. Empty until the next
-- refresh of the metadata fills it.

ALTER TABLE media ADD COLUMN original_language TEXT NOT NULL DEFAULT '';
