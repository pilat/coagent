-- +goose Up

-- A run draws its id from the sequence of sessions, so one number never names both.
CREATE TABLE IF NOT EXISTS runs (
    id INTEGER PRIMARY KEY,
    pipeline_id INTEGER NOT NULL REFERENCES pipelines(id),
    definition TEXT NOT NULL CHECK (json_valid(definition)),
    inputs TEXT NOT NULL CHECK (json_valid(inputs)),
    state TEXT NOT NULL CHECK (state IN ('running', 'succeeded', 'failed', 'stopped')),
    started_by TEXT NOT NULL,
    start_key TEXT,
    created_at DATETIME NOT NULL,
    ended_at DATETIME
);

CREATE UNIQUE INDEX IF NOT EXISTS runs_start_key ON runs(start_key) WHERE start_key IS NOT NULL;
CREATE INDEX IF NOT EXISTS runs_pipeline ON runs(pipeline_id, id);

-- counted: 'now' decides what comes next, 'round' only uses up limits, 'no' was replaced by running a block again.
-- held and dead_end are judged once, when the execution ends. errors_cut is about the reason, too.
CREATE TABLE IF NOT EXISTS run_blocks (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    run_id INTEGER NOT NULL REFERENCES runs(id),
    block TEXT NOT NULL,
    session_id INTEGER REFERENCES sessions(id),
    state TEXT NOT NULL CHECK (state IN ('running', 'done', 'failed', 'stopped', 'skipped')),
    counted TEXT NOT NULL DEFAULT 'now' CHECK (counted IN ('now', 'round', 'no')),
    held TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(held)),
    dead_end BOOLEAN NOT NULL DEFAULT FALSE,
    output TEXT NOT NULL DEFAULT '',
    output_cut BOOLEAN NOT NULL DEFAULT FALSE,
    reason TEXT NOT NULL DEFAULT '',
    errors_cut BOOLEAN NOT NULL DEFAULT FALSE,
    started_at DATETIME NOT NULL,
    ended_at DATETIME
);

CREATE INDEX IF NOT EXISTS run_blocks_run ON run_blocks(run_id);
CREATE UNIQUE INDEX IF NOT EXISTS run_blocks_session ON run_blocks(session_id) WHERE session_id IS NOT NULL;
CREATE UNIQUE INDEX IF NOT EXISTS run_blocks_now ON run_blocks(run_id, block) WHERE counted = 'now';
CREATE INDEX IF NOT EXISTS run_blocks_running ON run_blocks(id) WHERE state = 'running';
