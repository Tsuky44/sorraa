-- Three messages per grab (ADR 0062): the grab, its import, then that it is
-- available. A row follows the one of them that changes now; the messages
-- followed before are those of a grab.

ALTER TABLE notification_live ADD COLUMN phase TEXT NOT NULL DEFAULT 'grab' CHECK (phase IN ('grab', 'import', 'available'));
-- The event of a request served meanwhile, said in the message that tells
-- the grab is available; 0 for none.
ALTER TABLE notification_live ADD COLUMN request_event_id INTEGER NOT NULL DEFAULT 0;
