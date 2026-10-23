-- Remote shares (ADR 0019): places on another machine a download is read
-- from, connected to only while an import needs them.
CREATE TABLE remote_shares (
    id        INTEGER PRIMARY KEY,
    name      TEXT    NOT NULL UNIQUE,
    protocol  TEXT    NOT NULL,
    host      TEXT    NOT NULL,
    port      INTEGER NOT NULL,
    username  TEXT    NOT NULL DEFAULT '',
    -- Sealed (ADR 0014).
    password  TEXT    NOT NULL DEFAULT '',
    -- The name of the share on the host: SMB only.
    share     TEXT    NOT NULL DEFAULT '',
    -- The SSH host key fingerprint seen on the first connection.
    host_key  TEXT    NOT NULL DEFAULT ''
) STRICT;

-- A path mapping whose local folder is on a remote share; NULL for a folder
-- of the disk sorraa runs on. A share a mapping points to cannot be removed.
ALTER TABLE path_mappings ADD COLUMN remote_share_id INTEGER REFERENCES remote_shares (id);

CREATE INDEX path_mappings_remote_share ON path_mappings (remote_share_id);
