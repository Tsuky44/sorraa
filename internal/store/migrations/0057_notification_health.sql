-- The messages that told a health problem (ADR 0071), on a service that can
-- change a message it was sent: the return to health changes them. A row is
-- removed once its message said it.

CREATE TABLE notification_health (
    notification_id INTEGER NOT NULL REFERENCES notifications (id) ON DELETE CASCADE,
    -- The event the message told: a health_degraded of the history.
    event_id INTEGER NOT NULL,
    -- What the service knows the message by: its id, or its sequence id.
    ref      TEXT    NOT NULL,
    PRIMARY KEY (notification_id, event_id)
) STRICT;
