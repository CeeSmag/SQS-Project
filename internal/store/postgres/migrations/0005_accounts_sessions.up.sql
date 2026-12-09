-- Built-in sign-in: the university's VibeHub setup has no SSO provider.
-- password_hash is empty for users who have no password account (bare rows
-- created when they were added to a project, or VibeHub SSO users).
ALTER TABLE users ADD COLUMN password_hash text NOT NULL DEFAULT '';

-- One password account per email, compared case-insensitively.
CREATE UNIQUE INDEX users_account_email_idx ON users (lower(email)) WHERE password_hash <> '';

-- Server-side sessions. Only the SHA-256 of the cookie token is stored, so a
-- copy of this table cannot be used to sign in.
CREATE TABLE sessions (
    token_hash bytea       PRIMARY KEY CHECK (octet_length(token_hash) = 32),
    user_key   text        NOT NULL REFERENCES users (user_key) ON DELETE CASCADE,
    created_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz NOT NULL
);

-- Expired sessions are deleted by expiry time at each sign-in.
CREATE INDEX sessions_expires_idx ON sessions (expires_at);
