-- +goose Up

CREATE INDEX IF NOT EXISTS idx_session_inbox_resolved_keyed
    ON session_inbox(session_id, id)
    WHERE delivery_key IS NOT NULL AND state IN ('handled', 'rejected', 'cancelled');
