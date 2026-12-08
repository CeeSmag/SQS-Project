-- Epics (main requirements entered by the manager) and the functional
-- requirements written under them. seq numbers records per project for the
-- EP-nn and REQ-nn labels; they are assigned while the project row is locked.

CREATE TABLE epics (
    id          bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    project_id  bigint      NOT NULL REFERENCES projects (id) ON DELETE CASCADE,
    seq         integer     NOT NULL CHECK (seq > 0),
    title       text        NOT NULL CHECK (char_length(title) BETWEEN 1 AND 120),
    description text        NOT NULL DEFAULT '' CHECK (char_length(description) <= 2000),
    priority    text        NOT NULL CHECK (priority IN ('low', 'medium', 'high', 'critical')),
    created_by  text        NOT NULL REFERENCES users (user_key),
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    archived_at timestamptz,
    UNIQUE (project_id, seq),
    -- Target of the requirements (project_id, epic_id) foreign key.
    UNIQUE (project_id, id)
);

CREATE TABLE requirements (
    id                  bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    project_id          bigint      NOT NULL REFERENCES projects (id) ON DELETE CASCADE,
    epic_id             bigint      NOT NULL,
    seq                 integer     NOT NULL CHECK (seq > 0),
    title               text        NOT NULL CHECK (char_length(title) BETWEEN 1 AND 200),
    description         text        NOT NULL DEFAULT '' CHECK (char_length(description) <= 4000),
    acceptance_criteria text        NOT NULL DEFAULT '' CHECK (char_length(acceptance_criteria) <= 4000),
    priority            text        NOT NULL CHECK (priority IN ('low', 'medium', 'high', 'critical')),
    created_by          text        NOT NULL REFERENCES users (user_key),
    created_at          timestamptz NOT NULL DEFAULT now(),
    updated_at          timestamptz NOT NULL DEFAULT now(),
    archived_at         timestamptz,
    UNIQUE (project_id, seq),
    UNIQUE (project_id, id),
    -- An epic of another project can never be referenced.
    FOREIGN KEY (project_id, epic_id) REFERENCES epics (project_id, id) ON DELETE CASCADE
);

CREATE INDEX requirements_epic_idx ON requirements (epic_id);
