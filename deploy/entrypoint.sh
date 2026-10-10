#!/bin/sh
set -e
addgroup -g "$PGID" -S app 2>/dev/null || true
adduser -u "$PUID" -G "$(getent group "$PGID" | cut -d: -f1)" -S -D app 2>/dev/null || true
mkdir -p "$SORRAA_DATA_DIR"
chown "$PUID:$PGID" "$SORRAA_DATA_DIR"
exec su-exec "$PUID:$PGID" /usr/local/bin/sorraa
