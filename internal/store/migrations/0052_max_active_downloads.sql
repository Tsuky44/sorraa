-- At most so many automatic downloads under way per client (ADR 0055); 0
-- for no limit.
ALTER TABLE download_clients ADD COLUMN max_active_downloads INTEGER NOT NULL DEFAULT 50 CHECK (max_active_downloads >= 0);
