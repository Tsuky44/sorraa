-- name: CountAccounts :one
SELECT count(*)
FROM accounts;

-- name: InsertAccount :one
INSERT INTO accounts (username, password_hash, created_at)
VALUES (?, ?, ?)
RETURNING id;

-- name: GetAccountByUsername :one
SELECT id, username, password_hash, created_at
FROM accounts
WHERE username = ?;

-- name: InsertSession :exec
INSERT INTO sessions (account_id, token_hash, created_at, expires_at)
VALUES (?, ?, ?, ?);

-- name: CountLiveSessionsByHash :one
SELECT count(*)
FROM sessions
WHERE token_hash = ? AND expires_at > ?;

-- name: DeleteSessionByHash :exec
DELETE FROM sessions
WHERE token_hash = ?;

-- name: DeleteExpiredSessions :exec
DELETE FROM sessions
WHERE expires_at <= ?;
