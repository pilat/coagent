-- +goose Up
-- What schedules have done; what is wanted stays in the pipeline definition.
CREATE TABLE IF NOT EXISTS pipeline_schedules (
    pipeline_id INTEGER NOT NULL REFERENCES pipelines(id),
    cron TEXT NOT NULL,
    last_fired_at DATETIME NOT NULL,
    last_run_id INTEGER REFERENCES runs(id),
    note TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (pipeline_id, cron)
) WITHOUT ROWID;
