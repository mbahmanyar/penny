-- name: LockAdminChanges :exec
-- Held until the end of the transaction.
SELECT pg_advisory_xact_lock(@key);

-- name: AdminExists :one
SELECT EXISTS (SELECT 1 FROM users WHERE role = 'admin');

-- name: CreateUser :one
INSERT INTO users (email, name, role, password_hash)
VALUES (@email, @name, @role, sqlc.narg(password_hash))
RETURNING *;
