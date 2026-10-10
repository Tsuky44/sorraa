#!/bin/sh
set -e
addgroup -g "$PGID" -S app 2>/dev/null || true
adduser -u "$PUID" -G "$(getent group "$PGID" | cut -d: -f1)" -S -D app 2>/dev/null || true
mkdir -p "$SORRAA_DATA_DIR"
# Best effort: some mounts (NFS, SMB, FUSE) refuse chown. The folder only has to
# be writable by PUID:PGID, which the check below reports when it is not.
chown "$PUID:$PGID" "$SORRAA_DATA_DIR" 2>/dev/null || true
if ! su-exec "$PUID:$PGID" test -w "$SORRAA_DATA_DIR"; then
	echo "$SORRAA_DATA_DIR is not writable by PUID=$PUID PGID=$PGID: set PUID and PGID to the owner of the mounted folder (Unraid: 99 and 100)" >&2
	exit 1
fi
exec su-exec "$PUID:$PGID" /usr/local/bin/sorraa
