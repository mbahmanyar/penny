-- name: LockLinks :exec
-- Held until the end of the transaction. Whoever changes many links locks them
-- first, in the order of their IDs, so that two of them cannot block each other
-- for good.
SELECT id FROM links WHERE id = ANY (@ids::bigint[]) ORDER BY id FOR NO KEY UPDATE;

-- name: AddClicks :exec
-- Call LockLinks first, in the same transaction. Each array holds one value per
-- click. A click that is already stored is skipped, and click_count grows only
-- by the clicks that were really added, so a batch can safely be written again.
WITH added AS (
  INSERT INTO clicks (id, link_id, ts, country, device, os, browser, referrer_domain, is_qr, is_bot, visitor_hash)
  SELECT unnest(@ids::uuid[]), unnest(@link_ids::bigint[]), unnest(@times::timestamptz[]), unnest(@countries::text[]),
    unnest(@devices::text[]), unnest(@systems::text[]), unnest(@browsers::text[]), unnest(@referrer_domains::text[]),
    unnest(@are_qr::boolean[]), unnest(@are_bots::boolean[]), unnest(@visitor_hashes::bytea[])
  ON CONFLICT (id) DO NOTHING
  RETURNING link_id, is_bot
)
UPDATE links l SET click_count = l.click_count + n.clicks
FROM (SELECT link_id, count(*) AS clicks FROM added WHERE NOT is_bot GROUP BY link_id) n
WHERE l.id = n.link_id;

-- name: CountClicks :one
-- The clicks of one link, or of all links with an owner and a tag, and how many
-- by bots are left out. Deleted links never count. Whoever calls this and the
-- next three has checked who is asking. All four cover the same clicks if they
-- run in one transaction that sees one moment.
SELECT count(*) FILTER (WHERE NOT c.is_bot) AS clicks,
  count(*) FILTER (WHERE NOT c.is_bot AND c.is_qr) AS qr_clicks,
  count(*) FILTER (WHERE c.is_bot) AS bots
FROM clicks c
JOIN links l ON l.id = c.link_id
WHERE l.deleted_at IS NULL
  AND (sqlc.narg(link_id)::bigint IS NULL OR l.id = sqlc.narg(link_id))
  AND (sqlc.narg(owner_id)::bigint IS NULL OR l.user_id = sqlc.narg(owner_id))
  AND (@tag::text = '' OR @tag = ANY (l.tags))
  AND c.ts >= @starts_at AND c.ts < @ends_at;

-- name: CountVisitors :one
-- A visitor has another hash on each day, so this adds up the days.
SELECT count(DISTINCT c.visitor_hash)
FROM clicks c
JOIN links l ON l.id = c.link_id
WHERE l.deleted_at IS NULL
  AND (sqlc.narg(link_id)::bigint IS NULL OR l.id = sqlc.narg(link_id))
  AND (sqlc.narg(owner_id)::bigint IS NULL OR l.user_id = sqlc.narg(owner_id))
  AND (@tag::text = '' OR @tag = ANY (l.tags))
  AND c.ts >= @starts_at AND c.ts < @ends_at
  AND NOT c.is_bot;

-- name: CountClicksOverTime :many
-- Clicks per hour or day. starts holds the start of each, in order and from
-- starts_at on. The position is that in starts, from 1; those without clicks
-- are missing.
SELECT width_bucket(c.ts, @starts::timestamptz[])::int AS position, count(*) AS clicks
FROM clicks c
JOIN links l ON l.id = c.link_id
WHERE l.deleted_at IS NULL
  AND (sqlc.narg(link_id)::bigint IS NULL OR l.id = sqlc.narg(link_id))
  AND (sqlc.narg(owner_id)::bigint IS NULL OR l.user_id = sqlc.narg(owner_id))
  AND (@tag::text = '' OR @tag = ANY (l.tags))
  AND c.ts >= @starts_at AND c.ts < @ends_at
  AND NOT c.is_bot
GROUP BY position;

-- name: CountClicksByValue :many
-- Every breakdown at once: how many clicks each country, device and so on has.
-- An unknown value is empty. For a link, the value is its slug; link_id and
-- title are only filled in there.
SELECT
  CASE
    WHEN GROUPING(c.country) = 0 THEN 'country'
    WHEN GROUPING(c.device) = 0 THEN 'device'
    WHEN GROUPING(c.browser) = 0 THEN 'browser'
    WHEN GROUPING(c.os) = 0 THEN 'system'
    WHEN GROUPING(c.referrer_domain) = 0 THEN 'site'
    ELSE 'link'
  END::text AS kind,
  COALESCE(c.country, c.device, c.browser, c.os, c.referrer_domain, l.slug)::text AS value,
  COALESCE(l.id, 0)::bigint AS link_id,
  COALESCE(l.title, '')::text AS title,
  count(*) AS clicks
FROM clicks c
JOIN links l ON l.id = c.link_id
WHERE l.deleted_at IS NULL
  AND (sqlc.narg(link_id)::bigint IS NULL OR l.id = sqlc.narg(link_id))
  AND (sqlc.narg(owner_id)::bigint IS NULL OR l.user_id = sqlc.narg(owner_id))
  AND (@tag::text = '' OR @tag = ANY (l.tags))
  AND c.ts >= @starts_at AND c.ts < @ends_at
  AND NOT c.is_bot
GROUP BY GROUPING SETS ((c.country), (c.device), (c.browser), (c.os), (c.referrer_domain), (l.id, l.slug, l.title));

-- name: CountClicksPerLinkAndDay :many
-- The lines of a file: each link and day with clicks. It covers the same clicks
-- as the four above. days holds the start of each day, in order; the first may
-- begin before starts_at. The position is that in days, from 1. Slugs are
-- sorted by their bytes, which is the same on every database.
SELECT width_bucket(c.ts, @days::timestamptz[])::int AS position,
  l.slug, l.title, l.tags, u.name AS owner_name,
  count(*) AS clicks, count(DISTINCT c.visitor_hash) AS visitors
FROM clicks c
JOIN links l ON l.id = c.link_id
JOIN users u ON u.id = l.user_id
WHERE l.deleted_at IS NULL
  AND (sqlc.narg(link_id)::bigint IS NULL OR l.id = sqlc.narg(link_id))
  AND (sqlc.narg(owner_id)::bigint IS NULL OR l.user_id = sqlc.narg(owner_id))
  AND (@tag::text = '' OR @tag = ANY (l.tags))
  AND c.ts >= @starts_at AND c.ts < @ends_at
  AND NOT c.is_bot
GROUP BY position, l.id, u.id
ORDER BY position, l.slug COLLATE "C";
