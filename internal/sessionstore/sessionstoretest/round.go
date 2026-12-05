package sessionstoretest

import (
	"database/sql"
	"testing"
	"time"
)

// LinkRound inserts round 1 agreeing with a subagent link a fixture inserted directly
// in linkState; link transitions fail closed without it.
func LinkRound(t testing.TB, db *sql.DB, childID int64, linkState, outcome string) {
	t.Helper()

	var endState, endedAt any
	if linkState != "spawned" && linkState != "running" {
		endState, endedAt = linkState, time.Now().UnixMilli()
	}

	if _, err := db.ExecContext(t.Context(), `INSERT INTO subagent_rounds
		(child_id, seq, blocking, start_kind, started_at, end_state, outcome, ended_at)
		VALUES (?, 1, 0, 'spawn', ?, ?, ?, ?)`, childID, time.Now().UnixMilli(), endState, outcome, endedAt); err != nil {
		t.Fatalf("insert subagent round: %v", err)
	}
}
