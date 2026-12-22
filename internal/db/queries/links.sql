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
SELECT sqlc.embed(l), u.name AS owner_name
FROM links l
JOIN users u ON u.id = l.user_id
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
UPDATE links SET disabled_at = sqlc.narg(disabled_at) WHERE id = @id;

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

-- name: ListTags :many
SELECT DISTINCT unnest(tags)::text AS tag
FROM links
WHERE deleted_at IS NULL AND (sqlc.narg(owner_id)::bigint IS NULL OR user_id = sqlc.narg(owner_id))
ORDER BY tag;

-- name: MoveLinks :exec
-- Deleted links move as well, because their rows keep the slugs taken.
UPDATE links SET user_id = @to_id WHERE user_id = @from_id;
