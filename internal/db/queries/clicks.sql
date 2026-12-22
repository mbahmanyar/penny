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
