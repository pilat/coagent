-- +goose Up

-- A removed pipeline keeps its row, because its runs name it.
CREATE TABLE IF NOT EXISTS pipelines (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    project_id INTEGER NOT NULL REFERENCES projects(id),
    name TEXT NOT NULL,
    definition TEXT NOT NULL CHECK (json_valid(definition)),
    revision INTEGER NOT NULL CHECK (revision >= 1),
    updated_at DATETIME NOT NULL,
    removed_at DATETIME
);

CREATE UNIQUE INDEX IF NOT EXISTS pipelines_name ON pipelines(project_id, name) WHERE removed_at IS NULL;
