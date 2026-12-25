BEGIN;

-- One row for each visit that was sent to a link's destination. It holds
-- nothing that names the visitor: no address and no full browser name. Rows are
-- never changed. The link has no cascade, because link rows are never deleted.
CREATE TABLE clicks (
    -- Random, made by Penny before writing, so that a repeated write is recognised.
    id              uuid PRIMARY KEY,
    link_id         bigint NOT NULL REFERENCES links (id),
    ts              timestamptz NOT NULL,
    -- Two capital letters, or empty for unknown.
    country         text NOT NULL CHECK (country ~ '^([A-Z]{2})?$'),
    -- Empty for unknown.
    device          text NOT NULL CHECK (device IN ('desktop', 'mobile', 'tablet', '')),
    -- Names from Penny's own lists, or empty.
    os              text NOT NULL,
    browser         text NOT NULL,
    -- Host in lowercase, or empty.
    referrer_domain text NOT NULL CHECK (char_length(referrer_domain) <= 253),
    is_qr           boolean NOT NULL,
    -- Left out of all figures and of links.click_count.
    is_bot          boolean NOT NULL,
    -- The same for one visitor on one day. The secret behind it is never stored.
    visitor_hash    bytea NOT NULL CHECK (octet_length(visitor_hash) = 16)
);
CREATE INDEX clicks_link_id_ts_idx ON clicks (link_id, ts);
CREATE INDEX clicks_ts_idx ON clicks (ts);

-- Clicks since counting began, without bots. Existing links start at 0. It only
-- changes in the transaction that adds the clicks.
ALTER TABLE links
    ADD COLUMN click_count bigint NOT NULL DEFAULT 0 CHECK (click_count >= 0);

COMMIT;
