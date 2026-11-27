-- A message that follows its download (ADR 0053): on a service that can
-- change a message it was sent (Discord, Telegram, ntfy), a grab is one
-- message that changes as its download moves, until the grab is over.

CREATE TABLE notification_live (
    notification_id INTEGER NOT NULL REFERENCES notifications (id) ON DELETE CASCADE,
    -- The grab the message follows. No reference: a grab removed with its
    -- media leaves the row, which the next pass removes.
    grab_id    INTEGER NOT NULL,
    -- The event that started the message: the grab, as it was told.
    event_id   INTEGER NOT NULL,
    -- What the service knows the message by: its id, or its sequence id.
    ref        TEXT    NOT NULL,
    -- What the message last showed: its stage and the progress of the
    -- download, from 0 to 1.
    stage      TEXT    NOT NULL,
    progress   REAL    NOT NULL DEFAULT 0,
    -- The files of the grab imported so far, whether one replaced a file
    -- held, and where the last one went.
    files      INTEGER NOT NULL DEFAULT 0,
    upgraded   INTEGER NOT NULL DEFAULT 0 CHECK (upgraded IN (0, 1)),
    file       TEXT    NOT NULL DEFAULT '',
    -- The reason of a failure folded into the message.
    reason     TEXT    NOT NULL DEFAULT '',
    -- When the message was sent and last changed, in Unix seconds.
    since      INTEGER NOT NULL,
    updated_at INTEGER NOT NULL,
    PRIMARY KEY (notification_id, grab_id)
) STRICT;
