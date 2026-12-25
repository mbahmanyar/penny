-- name: CreateLink :one
-- Returns nothing if the slug was ever used.
INSERT INTO links (user_id, slug, destination, title, tags, utm, expires_at, fallback_url, password_hash)
VALUES (@user_id, @slug, @destination, @title, @tags, @utm, sqlc.narg(expires_at), @fallback_url, sqlc.narg(password_hash))
ON CONFLICT (slug) DO NOTHING
RETURNING *;

-- name: GetLinkBySlug :one
-- For visitors. Everything else must check who is asking.
SELECT * FROM links WHERE slug = @slug AND deleted_at IS NULL;

-- name: GetLink :one
-- holder_name is null when the link is not held, or its holder was removed.
SELECT sqlc.embed(l), u.name AS owner_name, h.name AS holder_name
FROM links l
JOIN users u ON u.id = l.user_id
LEFT JOIN users h ON h.id = l.held_by
WHERE l.id = @id AND l.deleted_at IS NULL AND (l.user_id = @actor_id OR @is_admin::boolean);

-- name: LockLink :one
SELECT * FROM links
WHERE id = @id AND deleted_at IS NULL AND (user_id = @actor_id OR @is_admin::boolean)
FOR UPDATE;

-- name: UpdateLink :exec
-- Call LockLink first, which checks who is asking. The same goes for the next two.
UPDATE links SET destination = @destination, title = @title, tags = @tags, utm = @utm,
  expires_at = sqlc.narg(expires_at), fallback_url = @fallback_url
WHERE id = @id;

-- name: SetLinkPassword :exec
-- Null removes the password.
UPDATE links SET password_hash = sqlc.narg(password_hash) WHERE id = @id;

-- name: SetLinkDisabled :exec
-- Switching a link on or off also ends any hold.
UPDATE links SET disabled_at = sqlc.narg(disabled_at), held_at = NULL, held_by = NULL, held_reason = '' WHERE id = @id;

-- name: HoldLink :exec
-- An admin switches off someone else's link. A link that was already off keeps
-- the time it went off.
UPDATE links SET held_at = @held_at::timestamptz, held_by = @held_by, held_reason = @held_reason,
  disabled_at = COALESCE(disabled_at, @held_at::timestamptz)
WHERE id = @id;

-- name: DeleteLink :exec
UPDATE links SET deleted_at = @deleted_at::timestamptz WHERE id = @id;

-- name: ListLinks :many
-- Without an owner, it lists everyone's links. A link that is disabled and
-- expired counts as disabled.
SELECT sqlc.embed(l), u.name AS owner_name
FROM links l
JOIN users u ON u.id = l.user_id
WHERE l.deleted_at IS NULL
  AND (sqlc.narg(owner_id)::bigint IS NULL OR l.user_id = sqlc.narg(owner_id))
  AND (@search::text = '' OR strpos(l.slug, lower(@search)) > 0
       OR strpos(lower(l.title), lower(@search)) > 0 OR strpos(lower(l.destination), lower(@search)) > 0)
  AND (@tag::text = '' OR @tag = ANY (l.tags))
  AND (@status::text = ''
       OR (@status = 'disabled' AND l.disabled_at IS NOT NULL)
       OR (@status = 'expired' AND l.disabled_at IS NULL AND l.expires_at <= @now::timestamptz)
       OR (@status = 'active' AND l.disabled_at IS NULL AND (l.expires_at IS NULL OR l.expires_at > @now::timestamptz)))
ORDER BY
  CASE WHEN @sort::text IN ('title', 'title-desc') THEN l.title = '' END,
  CASE WHEN @sort = 'title' THEN lower(l.title) END,
  CASE WHEN @sort = 'title-desc' THEN lower(l.title) END DESC,
  CASE WHEN @sort = 'oldest' THEN l.created_at END,
  CASE WHEN @sort = 'oldest' THEN l.id END,
  CASE WHEN @sort = 'clicks' THEN l.click_count END DESC,
  CASE WHEN @sort = 'clicks-asc' THEN l.click_count END,
  l.created_at DESC, l.id DESC
LIMIT @page_size::bigint OFFSET @skip::bigint;

-- name: CountLinks :one
-- The conditions are the same as in ListLinks.
SELECT count(*)
FROM links l
WHERE l.deleted_at IS NULL
  AND (sqlc.narg(owner_id)::bigint IS NULL OR l.user_id = sqlc.narg(owner_id))
  AND (@search::text = '' OR strpos(l.slug, lower(@search)) > 0
       OR strpos(lower(l.title), lower(@search)) > 0 OR strpos(lower(l.destination), lower(@search)) > 0)
  AND (@tag::text = '' OR @tag = ANY (l.tags))
  AND (@status::text = ''
       OR (@status = 'disabled' AND l.disabled_at IS NOT NULL)
       OR (@status = 'expired' AND l.disabled_at IS NULL AND l.expires_at <= @now::timestamptz)
       OR (@status = 'active' AND l.disabled_at IS NULL AND (l.expires_at IS NULL OR l.expires_at > @now::timestamptz)));

-- name: ListLinksAfter :many
-- The newest links after a given one, or from the start. The conditions are the
-- same as in ListLinks.
SELECT sqlc.embed(l), u.name AS owner_name
FROM links l
JOIN users u ON u.id = l.user_id
WHERE l.deleted_at IS NULL
  AND (sqlc.narg(owner_id)::bigint IS NULL OR l.user_id = sqlc.narg(owner_id))
  AND (@search::text = '' OR strpos(l.slug, lower(@search)) > 0
       OR strpos(lower(l.title), lower(@search)) > 0 OR strpos(lower(l.destination), lower(@search)) > 0)
  AND (@tag::text = '' OR @tag = ANY (l.tags))
  AND (@status::text = ''
       OR (@status = 'disabled' AND l.disabled_at IS NOT NULL)
       OR (@status = 'expired' AND l.disabled_at IS NULL AND l.expires_at <= @now::timestamptz)
       OR (@status = 'active' AND l.disabled_at IS NULL AND (l.expires_at IS NULL OR l.expires_at > @now::timestamptz)))
  AND (sqlc.narg(after_time)::timestamptz IS NULL
       OR (l.created_at, l.id) < (sqlc.narg(after_time)::timestamptz, @after_id::bigint))
ORDER BY l.created_at DESC, l.id DESC
LIMIT @page_size::bigint;

-- name: ListTags :many
SELECT DISTINCT unnest(tags)::text AS tag
FROM links
WHERE deleted_at IS NULL AND (sqlc.narg(owner_id)::bigint IS NULL OR user_id = sqlc.narg(owner_id))
ORDER BY tag;

-- name: LockLinksOfUser :exec
-- Every link that removing this user changes: their own, and those they held,
-- because DeleteUser empties held_by. The order is that of LockLinks.
SELECT id FROM links WHERE user_id = @user_id::bigint OR held_by = @user_id::bigint
ORDER BY id FOR NO KEY UPDATE;

-- name: MoveLinks :exec
-- Deleted links move as well, because their rows keep the slugs taken.
UPDATE links SET user_id = @to_id WHERE user_id = @from_id;
