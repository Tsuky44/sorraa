-- The summaries of the library (ADR 0040): grouped reads of every media,
-- from which the application filters and sorts the listing.

-- name: GetLibraryRevision :one
-- The number the triggers of migrations 0044 and 0048 move with every
-- change of what the summaries are read from (ADR 0044, ADR 0049).
SELECT revision FROM library_revision WHERE id = 1;

-- name: ListLibraryChanges :many
-- The media changed since a revision of the library (ADR 0049); media 0
-- stands for every media, after a change of the quality profiles.
SELECT media_id FROM library_changes WHERE revision > sqlc.arg(since) ORDER BY media_id;

-- The summary reads below take since: -1 reads every media, a revision
-- only the media changed since it (ADR 0049).

-- name: ListMediaSummaryRows :many
SELECT id, kind, title, original_title, year, original_language, runtime_minutes, monitored, added_at,
       tmdb_id, tvdb_id, imdb_id, overview, poster_path, series_status
FROM media
WHERE (CAST(sqlc.arg(since) AS INTEGER) < 0
       OR id IN (SELECT media_id FROM library_changes WHERE revision > CAST(sqlc.arg(since) AS INTEGER)))
ORDER BY id;

-- name: ListVersionSummaryRows :many
SELECT id, media_id, name, root_folder_id, quality_profile_id
FROM versions
WHERE (CAST(sqlc.arg(since) AS INTEGER) < 0
       OR media_id IN (SELECT media_id FROM library_changes WHERE revision > CAST(sqlc.arg(since) AS INTEGER)))
ORDER BY media_id, id;

-- name: ListUnitSummaryRows :many
-- Per media: its seasons, and its films and episodes counted against a
-- day (out, out and held, next and last release), specials aside.
SELECT units.media_id,
       CAST(SUM(units.kind = 'season' AND units.season_number <> 0) AS INTEGER) AS seasons,
       CAST(SUM(units.kind <> 'season') AS INTEGER) AS units,
       CAST(SUM(units.kind <> 'season' AND units.release_date <> '' AND units.release_date <= sqlc.arg(today)) AS INTEGER) AS released,
       CAST(SUM(units.kind <> 'season' AND units.release_date <> '' AND units.release_date <= sqlc.arg(today)
                AND EXISTS (SELECT 1 FROM media_files WHERE media_files.unit_id = units.id)) AS INTEGER) AS held,
       CAST(COALESCE(MIN(CASE WHEN units.kind <> 'season' AND units.release_date > sqlc.arg(today)
                              THEN units.release_date END), '') AS TEXT) AS next_release,
       CAST(COALESCE(MAX(CASE WHEN units.kind <> 'season' AND units.release_date <> '' AND units.release_date <= sqlc.arg(today)
                              THEN units.release_date END), '') AS TEXT) AS last_release
FROM units
WHERE NOT (units.kind = 'episode' AND units.season_number = 0)
  AND (CAST(sqlc.arg(since) AS INTEGER) < 0
       OR units.media_id IN (SELECT media_id FROM library_changes WHERE revision > CAST(sqlc.arg(since) AS INTEGER)))
GROUP BY units.media_id
ORDER BY units.media_id;

-- name: ListFileSummaryRows :many
-- Per media, version and quality: the units held, specials included, and
-- the distinct files holding them (one row per episode of a file that holds
-- several shares its path and its size).
SELECT media_id, version_id, quality,
       CAST(SUM(held_units) AS INTEGER) AS units,
       CAST(COUNT(*) AS INTEGER) AS files,
       CAST(SUM(file_size) AS INTEGER) AS size
FROM (SELECT media_id, version_id, quality, path, COUNT(*) AS held_units, MAX(size) AS file_size
      FROM media_files
      WHERE (CAST(sqlc.arg(since) AS INTEGER) < 0
       OR media_id IN (SELECT media_id FROM library_changes WHERE revision > CAST(sqlc.arg(since) AS INTEGER)))
      GROUP BY media_id, version_id, path, quality) AS distinct_files
GROUP BY media_id, version_id, quality
ORDER BY media_id, version_id, quality;

-- name: ListFileLanguageRows :many
-- The audio languages of the files of each media, as stored (codes
-- separated by commas).
SELECT DISTINCT media_id, languages
FROM media_files
WHERE languages <> ''
  AND (CAST(sqlc.arg(since) AS INTEGER) < 0
       OR media_id IN (SELECT media_id FROM library_changes WHERE revision > CAST(sqlc.arg(since) AS INTEGER)))
ORDER BY media_id;

-- name: ListLibraryFilters :many
SELECT id, name, criteria
FROM library_filters
ORDER BY name COLLATE NOCASE, id
LIMIT sqlc.arg(page_size);

-- name: GetLibraryFilter :one
SELECT id, name, criteria
FROM library_filters
WHERE id = ?;

-- name: InsertLibraryFilter :one
INSERT INTO library_filters (name, criteria)
VALUES (?, ?)
RETURNING id;

-- name: UpdateLibraryFilter :execrows
UPDATE library_filters
SET name = ?, criteria = ?
WHERE id = ?;

-- name: DeleteLibraryFilter :execrows
DELETE FROM library_filters
WHERE id = ?;
