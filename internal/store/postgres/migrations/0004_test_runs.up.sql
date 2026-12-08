-- Test runs and their step results. A run copies the test case's steps when
-- it starts, so editing the steps later never rewrites recorded results.

CREATE TABLE test_runs (
    id           bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    project_id   bigint      NOT NULL,
    test_case_id bigint      NOT NULL,
    seq          integer     NOT NULL CHECK (seq > 0),
    started_by   text        NOT NULL REFERENCES users (user_key),
    started_at   timestamptz NOT NULL DEFAULT now(),
    UNIQUE (test_case_id, seq),
    FOREIGN KEY (project_id, test_case_id) REFERENCES test_cases (project_id, id) ON DELETE CASCADE
);

CREATE INDEX test_runs_project_idx ON test_runs (project_id);

CREATE TABLE run_steps (
    run_id     bigint      NOT NULL REFERENCES test_runs (id) ON DELETE CASCADE,
    position   integer     NOT NULL CHECK (position BETWEEN 1 AND 50),
    action     text        NOT NULL CHECK (char_length(action) BETWEEN 1 AND 2000),
    expected   text        NOT NULL DEFAULT '' CHECK (char_length(expected) <= 2000),
    outcome    text        NOT NULL DEFAULT 'not_run' CHECK (outcome IN ('not_run', 'passed', 'failed')),
    note       text        NOT NULL DEFAULT '' CHECK (char_length(note) <= 2000),
    updated_by text        REFERENCES users (user_key),
    updated_at timestamptz,
    PRIMARY KEY (run_id, position)
);
