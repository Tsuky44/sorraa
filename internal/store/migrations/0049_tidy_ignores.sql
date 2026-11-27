-- The findings of the tidy scan the user set aside (ADR 0052): a scan leaves
-- out what is at the path of one, in its root folder, file or folder alike.
--
-- category, media_title and kept_path are what the finding was when it was
-- ignored, for the list; ignored_at is in Unix seconds. Removing a root
-- folder removes its ignored findings.

CREATE TABLE tidy_ignores (
    id             INTEGER PRIMARY KEY,
    root_folder_id INTEGER NOT NULL REFERENCES root_folders (id) ON DELETE CASCADE,
    path           TEXT    NOT NULL CHECK (path <> ''),
    is_dir         INTEGER NOT NULL CHECK (is_dir IN (0, 1)),
    category       TEXT    NOT NULL,
    media_title    TEXT    NOT NULL DEFAULT '',
    kept_path      TEXT    NOT NULL DEFAULT '',
    ignored_at     INTEGER NOT NULL,
    UNIQUE (root_folder_id, path, is_dir)
) STRICT;
