-- The quality profile a version of a media uses instead of the default one
-- of its kind (EA-01, EA-03). NULL: the version follows the default.

-- Without ON DELETE: a profile that a version uses cannot be deleted.
ALTER TABLE versions ADD COLUMN quality_profile_id INTEGER REFERENCES quality_profiles (id);

CREATE INDEX versions_quality_profile_id ON versions (quality_profile_id);
