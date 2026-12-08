-- Test cases with their ordered steps and requirement links, and sprints with
-- the requirements planned into them. Link tables carry project_id so the
-- composite foreign keys keep both ends inside one project.

CREATE TABLE test_cases (
    id          bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    project_id  bigint      NOT NULL REFERENCES projects (id) ON DELETE CASCADE,
    seq         integer     NOT NULL CHECK (seq > 0),
    title       text        NOT NULL CHECK (char_length(title) BETWEEN 1 AND 200),
    description text        NOT NULL DEFAULT '' CHECK (char_length(description) <= 4000),
    created_by  text        NOT NULL REFERENCES users (user_key),
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    archived_at timestamptz,
    UNIQUE (project_id, seq),
    UNIQUE (project_id, id)
);

CREATE TABLE test_steps (
    test_case_id bigint  NOT NULL REFERENCES test_cases (id) ON DELETE CASCADE,
    position     integer NOT NULL CHECK (position BETWEEN 1 AND 50),
    action       text    NOT NULL CHECK (char_length(action) BETWEEN 1 AND 2000),
    expected     text    NOT NULL DEFAULT '' CHECK (char_length(expected) <= 2000),
    PRIMARY KEY (test_case_id, position)
);

CREATE TABLE test_case_requirements (
    project_id     bigint NOT NULL,
    test_case_id   bigint NOT NULL,
    requirement_id bigint NOT NULL,
    PRIMARY KEY (test_case_id, requirement_id),
    FOREIGN KEY (project_id, test_case_id) REFERENCES test_cases (project_id, id) ON DELETE CASCADE,
    FOREIGN KEY (project_id, requirement_id) REFERENCES requirements (project_id, id) ON DELETE CASCADE
);

CREATE INDEX test_case_requirements_requirement_idx ON test_case_requirements (requirement_id);
CREATE INDEX test_case_requirements_project_idx ON test_case_requirements (project_id);

CREATE TABLE sprints (
    id         bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    project_id bigint      NOT NULL REFERENCES projects (id) ON DELETE CASCADE,
    seq        integer     NOT NULL CHECK (seq > 0),
    name       text        NOT NULL CHECK (char_length(name) BETWEEN 1 AND 120),
    goal       text        NOT NULL DEFAULT '' CHECK (char_length(goal) <= 2000),
    state      text        NOT NULL CHECK (state IN ('planned', 'active', 'closed')),
    created_by text        NOT NULL REFERENCES users (user_key),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    started_at timestamptz,
    closed_at  timestamptz,
    UNIQUE (project_id, seq),
    UNIQUE (project_id, id)
);

-- At most one active sprint per project.
CREATE UNIQUE INDEX sprints_one_active_idx ON sprints (project_id) WHERE state = 'active';

CREATE TABLE sprint_requirements (
    project_id     bigint NOT NULL,
    sprint_id      bigint NOT NULL,
    requirement_id bigint NOT NULL,
    PRIMARY KEY (sprint_id, requirement_id),
    FOREIGN KEY (project_id, sprint_id) REFERENCES sprints (project_id, id) ON DELETE CASCADE,
    FOREIGN KEY (project_id, requirement_id) REFERENCES requirements (project_id, id) ON DELETE CASCADE
);

CREATE INDEX sprint_requirements_requirement_idx ON sprint_requirements (requirement_id);
CREATE INDEX sprint_requirements_project_idx ON sprint_requirements (project_id);
