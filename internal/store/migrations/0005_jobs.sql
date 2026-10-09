-- The queue of deferred work (ADR 0013, NF-03). A row is work still to do:
-- it is deleted once done, so what is here after a crash runs again.

CREATE TABLE jobs (
    id         INTEGER PRIMARY KEY,
    kind       TEXT    NOT NULL,
    -- What the job works on, in the vocabulary of its kind; empty for a job
    -- there is only one of.
    key        TEXT    NOT NULL DEFAULT '',
    run_at     INTEGER NOT NULL,
    attempts   INTEGER NOT NULL DEFAULT 0,
    last_error TEXT    NOT NULL DEFAULT ''
) STRICT;

-- The same work is queued once.
CREATE UNIQUE INDEX jobs_kind_key ON jobs (kind, key);

CREATE INDEX jobs_run_at ON jobs (run_at, id);
