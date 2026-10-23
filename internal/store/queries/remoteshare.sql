-- name: InsertRemoteShare :one
INSERT INTO remote_shares (name, protocol, host, port, username, password, share, host_key)
VALUES (?, ?, ?, ?, ?, ?, ?, ?)
RETURNING id;

-- name: UpdateRemoteShare :execrows
UPDATE remote_shares
SET name = ?, protocol = ?, host = ?, port = ?, username = ?, password = ?, share = ?, host_key = ?
WHERE id = ?;

-- name: UpdateRemoteShareHostKey :execrows
UPDATE remote_shares
SET host_key = ?
WHERE id = ?;

-- name: GetRemoteShare :one
SELECT *
FROM remote_shares
WHERE id = ?;

-- name: ListRemoteShares :many
SELECT *
FROM remote_shares
ORDER BY name, id
LIMIT sqlc.arg(page_size);

-- name: DeleteRemoteShare :execrows
DELETE FROM remote_shares
WHERE id = ?;
