-- +goose Up

-- The root that is the project's chat. A clear moves it; opening the chat replaces a killed one.
ALTER TABLE projects ADD COLUMN chat_session_id INTEGER REFERENCES sessions(id) ON DELETE SET NULL;

-- The operator's version to restore after a chat save, and the author of the current definition.
ALTER TABLE pipelines ADD COLUMN previous TEXT CHECK (json_valid(previous));
ALTER TABLE pipelines ADD COLUMN saved_by TEXT NOT NULL DEFAULT 'operator';
