-- name: CreateAPIKey :one
INSERT INTO api_keys (user_id, name, key_hash, last4, scope, expires_on)
VALUES (@user_id, @name, @key_hash, @last4, @scope, sqlc.narg(expires_on))
RETURNING *;

-- name: GetAPIKeyUser :one
-- The key of a request and the person it acts for. It returns nothing if the key
-- is revoked or past its last day, or the person is deactivated.
SELECT sqlc.embed(k), sqlc.embed(u)
FROM api_keys k
JOIN users u ON u.id = k.user_id
WHERE k.key_hash = @key_hash
  AND k.revoked_at IS NULL
  AND (k.expires_on IS NULL OR k.expires_on >= @today::date)
  AND u.deactivated_at IS NULL;

-- name: SetAPIKeyUsed :exec
-- Writes only if there is no time yet, or one before the given moment.
UPDATE api_keys SET last_used_at = @used_at::timestamptz
WHERE id = @id AND (last_used_at IS NULL OR last_used_at < @if_before::timestamptz);

-- name: ListAPIKeys :many
SELECT * FROM api_keys
WHERE user_id = @user_id AND revoked_at IS NULL
ORDER BY created_at DESC, id DESC;

-- name: GetAPIKey :one
SELECT * FROM api_keys WHERE id = @id AND user_id = @user_id AND revoked_at IS NULL;

-- name: RevokeAPIKey :one
-- Returns nothing if the key is not the person's, or is already revoked.
UPDATE api_keys SET revoked_at = @revoked_at::timestamptz
WHERE id = @id AND user_id = @user_id AND revoked_at IS NULL
RETURNING name, last4;

-- name: CountActiveAPIKeys :one
-- The keys of a person that work: the conditions are those of GetAPIKeyUser.
SELECT count(*)
FROM api_keys k
JOIN users u ON u.id = k.user_id
WHERE k.user_id = @user_id
  AND k.revoked_at IS NULL
  AND (k.expires_on IS NULL OR k.expires_on >= @today::date)
  AND u.deactivated_at IS NULL;
