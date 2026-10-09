-- The audio languages a quality profile wants (EF-11, EF-12): ISO 639-1
-- codes separated by commas, in order; empty when it wants none.

ALTER TABLE quality_profiles ADD COLUMN languages TEXT NOT NULL DEFAULT '';
