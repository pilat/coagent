package migrate

import (
	"context"
	"database/sql"
	"encoding/json"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/llmwire"
)

// backfilledRow is one subagent_rounds row; NULL reads as nil.
type backfilledRow struct {
	seq            int64
	blocking       bool
	backfilled     bool
	kind           string
	startedAt      *int64
	startInput     *int64
	fromMessage    *int64
	endState       *string
	outcome        string
	endedAt        *int64
	deliveredAt    *int64
	deliveredInput *int64
}

type roundsSeed struct {
	t   *testing.T
	ctx context.Context
	db  *sql.DB
	t0  time.Time
}

func (s *roundsSeed) at(seconds int) time.Time { return s.t0.Add(time.Duration(seconds) * time.Second) }

func (s *roundsSeed) exec(query string, args ...any) {
	s.t.Helper()
	_, err := s.db.ExecContext(s.ctx, query, args...)
	require.NoError(s.t, err, query)
}

func (s *roundsSeed) child(id, parent int64, created time.Time, killed any) {
	s.t.Helper()
	s.exec(
		`INSERT INTO sessions (id, project_id, parent_id, root_id, agent_type, model, created_at, updated_at, killed_at)
		VALUES (?, 1, ?, 1, 'general', 'm', ?, ?, ?)`,
		id,
		parent,
		created,
		created,
		killed,
	)
}

func (s *roundsSeed) link(parent, child int64, callID, state, outcome string, blocking bool, seq int64, delivered any) {
	s.t.Helper()
	s.exec(`INSERT INTO subagent_links (parent_id, child_id, task_call_id, blocking, depth, state, delivered_at,
		created_at, result, outcome, activation_seq) VALUES (?, ?, ?, ?, 1, ?, ?, ?, 'r', ?, ?)`,
		parent, child, callID, blocking, state, delivered, s.t0.Unix(), outcome, seq)
}

// call stores an assistant message whose tool calls carry base64 arguments, as llmwire marshals them.
func (s *roundsSeed) call(id, session int64, callID, name string, args map[string]any) {
	s.t.Helper()
	encoded, err := json.Marshal(args)
	require.NoError(s.t, err)
	calls, err := json.Marshal([]llmwire.ToolCall{{ID: callID, Name: name, Arguments: encoded}})
	require.NoError(s.t, err)
	s.exec(`INSERT INTO messages (id, session_id, role, content, tool_calls) VALUES (?, ?, 'assistant', '', ?)`,
		id, session, string(calls))
}

// accepted stores an input and the message it was promoted into.
func (s *roundsSeed) accepted(id, session int64, source, text string, message int64, resolved time.Time) {
	s.t.Helper()
	s.exec(`INSERT INTO messages (id, session_id, role, content) VALUES (?, ?, 'user', ?)`, message, session, text)
	s.exec(`INSERT INTO session_inbox (id, session_id, source, raw_content, received_at, state, resolved_at,
		accepted_message_id) VALUES (?, ?, ?, ?, ?, 'accepted', ?, ?)`,
		id, session, source, text, resolved.Add(-time.Second), resolved, message)
}

// result stores a parent's delivered result row, still pending in its inbox.
func (s *roundsSeed) result(id, parent int64, source, key, text string, received time.Time) {
	s.t.Helper()
	s.exec(`INSERT INTO session_inbox (id, session_id, source, raw_content, received_at, delivery_key)
		VALUES (?, ?, ?, ?, ?, ?)`, id, parent, source, text, received, key)
}

