-- A download that brings nothing better than what the library holds is over,
-- not failed (ADR 0084): those kept as failed imports leave the queue.
UPDATE grabs
SET status = 'unneeded'
WHERE status = 'import_failed'
  AND import_failure = 'not_an_upgrade';
