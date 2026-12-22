BEGIN;

-- Existing links get no expiry, no fallback address and no password, so they
-- keep working as before. A redirect still reads one row by its slug, so no
-- index is needed.
ALTER TABLE links
    -- Whole minutes. From this moment on, the link is expired.
    ADD COLUMN expires_at    timestamptz CHECK (expires_at = date_trunc('minute', expires_at)),
    -- Empty when there is none. Kept even without an expiry.
    ADD COLUMN fallback_url  text NOT NULL DEFAULT '' CHECK (char_length(fallback_url) <= 2048),
    -- argon2id in the format of 001; null when there is no password.
    ADD COLUMN password_hash text;

COMMIT;
