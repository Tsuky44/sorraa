-- Where each grab stands in the activity (ADR 0054).

-- Since when the grab is in its status, in Unix seconds; 0 is "not known".
-- A grab ended is taken to have ended when it was last heard of, and one
-- just sent to be sent since it was taken; the others learn it at their
-- next change of status.
ALTER TABLE grabs ADD COLUMN status_since INTEGER NOT NULL DEFAULT 0;
UPDATE grabs
SET status_since = CASE
    WHEN status = 'sent' THEN grabbed_at
    WHEN status IN ('completed', 'failed', 'missing', 'imported', 'import_failed') THEN updated_at
    ELSE 0
END;

-- What the client last said of what it does ('' for nothing worth saying:
-- metadata, checking, allocating, moving), of the sources (-1 for what it
-- does not count) and of when data last moved (0 for never).
ALTER TABLE grabs ADD COLUMN client_detail TEXT NOT NULL DEFAULT '';
ALTER TABLE grabs ADD COLUMN seeds INTEGER NOT NULL DEFAULT -1;
ALTER TABLE grabs ADD COLUMN swarm_seeds INTEGER NOT NULL DEFAULT -1;
ALTER TABLE grabs ADD COLUMN peers INTEGER NOT NULL DEFAULT -1;
ALTER TABLE grabs ADD COLUMN availability REAL NOT NULL DEFAULT -1;
ALTER TABLE grabs ADD COLUMN last_activity_at INTEGER NOT NULL DEFAULT 0;

-- Why the last import failed, as a stable code; '' when it did not.
ALTER TABLE grabs ADD COLUMN import_failure TEXT NOT NULL DEFAULT '';
