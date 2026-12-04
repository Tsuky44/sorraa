-- When the user of a stuck grab asked for another release, in Unix seconds
-- (ADR 0066); 0 is "never". It lifts the limit of stuck grabs off its unit.
ALTER TABLE grabs ADD COLUMN relaunched_at INTEGER NOT NULL DEFAULT 0;
