-- name: CreatePasswordToken :exec
INSERT INTO password_tokens (token_hash, user_id, expires_at)
VALUES (@token_hash, @user_id, @expires_at);

-- name: GetPasswordTokenUser :one
SELECT u.*
FROM password_tokens t
JOIN users u ON u.id = t.user_id
WHERE t.token_hash = @token_hash
  AND t.used_at IS NULL
  AND t.expires_at > @now
  AND u.deactivated_at IS NULL;

-- name: UsePasswordToken :execrows
UPDATE password_tokens SET used_at = @now::timestamptz
WHERE token_hash = @token_hash AND used_at IS NULL AND expires_at > @now::timestamptz;

-- name: DeletePasswordTokens :exec
DELETE FROM password_tokens WHERE user_id = @user_id;

-- name: DeleteAllPasswordTokens :exec
DELETE FROM password_tokens;
