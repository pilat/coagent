-- +goose Up

-- Settle budgets kept armed only by work this migration removes.
WITH old_signals AS (
    SELECT id, session_id FROM session_inbox
    WHERE state = 'pending' AND source = 'subagent'
        AND json_extract(attributes, '$.signal_target_id') IS NOT NULL AND delivery_key IS NULL
)
UPDATE session_budgets
SET state = 'released', released_at = CURRENT_TIMESTAMP, released_reason = 'completed'
WHERE state = 'armed' AND EXISTS (
    SELECT 1 FROM sessions AS root
    WHERE root.id = session_budgets.root_session_id
        AND root.parent_id = 0 AND root.killed_at IS NULL
        AND root.status IN ('completed', 'stopped', 'error')
        AND (
            EXISTS (SELECT 1 FROM old_signals WHERE session_id = root.id)
            OR EXISTS (
                SELECT 1 FROM session_watches AS watch
                WHERE watch.watcher_id = root.id AND watch.armed = 1 AND watch.signalled = 0
                    AND json_type(root.attributes, '$.orchestrator') = 'true'
                    AND NOT EXISTS (
                        SELECT 1 FROM session_watches AS back
                        JOIN sessions AS peer ON peer.id = back.watcher_id
                        WHERE back.watcher_id = watch.target_id AND back.target_id = root.id
                            AND back.armed = 1 AND back.signalled = 0
                            AND peer.killed_at IS NULL AND peer.parent_id = 0
                            AND json_type(peer.attributes, '$.orchestrator') = 'true'
                    )
            )
        )
        AND NOT EXISTS (
            SELECT 1 FROM background_processes AS process
            WHERE process.root_session_id = root.id AND process.state = 'running'
                AND process.advertised_at IS NOT NULL
        )
        AND NOT EXISTS (
            SELECT 1 FROM subagent_links AS link
            JOIN sessions AS owner ON owner.id = link.parent_id
            WHERE (owner.id = root.id OR owner.root_id = root.id)
                AND link.delivered_at IS NULL AND link.blocking = FALSE
                AND link.state IN ('spawned', 'running', 'completed', 'error')
        )
        AND NOT EXISTS (
            SELECT 1 FROM session_inbox AS input
            JOIN sessions AS owner ON owner.id = input.session_id
            WHERE (owner.id = root.id OR owner.root_id = root.id) AND input.state = 'pending'
                AND input.id NOT IN (SELECT id FROM old_signals)
        )
);

UPDATE session_inbox
SET state = 'cancelled', resolved_at = CURRENT_TIMESTAMP, resolution_reason = 'orchestrator mode retired'
WHERE state = 'pending' AND source = 'subagent'
    AND json_extract(attributes, '$.signal_target_id') IS NOT NULL AND delivery_key IS NULL;

UPDATE sessions
SET attributes = json_remove(attributes, '$.orchestrator')
WHERE json_type(attributes, '$.orchestrator') IS NOT NULL;

DROP TABLE session_watches;
