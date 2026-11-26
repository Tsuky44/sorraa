-- name: ListActivityFilters :many
-- tab '' lists the saved filters of every tab.
SELECT id, tab, name, criteria
FROM activity_filters
WHERE CAST(sqlc.arg(tab) AS TEXT) = '' OR tab = CAST(sqlc.arg(tab) AS TEXT)
ORDER BY tab, name COLLATE NOCASE, id
LIMIT sqlc.arg(page_size);

-- name: InsertActivityFilter :one
INSERT INTO activity_filters (tab, name, criteria)
VALUES (?, ?, ?)
RETURNING id;

-- name: UpdateActivityFilter :execrows
UPDATE activity_filters
SET tab = ?, name = ?, criteria = ?
WHERE id = ?;

-- name: DeleteActivityFilter :execrows
DELETE FROM activity_filters
WHERE id = ?;
