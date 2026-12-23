BEGIN;

-- One row for each key that lets a program act for a person. The key itself is
-- never stored. After a key is made, only last_used_at and revoked_at change.
CREATE TABLE api_keys (
    id           bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    -- The person the key acts for.
    user_id      bigint NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    -- Trimmed, without control characters.
    name         text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 100),
    -- SHA-256 of the whole key.
    key_hash     bytea NOT NULL UNIQUE CHECK (octet_length(key_hash) = 32),
    -- The last 4 characters of the key, to tell keys apart.
    last4        text NOT NULL CHECK (char_length(last4) = 4),
    scope        text NOT NULL CHECK (scope IN ('read', 'read-write')),
    -- The last day the key works, in the instance time zone.
    expires_on   date,
    -- Accurate to about a minute.
    last_used_at timestamptz,
    -- Never emptied again.
    revoked_at   timestamptz,
    created_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX api_keys_user_id_idx ON api_keys (user_id);

COMMIT;
