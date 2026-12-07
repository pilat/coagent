-- +goose Up

CREATE INDEX IF NOT EXISTS idx_background_processes_session_advertised
    ON background_processes(session_id, id)
    WHERE advertised_at IS NOT NULL;
