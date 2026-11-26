-- Whether a series goes on (ADR 0048), as the metadata source tells:
-- continuing, ended or canceled; empty for a film and while the source has
-- not said. A series already in the library gets it at its next refresh.
ALTER TABLE media ADD COLUMN series_status TEXT NOT NULL DEFAULT '';