func (s *roundsSeed) rounds(child int64) []backfilledRow {
	s.t.Helper()
	rows, err := s.db.QueryContext(s.ctx, `SELECT seq, blocking, backfilled, start_kind, started_at, start_input_id,
		from_message_id, end_state, outcome, ended_at, delivered_at, delivered_input_id
		FROM subagent_rounds WHERE child_id = ? ORDER BY seq`, child)
	require.NoError(s.t, err)
	defer rows.Close()
	var out []backfilledRow
	for rows.Next() {
		var r backfilledRow
		var started, input, from, ended, delivered, deliveredInput sql.NullInt64
		var end sql.NullString
		require.NoError(s.t, rows.Scan(&r.seq, &r.blocking, &r.backfilled, &r.kind, &started, &input, &from, &end,
			&r.outcome, &ended, &delivered, &deliveredInput))
		r.startedAt, r.startInput, r.fromMessage = nullable(started), nullable(input), nullable(from)
		r.endedAt, r.deliveredAt, r.deliveredInput = nullable(ended), nullable(delivered), nullable(deliveredInput)
		if end.Valid {
			r.endState = &end.String
		}
		out = append(out, r)
	}
	require.NoError(s.t, rows.Err())
	return out
}

func nullable(v sql.NullInt64) *int64 {
	if !v.Valid {
		return nil
	}
	return &v.Int64
}

func ms(t time.Time) *int64 { return new(t.UnixMilli()) }

func envelope(child, seq int64, outcome string) string {
	return "<subagent_completion>\nchild_id: " + strconv.FormatInt(child, 10) + "\nactivation_seq: " +
		strconv.FormatInt(seq, 10) + "\noutcome: " + outcome + "\niterations: 2\nresult:\nok\n</subagent_completion>"
}

