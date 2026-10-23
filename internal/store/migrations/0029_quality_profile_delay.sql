-- How many hours a quality profile waits, from the oldest release accepted
-- for a unit, for a wanted language or a better quality (EF-11).

ALTER TABLE quality_profiles ADD COLUMN delay_hours INTEGER NOT NULL DEFAULT 0 CHECK (delay_hours BETWEEN 0 AND 720);
