package migrate

import (
	"database/sql"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMigrate_00064_ReleasesBudgetsForRetiredWaits(t *testing.T) {
	t.Parallel()

	db, provider := projectWithRoot(t, 63)
	cases := []struct {
		name, status           string
		watch, signal, release bool
		modeOff                bool
		extra                  string
	}{
		{name: "armed watch", status: "completed", watch: true, release: true},
		{name: "mode switched off during watch", status: "completed", watch: true, modeOff: true, release: true},
		{name: "pending old signal", status: "completed", signal: true, release: true},
		{name: "advertised process", status: "completed", watch: true, extra: `INSERT INTO background_processes
			(id, session_id, root_session_id, tool_call_id, output_path, deadline_at, created_at, advertised_at)
			SELECT 'process', id, id, 'call', 'output', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP
			FROM sessions WHERE id = ?`},
		{name: "undelivered background child", status: "completed", watch: true, extra: `INSERT INTO subagent_links
			(parent_id, child_id, task_call_id, state, created_at) VALUES (?, 90, 'task', 'completed', 1)`},
		{name: "other pending input", status: "completed", signal: true, extra: `INSERT INTO session_inbox
			(session_id, source, raw_content, received_at) VALUES (?, 'agent', 'App input', CURRENT_TIMESTAMP)`},
		{name: "run end", status: "completed", watch: true, extra: `INSERT INTO session_inbox
			(session_id, source, raw_content, received_at, attributes, delivery_key)
			VALUES (?, 'subagent', 'Run ended', CURRENT_TIMESTAMP, '{"signal_run_id":4}', 'run:4:ended')`},
		{name: "no retired wait", status: "completed"},
		{name: "active", status: "active", watch: true},
		{name: "suspended", status: "suspended", watch: true},
		{name: "stopping", status: "stopping", signal: true},
		{name: "killed", status: "killed", signal: true},
	}
	exec := func(statement string, args ...any) {
		t.Helper()
		_, err := db.ExecContext(t.Context(), statement, args...)
		require.NoError(t, err)
	}
	for i, tc := range cases {
		id := 100 + i
		exec(`INSERT INTO sessions (id, project_id, model, agent_type, status, attributes)
			VALUES (?, 1, 'm', 'build', ?, '{"orchestrator":true}')`, id, tc.status)
		exec(`INSERT INTO session_budgets
			(root_session_id, state, generation, armed_at, baseline_cost_usd, duration_seconds)
			VALUES (?, 'armed', 1, CURRENT_TIMESTAMP, 0, 60)`, id)
		if tc.watch {
			exec(`INSERT INTO session_watches (watcher_id, target_id, armed) VALUES (?, 7, 1)`, id)
		}
		if tc.modeOff {
			exec(`UPDATE sessions SET attributes = json_remove(attributes, '$.orchestrator') WHERE id = ?`, id)
		}
		if tc.signal {
			exec(`INSERT INTO session_inbox (session_id, source, raw_content, received_at, attributes)
				VALUES (?, 'subagent', 'Old signal', CURRENT_TIMESTAMP, '{"signal_target_id":7}')`, id)
		}
		if tc.extra != "" {
			exec(tc.extra, id)
		}
	}

	const budgets = "SELECT * FROM session_budgets ORDER BY root_session_id"
	want := dumpRows(t, db, budgets)
	_, err := provider.UpTo(t.Context(), 64)
	require.NoError(t, err)
	got := dumpRows(t, db, budgets)
	require.Len(t, got, len(want))

	for i, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.release {
				assert.True(t, got[i]["released_at"].Valid)
				assert.NotEmpty(t, got[i]["released_at"].String)
				want[i]["released_at"] = got[i]["released_at"]
				want[i]["state"] = sql.NullString{String: "released", Valid: true}
				want[i]["released_reason"] = sql.NullString{String: "completed", Valid: true}
			}
			assert.Equal(t, want[i], got[i])
		})
	}
}

func TestMigrate_00064_RetiresSessionWatches(t *testing.T) {
	t.Parallel()
	db, provider := projectWithRoot(t, 63)
	for _, statement := range []string{
		`UPDATE sessions SET attributes = '{"title":"Keep this title","orchestrator":true,"spawned_by":6}'
			WHERE id = 7`,
		`INSERT INTO sessions (id, project_id, model, agent_type, attributes)
			VALUES (8, 1, 'm', 'build', '{ "title": "Project chat" }')`,
		`UPDATE projects SET chat_session_id = 8 WHERE id = 1`,
		`INSERT INTO session_watches (watcher_id, target_id, armed) VALUES (7, 8, 1)`,
		`INSERT INTO messages (id, session_id, role, content) VALUES (11, 7, 'user', 'Old signal accepted')`,
		`INSERT INTO session_inbox
			(id, session_id, source, raw_content, received_at, attributes, delivery_key)
			VALUES
			(1, 7, 'subagent', 'Old signal pending', CURRENT_TIMESTAMP, '{"signal_target_id":8}', NULL),
			(3, 8, 'subagent', 'Run ended', CURRENT_TIMESTAMP, '{"signal_run_id":4}', 'run:4:ended'),
			(4, 7, 'agent', 'App input', CURRENT_TIMESTAMP, '{"sender_app":"bot"}', 'app:input'),
			(5, 7, 'subagent', 'Child reported back', CURRENT_TIMESTAMP, '{}', 'subagent:13:1')`,
		`INSERT INTO session_inbox
			(id, session_id, source, raw_content, received_at, attributes, state, resolved_at, accepted_message_id)
			VALUES (2, 7, 'subagent', 'Old signal accepted', CURRENT_TIMESTAMP, '{"signal_target_id":8}',
				'accepted', CURRENT_TIMESTAMP, 11)`,
	} {
		_, err := db.ExecContext(t.Context(), statement)
		require.NoError(t, err)
	}

	const inbox = "SELECT * FROM session_inbox ORDER BY id"
	const sessions = "SELECT * FROM sessions ORDER BY id"
	const messages = "SELECT * FROM messages ORDER BY id"
	const projects = "SELECT * FROM projects ORDER BY id"
	wantInbox := dumpRows(t, db, inbox)
	wantSessions := dumpRows(t, db, sessions)
	wantMessages := dumpRows(t, db, messages)
	wantProjects := dumpRows(t, db, projects)

	_, err := provider.UpTo(t.Context(), 64)
	require.NoError(t, err)

	gotInbox := dumpRows(t, db, inbox)
	require.Len(t, gotInbox, len(wantInbox))
	assert.True(t, gotInbox[0]["resolved_at"].Valid)
	assert.NotEmpty(t, gotInbox[0]["resolved_at"].String)
	wantInbox[0]["resolved_at"] = gotInbox[0]["resolved_at"]
	wantInbox[0]["state"] = sql.NullString{String: "cancelled", Valid: true}
	wantInbox[0]["resolution_reason"] = sql.NullString{String: "orchestrator mode retired", Valid: true}
	assert.Equal(t, wantInbox, gotInbox)
	wantSessions[0]["attributes"] = sql.NullString{String: `{"title":"Keep this title","spawned_by":6}`, Valid: true}
	assert.Equal(t, wantSessions, dumpRows(t, db, sessions))
	assert.Equal(t, wantMessages, dumpRows(t, db, messages))
	assert.Equal(t, wantProjects, dumpRows(t, db, projects))
	assert.Empty(t, dumpRows(t, db, `SELECT name FROM sqlite_master WHERE name = 'session_watches'`))
}