// TestMigrate_SubagentRoundsBackfill rebuilds rounds of old-shape links from durable evidence only:
// one row per activation, the current round from the link, and every fact the database cannot prove
// stored as unrecorded or NULL instead of being estimated.
//
//nolint:maintidx // One fixture covers every evidence shape the live databases hold.
func TestMigrate_SubagentRoundsBackfill(t *testing.T) {
	ctx := t.Context()
	db, err := OpenDB(ctx, filepath.Join(t.TempDir(), "v54.db"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	provider := newProvider(t, db)
	_, err = provider.UpTo(ctx, 54)
	require.NoError(t, err)

	s := &roundsSeed{t: t, ctx: ctx, db: db, t0: time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)}
	s.exec(`INSERT INTO projects (id, work_dir, name) VALUES (1, '/tmp/p', 'p')`)
	s.exec(`INSERT INTO sessions (id, project_id, agent_type, model) VALUES (1, 1, 'build', 'm')`)

	// 10: a foreground round delivered as a tool result, then a background round its own process woke.
	s.child(10, 1, s.at(0), nil)
	s.call(100, 1, "call-10", "task", map[string]any{"description": "ten", "background": false})
	s.accepted(1000, 10, "agent", "do ten", 101, s.at(1))
	s.result(1001, 1, "call_result", "task:10:1", "Subagent #10 completed (2 iterations).\n\nok", s.at(3))
	s.accepted(1002, 10, "process", "process done", 102, s.at(5))
	s.result(1003, 1, "subagent", "subagent:10:2", envelope(10, 2, "completed"), s.at(7))
	s.link(1, 10, "call-10", "completed", "completed", false, 2, s.at(7).Unix())

	// 11: background, a follow-up with a findable call, a follow-up without one, still running with junk outcome.
	s.child(11, 1, s.at(10), nil)
	s.call(110, 1, "call-11", "task", map[string]any{"description": "eleven", "background": true})
	s.accepted(1100, 11, "agent", "do eleven", 111, s.at(11))
	s.result(1101, 1, "subagent", "subagent:11:1", envelope(11, 1, "completed"), s.at(13))
	s.call(112, 1, "send-11a", "send_to_subagent", map[string]any{"id": 11, "message": "second pass"})
	s.accepted(1102, 11, "agent", "second pass", 113, s.at(15))
	s.result(1103, 1, "subagent", "subagent:11:2", envelope(11, 2, "error"), s.at(17))
	s.call(114, 1, "send-11b", "send_to_subagent", map[string]any{"id": 11, "message": "not the text"})
	s.accepted(1104, 11, "agent", "third pass", 115, s.at(19))
	s.link(1, 11, "call-11", "running", "comp", false, 3, nil)

	// 18: nested under 11; its follow-up came from the root, not from its parent.
	s.child(18, 11, s.at(20), nil)
	s.call(116, 11, "call-18", "task", map[string]any{"description": "nested", "background": true})
	s.accepted(1800, 18, "agent", "do nested", 117, s.at(21))
	s.result(1801, 11, "subagent", "subagent:18:1", envelope(18, 1, "completed"), s.at(23))
	s.call(118, 1, "send-18", "send_to_subagent", map[string]any{"id": 18, "message": "from the root"})
	s.accepted(1802, 18, "agent", "from the root", 119, s.at(25))
	s.link(11, 18, "call-18", "running", "", false, 2, nil)

	// 12: about a hundred activations with no surviving evidence, an error state over a completed outcome.
	s.child(12, 1, s.at(30), nil)
	s.link(1, 12, "gone", "error", "completed", false, 100, nil)

	// 13: completed with an empty outcome, never delivered, its task message gone.
	s.child(13, 1, s.at(40), nil)
	s.link(1, 13, "gone-13", "completed", "", true, 1, nil)

	// 14: a truncated text fragment in outcome; 19: a truncated state.
	s.child(14, 1, s.at(50), nil)
	s.link(1, 14, "gone-14", "completed", "ted (3 iterations).\n\nPartial", false, 1, nil)
	s.child(19, 1, s.at(55), nil)
	s.link(1, 19, "gone-19", "runn", "", false, 1, nil)

	// 15: running; its first round ended incomplete, the second was opened by the user.
	s.child(15, 1, s.at(60), nil)
	s.accepted(1500, 15, "agent", "do fifteen", 150, s.at(61))
	s.result(1501, 1, "subagent", "subagent:15:1", envelope(15, 1, "incomplete"), s.at(63))
	s.accepted(1502, 15, "user", "keep going", 151, s.at(65))
	s.link(1, 15, "gone-15", "running", "incomplete", false, 2, nil)

	// 16: killed after a stopped, undelivered first round.
	s.child(16, 1, s.at(70), s.at(79))
	s.link(1, 16, "gone-16", "killed", "killed", false, 2, nil)

	// 17: completed with a suppressed delivery: the link is settled, no result row exists.
	s.child(17, 1, s.at(80), nil)
	s.link(1, 17, "gone-17", "completed", "completed", false, 1, s.at(85).Unix())

	_, err = provider.Up(ctx)
	require.NoError(t, err)

	unrecorded := new("unrecorded")
	cases := []struct {
		child int64
		want  []backfilledRow
	}{
		{child: 10, want: []backfilledRow{
			{
				seq: 1, blocking: true, kind: "spawn", startedAt: ms(s.at(0)), startInput: new(int64(1000)),
				fromMessage: new(int64(100)), endState: new("completed"), outcome: "completed",
				deliveredAt: ms(s.at(3)), deliveredInput: new(int64(1001)),
			},
			{
				seq: 2, kind: "wake", startInput: new(int64(1002)), endState: new("completed"), outcome: "completed",
				deliveredAt: ms(s.at(7)), deliveredInput: new(int64(1003)),
			},
		}},
		{child: 11, want: []backfilledRow{
			{
				seq: 1, kind: "spawn", startedAt: ms(s.at(10)), startInput: new(int64(1100)),
				fromMessage: new(int64(110)), endState: new("completed"), outcome: "completed",
				deliveredAt: ms(s.at(13)), deliveredInput: new(int64(1101)),
			},
			{
				seq: 2, kind: "follow_up", startInput: new(int64(1102)), fromMessage: new(int64(112)),
				endState: new("error"), outcome: "error", deliveredAt: ms(s.at(17)), deliveredInput: new(int64(1103)),
			},
			{seq: 3, kind: "follow_up", startInput: new(int64(1104))},
		}},
		{child: 18, want: []backfilledRow{
			{
				seq: 1, kind: "spawn", startedAt: ms(s.at(20)), startInput: new(int64(1800)),
				fromMessage: new(int64(116)), endState: new("completed"), outcome: "completed",
				deliveredAt: ms(s.at(23)), deliveredInput: new(int64(1801)),
			},
			{seq: 2, kind: "follow_up", startInput: new(int64(1802)), fromMessage: new(int64(118))},
		}},
		{child: 13, want: []backfilledRow{
			{seq: 1, blocking: true, kind: "spawn", startedAt: ms(s.at(40)), endState: new("completed")},
		}},
		{child: 14, want: []backfilledRow{
			{seq: 1, kind: "spawn", startedAt: ms(s.at(50)), endState: new("completed")},
		}},
		{child: 19, want: []backfilledRow{
			{seq: 1, kind: "spawn", startedAt: ms(s.at(55)), endState: unrecorded},
		}},
		{child: 15, want: []backfilledRow{
			{
				seq: 1, kind: "spawn", startedAt: ms(s.at(60)), startInput: new(int64(1500)), endState: unrecorded,
				outcome: "incomplete", deliveredAt: ms(s.at(63)), deliveredInput: new(int64(1501)),
			},
			{seq: 2, kind: "follow_up", startInput: new(int64(1502))},
		}},
		{child: 16, want: []backfilledRow{
			{seq: 1, kind: "spawn", startedAt: ms(s.at(70)), endState: unrecorded},
			{seq: 2, kind: "unrecorded", endState: new("killed"), outcome: "killed", endedAt: ms(s.at(79))},
		}},
		{child: 17, want: []backfilledRow{
			{
				seq: 1, kind: "spawn", startedAt: ms(s.at(80)), endState: new("completed"), outcome: "completed",
				deliveredAt: ms(s.at(85)),
			},
		}},
	}
	for _, tc := range cases {
		for i := range tc.want {
			tc.want[i].backfilled = true
		}
		assert.Equal(t, tc.want, s.rounds(tc.child), "rounds of subagent %d", tc.child)
	}

	hundred := s.rounds(12)
	require.Len(t, hundred, 100, "one round per activation_seq")
	assert.Equal(t, backfilledRow{
		seq: 1, backfilled: true, kind: "spawn", startedAt: ms(s.at(30)),
		endState: unrecorded,
	}, hundred[0])
	for _, r := range hundred[1:99] {
		assert.Equal(t, backfilledRow{seq: r.seq, backfilled: true, kind: "unrecorded", endState: unrecorded}, r,
			"nothing separates rounds after an undelivered one")
	}
	assert.Equal(t, backfilledRow{
		seq: 100, backfilled: true, kind: "unrecorded", endState: new("error"),
		outcome: "completed",
	}, hundred[99], "the current round takes the link's own state and outcome")

	var links, mismatched int
	require.NoError(t, db.QueryRowContext(ctx, `SELECT COUNT(*) FROM subagent_links`).Scan(&links))
	require.NoError(t, db.QueryRowContext(ctx, `SELECT COUNT(*) FROM subagent_links l
		WHERE l.activation_seq <> (SELECT COUNT(*) FROM subagent_rounds r WHERE r.child_id = l.child_id)
			OR l.activation_seq <> (SELECT MAX(seq) FROM subagent_rounds r WHERE r.child_id = l.child_id)`).
		Scan(&mismatched))
	assert.Equal(t, 10, links)
	assert.Zero(t, mismatched, "every link has rounds 1..activation_seq")

	// Only a backfilled row may be incomplete; a live write must carry its start and its end.
	for _, incomplete := range []string{
		`INSERT INTO subagent_rounds (child_id, seq, blocking, start_kind) VALUES (13, 2, 0, 'spawn')`,
		`INSERT INTO subagent_rounds (child_id, seq, blocking, start_kind, started_at) VALUES (13, 2, 0, 'unrecorded', 1)`,
		`INSERT INTO subagent_rounds (child_id, seq, blocking, start_kind, started_at, end_state)
			VALUES (13, 2, 0, 'spawn', 1, 'completed')`,
		`INSERT INTO subagent_rounds (child_id, seq, blocking, start_kind, started_at, end_state, ended_at)
			VALUES (13, 2, 0, 'spawn', 1, 'unrecorded', 1)`,
	} {
		_, err := db.ExecContext(ctx, incomplete)
		require.ErrorContains(t, err, "CHECK constraint failed", incomplete)
	}
}
