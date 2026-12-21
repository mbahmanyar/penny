BEGIN;

-- Rows are never deleted, so a slug can never be used twice. The owner has no
-- cascade: links must move to someone else before a user can be removed.
CREATE TABLE links (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id     bigint NOT NULL REFERENCES users (id),
    slug        text NOT NULL UNIQUE CHECK (slug ~ '^[a-z0-9_-]{3,50}$'),
    destination text NOT NULL CHECK (char_length(destination) BETWEEN 1 AND 2048),
    title       text NOT NULL DEFAULT '' CHECK (char_length(title) <= 200),
    tags        text[] NOT NULL DEFAULT '{}' CHECK (cardinality(tags) <= 10),
    utm         jsonb NOT NULL DEFAULT '{}' CHECK (jsonb_typeof(utm) = 'object'),
    disabled_at timestamptz,
    created_at  timestamptz NOT NULL DEFAULT now(),
    deleted_at  timestamptz
);
CREATE INDEX links_user_id_created_at_idx ON links (user_id, created_at DESC, id DESC) WHERE deleted_at IS NULL;

COMMIT;
