-- The two moments of a grab that were not kept (ADR 0086), in Unix seconds;
-- 0 is "not known".
--
-- requested_at: when what it brings was asked for, by a request nothing had
-- served yet when it was taken; 0 as well when nobody asked, or when it
-- improves a file held.
-- import_started_at: when the import of its download began to place files.
ALTER TABLE grabs ADD COLUMN requested_at INTEGER NOT NULL DEFAULT 0;
ALTER TABLE grabs ADD COLUMN import_started_at INTEGER NOT NULL DEFAULT 0;

-- The history tells the start of an import since ADR 0062.
UPDATE grabs
SET import_started_at = COALESCE((
    SELECT MAX(events.at)
    FROM events
    WHERE events.media_id = grabs.media_id
      AND events.kind = 'import_started'
      AND CASE WHEN json_valid(events.detail) THEN json_extract(events.detail, '$.grab') END = grabs.id
), 0);

-- The requests made before each grab, for the season of its unit, once it had
-- come out, that no event says served by then: as core.AskedAt reads them,
-- the seasons being those of the aired order.
UPDATE grabs
SET requested_at = COALESCE((
    SELECT MIN(requests.created_at)
    FROM requests
    LEFT JOIN units ON units.id = grabs.unit_id
    WHERE requests.media_id = grabs.media_id
      AND requests.created_at <= grabs.grabbed_at
      AND (units.id IS NULL
           OR units.kind = 'movie'
           OR EXISTS (SELECT 1
                      FROM request_seasons
                      WHERE request_seasons.request_id = requests.id
                        AND request_seasons.season_number = units.season_number))
      AND (units.id IS NULL
           OR units.kind = 'movie'
           OR COALESCE((SELECT MIN(episodes.release_date)
                        FROM units AS episodes
                        WHERE episodes.media_id = units.media_id
                          AND episodes.kind = 'episode'
                          AND episodes.season_number = units.season_number
                          AND episodes.release_date <> ''
                          AND (units.kind = 'season' OR episodes.id = units.id)), '')
              <= strftime('%Y-%m-%d', requests.created_at, 'unixepoch'))
      AND NOT EXISTS (SELECT 1
                      FROM events
                      WHERE events.media_id = requests.media_id
                        AND events.request_id = requests.id
                        AND events.kind = 'request_changed'
                        AND events.message = 'request ' || requests.id || ' is now available'
                        AND events.at <= grabs.grabbed_at)
), 0)
WHERE CASE WHEN json_valid(choice) THEN json_extract(choice, '$.held') END IS NULL;
