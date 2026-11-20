-- What a release saying MULTi holds, per indexer (ADR 0032): ISO 639-1 codes
-- separated by commas; empty when MULTi guarantees no language.
ALTER TABLE indexers ADD COLUMN multi_languages TEXT NOT NULL DEFAULT '';

-- Until now MULTi held every language a profile wants. The indexers that
-- exist, and the files whose only language is a MULTi never probed, keep
-- that meaning: nothing an installation does changes on upgrade.
CREATE TEMP TABLE wanted_languages AS
SELECT DISTINCT trim(value) AS code
FROM quality_profiles, json_each('["' || replace(languages, ',', '","') || '"]')
WHERE languages <> '' AND trim(value) <> '';

UPDATE indexers
SET multi_languages = (SELECT group_concat(code, ',') FROM (SELECT code FROM wanted_languages ORDER BY code))
WHERE EXISTS (SELECT 1 FROM wanted_languages);

UPDATE media_files
SET languages = (SELECT group_concat(code, ',') FROM (SELECT code FROM wanted_languages ORDER BY code)) || ',multi'
WHERE languages = 'multi' AND tracks_probed = 0 AND EXISTS (SELECT 1 FROM wanted_languages);

DROP TABLE wanted_languages;
