-- Root folders: the directories the library keeps media under, with at most
-- one default folder per kind of media (EF-04). Each version of a media
-- lives in one root folder (EA-03); none while no folder is declared.

CREATE TABLE root_folders (
    id   INTEGER PRIMARY KEY,
    path TEXT NOT NULL UNIQUE
) STRICT;

CREATE TABLE root_folder_defaults (
    kind           TEXT PRIMARY KEY CHECK (kind IN ('movie', 'series')),
    root_folder_id INTEGER NOT NULL REFERENCES root_folders (id) ON DELETE CASCADE
) STRICT, WITHOUT ROWID;

CREATE INDEX root_folder_defaults_root_folder_id ON root_folder_defaults (root_folder_id);

-- Without ON DELETE: a root folder that holds a version cannot be deleted.
ALTER TABLE versions ADD COLUMN root_folder_id INTEGER REFERENCES root_folders (id);

CREATE INDEX versions_root_folder_id ON versions (root_folder_id);
