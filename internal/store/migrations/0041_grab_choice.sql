-- Why a release was taken is kept with its grab, and the history keeps the
-- detail of what happened (ADR 0039). Both are JSON, empty for the rows
-- written before.

-- The choice of the grab: what started it, the decision of the engine, the
-- terms of the profile, what was held, and the others that came closest.
ALTER TABLE grabs ADD COLUMN choice TEXT NOT NULL DEFAULT '';

-- The detail of an event: the choice of a grab, the file an import
-- replaced, what a failure led to.
ALTER TABLE events ADD COLUMN detail TEXT NOT NULL DEFAULT '';
