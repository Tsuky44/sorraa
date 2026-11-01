-- Cleanup rules (EA-05, ADR 0030): automations that free the room of a
-- download client by removing torrents that are old and idle, and the
-- torrents that seed the same files with them.

CREATE TABLE cleanup_rules (
    id                 INTEGER PRIMARY KEY,
    name               TEXT    NOT NULL UNIQUE COLLATE NOCASE,
    download_client_id INTEGER NOT NULL REFERENCES download_clients (id) ON DELETE CASCADE,
    enabled            INTEGER NOT NULL DEFAULT 1 CHECK (enabled IN (0, 1)),
    -- 1: a run records what it would remove and removes nothing.
    dry_run            INTEGER NOT NULL DEFAULT 1 CHECK (dry_run IN (0, 1)),
    interval_minutes   INTEGER NOT NULL,
    free_below_gb      INTEGER NOT NULL,
    free_target_gb     INTEGER NOT NULL,
    min_age_hours      INTEGER NOT NULL DEFAULT 0,
    min_inactive_hours INTEGER NOT NULL DEFAULT 0,
    cross_seed_tag     TEXT    NOT NULL DEFAULT '',
    -- Separated by commas (a tag has none); empty means all categories.
    categories         TEXT    NOT NULL DEFAULT '',
    keep_tags          TEXT    NOT NULL DEFAULT '',
    -- Unix time of the last run; 0 when it never ran.
    last_run_at        INTEGER NOT NULL DEFAULT 0
) STRICT;

CREATE INDEX cleanup_rules_client ON cleanup_rules (download_client_id);

-- What each run decided, dry or not: the last ones of a rule are kept.
CREATE TABLE cleanup_runs (
    id           INTEGER PRIMARY KEY,
    rule_id      INTEGER NOT NULL REFERENCES cleanup_rules (id) ON DELETE CASCADE,
    ran_at       INTEGER NOT NULL,
    dry_run      INTEGER NOT NULL CHECK (dry_run IN (0, 1)),
    triggered    INTEGER NOT NULL CHECK (triggered IN (0, 1)),
    free_bytes   INTEGER NOT NULL,
    target_bytes INTEGER NOT NULL,
    freed_bytes  INTEGER NOT NULL,
    reached      INTEGER NOT NULL CHECK (reached IN (0, 1)),
    -- The groups of torrents removed, as JSON.
    items        TEXT    NOT NULL DEFAULT '[]',
    error        TEXT    NOT NULL DEFAULT ''
) STRICT;

CREATE INDEX cleanup_runs_rule ON cleanup_runs (rule_id, id);
