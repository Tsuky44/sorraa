-- The import of completed downloads (EF-30, ADR 0016).

-- The journal of file operations (NF-03): written before an operation
-- runs, closed when it ended.
CREATE TABLE file_operations (
    id          INTEGER PRIMARY KEY,
    kind        TEXT    NOT NULL CHECK (kind IN ('link', 'copy', 'move', 'trash')),
    source      TEXT    NOT NULL,
    destination TEXT    NOT NULL,
    state       TEXT    NOT NULL DEFAULT 'planned' CHECK (state IN ('planned', 'done', 'failed')),
    error       TEXT    NOT NULL DEFAULT '',
    planned_at  INTEGER NOT NULL,
    -- 0 until the operation ended.
    ended_at    INTEGER NOT NULL DEFAULT 0
) STRICT;

CREATE INDEX file_operations_state ON file_operations (state, id);

-- What the library holds: one file per unit and version. A file that holds
-- several episodes has one row per episode.
CREATE TABLE media_files (
    id             INTEGER PRIMARY KEY,
    media_id       INTEGER NOT NULL REFERENCES media (id) ON DELETE CASCADE,
    unit_id        INTEGER NOT NULL REFERENCES units (id) ON DELETE CASCADE,
    version_id     INTEGER NOT NULL REFERENCES versions (id) ON DELETE CASCADE,
    root_folder_id INTEGER NOT NULL,
    -- From the root folder, with slashes.
    path           TEXT    NOT NULL,
    size           INTEGER NOT NULL,
    -- What the decision engine judges an upgrade on.
    quality        TEXT    NOT NULL,
    revision       INTEGER NOT NULL DEFAULT 1,
    -- ISO 639-1 codes separated by commas; empty when unknown.
    languages      TEXT    NOT NULL DEFAULT '',
    format_score   INTEGER NOT NULL DEFAULT 0,
    release_name   TEXT    NOT NULL DEFAULT '',
    -- The grab the file came from; 0 for a file that came another way.
    grab_id        INTEGER NOT NULL DEFAULT 0,
    imported_at    INTEGER NOT NULL
) STRICT;

CREATE UNIQUE INDEX media_files_unit_id_version_id ON media_files (unit_id, version_id);
CREATE INDEX media_files_media_id ON media_files (media_id);

-- What a download client calls a folder, and what sorraa sees of it
-- (EF-24).
CREATE TABLE path_mappings (
    id                 INTEGER PRIMARY KEY,
    download_client_id INTEGER NOT NULL REFERENCES download_clients (id) ON DELETE CASCADE,
    remote_path        TEXT    NOT NULL,
    local_path         TEXT    NOT NULL
) STRICT;

CREATE UNIQUE INDEX path_mappings_client_remote ON path_mappings (download_client_id, remote_path);

-- The settings there is one value of: how files are imported, how they are
-- named.
CREATE TABLE settings (
    key   TEXT PRIMARY KEY,
    value TEXT NOT NULL
) STRICT, WITHOUT ROWID;
