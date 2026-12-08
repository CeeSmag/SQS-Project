-- Users who signed in through VibeHub, projects, and per-project roles.
-- user_key is the VibeHub identity (unique across identity providers);
-- email and name are display data refreshed at each login.

CREATE TABLE users (
    user_key   text        PRIMARY KEY,
    email      text        NOT NULL DEFAULT '',
    name       text        NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

-- Managers add members by email.
CREATE INDEX users_email_idx ON users (lower(email));

CREATE TABLE projects (
    id          bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name        text        NOT NULL CHECK (char_length(name) BETWEEN 1 AND 120),
    description text        NOT NULL DEFAULT '' CHECK (char_length(description) <= 2000),
    created_by  text        NOT NULL REFERENCES users (user_key),
    created_at  timestamptz NOT NULL DEFAULT now(),
    archived_at timestamptz
);

CREATE TABLE project_members (
    project_id bigint      NOT NULL REFERENCES projects (id) ON DELETE CASCADE,
    user_key   text        NOT NULL REFERENCES users (user_key) ON DELETE CASCADE,
    role       text        NOT NULL CHECK (role IN ('pm', 'analyst', 'qa')),
    added_at   timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (project_id, user_key)
);

-- "My projects" looks memberships up by user.
CREATE INDEX project_members_user_idx ON project_members (user_key);
