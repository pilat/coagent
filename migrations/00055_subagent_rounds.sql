-- +goose Up

-- One row per subagent round; a live row is complete, only a backfilled one may carry unrecorded facts.
CREATE TABLE IF NOT EXISTS subagent_rounds (
    child_id INTEGER NOT NULL REFERENCES sessions(id),
    seq INTEGER NOT NULL CHECK (seq >= 1),
    blocking INTEGER NOT NULL CHECK (blocking IN (0, 1)),
    backfilled INTEGER NOT NULL DEFAULT 0 CHECK (backfilled IN (0, 1)),
    start_kind TEXT NOT NULL
        CHECK (start_kind IN ('spawn', 'follow_up', 'wake', 'unrecorded')),
    started_at INTEGER,
    start_input_id INTEGER REFERENCES session_inbox(id),
    from_message_id INTEGER REFERENCES messages(id),
    end_state TEXT
        CHECK (end_state IN ('completed', 'error', 'stopped', 'killed', 'unrecorded')),
    outcome TEXT NOT NULL DEFAULT ''
        CHECK (outcome IN ('', 'completed', 'error', 'killed', 'incomplete')),
    ended_at INTEGER,
    delivered_at INTEGER,
    delivered_input_id INTEGER REFERENCES session_inbox(id),
    PRIMARY KEY (child_id, seq),
    CHECK (end_state IS NOT NULL OR (ended_at IS NULL AND delivered_at IS NULL AND outcome = '')),
    CHECK (delivered_input_id IS NULL OR delivered_at IS NOT NULL),
    CHECK (backfilled = 1 OR (started_at IS NOT NULL AND start_kind <> 'unrecorded')),
    CHECK (backfilled = 1 OR end_state IS NULL OR (end_state <> 'unrecorded' AND ended_at IS NOT NULL))
) WITHOUT ROWID;
