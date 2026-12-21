BEGIN;

CREATE TABLE users (
    id             bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    email          text NOT NULL UNIQUE
                   CHECK (email = lower(btrim(email)) AND char_length(email) BETWEEN 1 AND 254),
    name           text NOT NULL
                   CHECK (name = btrim(name) AND char_length(name) BETWEEN 1 AND 100),
    role           text NOT NULL CHECK (role IN ('admin', 'user')),
    password_hash  text,
    deactivated_at timestamptz,
    created_at     timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE sessions (
    token_hash bytea PRIMARY KEY,
    user_id    bigint NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    expires_at timestamptz NOT NULL
);
CREATE INDEX sessions_user_id_idx ON sessions (user_id);
CREATE INDEX sessions_expires_at_idx ON sessions (expires_at);

CREATE TABLE password_tokens (
    token_hash bytea PRIMARY KEY,
    user_id    bigint NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    expires_at timestamptz NOT NULL,
    used_at    timestamptz
);
CREATE INDEX password_tokens_user_id_idx ON password_tokens (user_id);

-- user_id has no foreign key, so that entries outlive the user they mention.
CREATE TABLE audit_log (
    id      bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id bigint,
    event   text NOT NULL,
    target  text,
    source  text NOT NULL CHECK (source IN ('web', 'cli')),
    ts      timestamptz NOT NULL DEFAULT now()
);

COMMIT;
