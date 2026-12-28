-- name: CreateSession :execrows
-- The row lock makes this wait for a password change or deactivation that is in
-- progress, and then see its result.
INSERT INTO sessions (token_hash, user_id, expires_at)
SELECT @token_hash, u.id, @expires_at
FROM users u
WHERE u.id = @user_id
  AND u.deactivated_at IS NULL
  AND u.password_hash = @password_hash::text
FOR SHARE;

-- name: GetSessionUser :one
SELECT u.*
FROM sessions s
JOIN users u ON u.id = s.user_id
WHERE s.token_hash = @token_hash
  AND s.expires_at > @now
  AND u.deactivated_at IS NULL;

-- name: DeleteSession :exec
DELETE FROM sessions WHERE token_hash = @token_hash;

-- name: DeleteExpiredSessions :exec
-- Skips what another transaction has locked, so that it never waits.
DELETE FROM sessions WHERE token_hash IN (
    SELECT s.token_hash FROM sessions s WHERE s.expires_at <= @now FOR UPDATE SKIP LOCKED
);

-- name: DeleteUserSessions :exec
DELETE FROM sessions WHERE user_id = @user_id;

-- name: DeleteOtherSessions :exec
DELETE FROM sessions WHERE user_id = @user_id AND token_hash <> @keep;
