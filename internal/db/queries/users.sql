-- name: LockAdminChanges :exec
-- Held until the end of the transaction.
SELECT pg_advisory_xact_lock(@key);

-- name: AdminExists :one
SELECT EXISTS (SELECT 1 FROM users WHERE role = 'admin');

-- name: CreateUser :one
INSERT INTO users (email, name, role, password_hash)
VALUES (@email, @name, @role, sqlc.narg(password_hash))
RETURNING *;

-- name: GetUser :one
SELECT * FROM users WHERE id = @id;

-- name: GetUserByEmail :one
SELECT * FROM users WHERE email = @email;

-- name: GetUserForUpdate :one
SELECT * FROM users WHERE id = @id FOR UPDATE;

-- name: ListUsers :many
SELECT * FROM users ORDER BY lower(name), id;

-- name: CountActiveAdmins :one
SELECT count(*) FROM users
WHERE role = 'admin' AND deactivated_at IS NULL AND password_hash IS NOT NULL;

-- name: UpdateUser :one
UPDATE users SET name = @name, email = @email, role = @role WHERE id = @id RETURNING *;

-- name: SetPassword :one
UPDATE users SET password_hash = @password_hash::text WHERE id = @id RETURNING *;

-- name: SetDeactivated :exec
UPDATE users SET deactivated_at = sqlc.narg(deactivated_at) WHERE id = @id;

-- name: DeleteUser :exec
DELETE FROM users WHERE id = @id;
