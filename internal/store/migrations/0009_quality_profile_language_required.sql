-- Whether a quality profile waits for a wanted language instead of taking a
-- release in another one meanwhile (EF-11).

ALTER TABLE quality_profiles ADD COLUMN language_required INTEGER NOT NULL DEFAULT 0 CHECK (language_required IN (0, 1));
