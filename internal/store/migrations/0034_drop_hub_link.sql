-- The link to OnyxHub is gone (ADR 0028): its address, its key, how far the
-- history had been taken and the last refusal were kept as settings.

DELETE FROM settings WHERE key IN ('hub.url', 'hub.key', 'hub.cursor', 'hub.error');
