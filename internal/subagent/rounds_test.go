package subagent

import (
	"context"
	"database/sql"
	"encoding/json"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionstore/sessionstoretest"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/transcript"
)

// storedRound is one subagent_rounds row as stored.
type storedRound struct {
	seq            int64
	blocking       bool
	backfilled     bool
	kind           string
	startedAt      sql.NullInt64
	startInput     sql.NullInt64
	fromMessage    sql.NullInt64
	endState       sql.NullString
	outcome        string
	endedAt        sql.NullInt64
	deliveredAt    sql.NullInt64
	deliveredInput sql.NullInt64
}

type roundsFixture struct {
	t        *testing.T
	ctx      context.Context
	links    *store
	sessions *sessionstore.Store
	db       *sql.DB
	project  int64
	parent   int64
}

func newRoundsFixture(t *testing.T) *roundsFixture {
	t.Helper()
	links, sessions, db, project := newTestStore(t)
	return &roundsFixture{
		t: t, ctx: t.Context(), links: links, sessions: sessions, db: db, project: project,
		parent: sessionstoretest.BareRoot(t, db, project, "m", "", nil),
	}
}

// callMessage commits an assistant message of sessionID carrying one tool call and returns its id.
func (f *roundsFixture) callMessage(sessionID int64, name, callID string) int64 {
	f.t.Helper()
	raw, err := json.Marshal([]llmwire.ToolCall{{ID: callID, Name: name, Arguments: []byte(`{"description":"d"}`)}})
	require.NoError(f.t, err)
	result, err := f.sessions.Commit(f.ctx, sessionwire.Commit{
		SessionID: sessionID,
		Messages:  []*transcript.Message{{Role: llmwire.RoleAssistant, ToolCalls: raw}},
	})
	require.NoError(f.t, err)
	require.Len(f.t, result.MessageIDs, 1)
	return result.MessageIDs[0]
}

func (f *roundsFixture) spawn(parent int64, callID string, blocking bool) int64 {
	f.t.Helper()
	child, err := f.links.Create(f.ctx, Create{
		ProjectID: f.project, ParentID: parent, RootID: f.parent, Model: "m",
		TaskCallID: callID, Blocking: blocking, State: sessionwire.SubagentStateSpawned, InitialInput: "do " + callID,
	})
	require.NoError(f.t, err)
	f.requireAgreement(child)
	return child
}

func (f *roundsFixture) commitAnswer(child int64) {
	f.t.Helper()
	_, err := f.sessions.Commit(f.ctx, sessionwire.Commit{
		SessionID: child, Messages: []*transcript.Message{{Role: llmwire.RoleAssistant, Content: "answer"}},
	})
	require.NoError(f.t, err)
}

// acceptPending resolves the child's pending inputs as a running child would, so Finalize may end its round.
func (f *roundsFixture) acceptPending(child int64) {
	f.t.Helper()
	_, err := f.db.ExecContext(
		f.ctx,
		`UPDATE session_inbox SET state = 'handled', resolved_at = ?, resolution_reason = 'test'
		WHERE session_id = ? AND state = 'pending'`,
		time.Now().UTC(),
		child,
	)
	require.NoError(f.t, err)
}

func (f *roundsFixture) finalize(child int64, errored bool) *Link {
	f.t.Helper()
	f.acceptPending(child)
	link, err := f.links.Finalize(f.ctx, child, errored)
	require.NoError(f.t, err)
	require.NotNil(f.t, link)
	f.requireAgreement(child)
	return link
}

func (f *roundsFixture) deliver(child int64) {
	f.t.Helper()
	link, err := f.links.GetLink(f.ctx, child)
	require.NoError(f.t, err)
	if link.Blocking {
		_, err = f.links.DeliverCompletion(f.ctx, *link, "result")
	} else {
		_, err = f.links.DeliverBackgroundCompletion(f.ctx, *link, 1)
	}
	require.NoError(f.t, err)
	f.requireAgreement(child)
}

func (f *roundsFixture) followUp(child, caller int64, callID, text string) int64 {
	f.t.Helper()
	queued, err := f.sessions.Enqueue(f.ctx, sessionstore.Input{
		SessionID: child, Source: sessionwire.InputSourceAgent, Content: text,
		Attributes: map[string]any{
			sessionwire.InputAttributeFollowUpSessionID: caller,
			sessionwire.InputAttributeFollowUpCallID:    callID,
		},
	})
	require.NoError(f.t, err)
	return queued.Input.ID
}

func (f *roundsFixture) enqueue(child int64, source sessionwire.InputSource, text string) int64 {
	f.t.Helper()
	queued, err := f.sessions.Enqueue(f.ctx, sessionstore.Input{SessionID: child, Source: source, Content: text})
	require.NoError(f.t, err)
	return queued.Input.ID
}

func (f *roundsFixture) rounds(child int64) []storedRound {
	f.t.Helper()
	rows, err := f.db.QueryContext(f.ctx, `SELECT seq, blocking, backfilled, start_kind, started_at,
		start_input_id, from_message_id, end_state, outcome, ended_at, delivered_at, delivered_input_id
		FROM subagent_rounds WHERE child_id = ? ORDER BY seq`, child)
	require.NoError(f.t, err)
	defer rows.Close()
	var rounds []storedRound
	for rows.Next() {
		var r storedRound
		require.NoError(f.t, rows.Scan(&r.seq, &r.blocking, &r.backfilled, &r.kind, &r.startedAt, &r.startInput,
			&r.fromMessage, &r.endState, &r.outcome, &r.endedAt, &r.deliveredAt, &r.deliveredInput))
		rounds = append(rounds, r)
	}
	require.NoError(f.t, rows.Err())
	return rounds
}

func (f *roundsFixture) last(child int64) storedRound {
	f.t.Helper()
	rounds := f.rounds(child)
	require.NotEmpty(f.t, rounds)
	return rounds[len(rounds)-1]
}

// requireAgreement checks that the recorded rounds mirror the link: rounds 1..activation_seq, the last
// open exactly while the link is active, ended in the link's state (a kill keeps a stopped end), and
// delivered exactly when the link is.
func (f *roundsFixture) requireAgreement(child int64) {
	f.t.Helper()
	link, err := f.links.GetLink(f.ctx, child)
	require.NoError(f.t, err)
	require.NotNil(f.t, link)
	rounds := f.rounds(child)
	require.Len(f.t, rounds, int(link.ActivationSeq), "one round per activation")
	for i, r := range rounds {
		require.EqualValues(f.t, i+1, r.seq)
		require.False(f.t, r.backfilled, "live writes are never marked reconstructed")
		require.True(f.t, r.startedAt.Valid, "a live round records its start")
		if i < len(rounds)-1 {
			require.True(f.t, r.endState.Valid, "only the current round may be open")
		}
		if r.endState.Valid {
			require.True(f.t, r.endedAt.Valid, "a live ended round records its end")
		}
	}
	current := rounds[len(rounds)-1]
	active := link.State == sessionwire.SubagentStateSpawned || link.State == sessionwire.SubagentStateRunning
	require.Equal(f.t, !active, current.endState.Valid, "current round open ⇔ link active (%s)", link.State)
	if current.endState.Valid && current.endState.String != string(link.State) {
		require.Equal(
			f.t,
			sessionwire.SubagentStateKilled,
			link.State,
			"only a kill may leave an earlier end on the round",
		)
		require.Equal(f.t, string(sessionwire.SubagentStateStopped), current.endState.String)
	}
	require.Equal(f.t, link.DeliveredAt != 0, current.deliveredAt.Valid, "round delivered ⇔ link delivered")
}

func (f *roundsFixture) inboxID(session int64, key string) int64 {
	f.t.Helper()
	var id int64
	require.NoError(f.t, f.db.QueryRowContext(f.ctx,
		`SELECT id FROM session_inbox WHERE session_id = ? AND delivery_key = ?`, session, key).Scan(&id))
	return id
}

func (f *roundsFixture) firstInput(session int64) int64 {
	f.t.Helper()
	var id int64
	require.NoError(f.t, f.db.QueryRowContext(f.ctx,
		`SELECT MIN(id) FROM session_inbox WHERE session_id = ?`, session).Scan(&id))
	return id
}

func TestRounds_SpawnRecordsCallAndInitialInput(t *testing.T) {
	f := newRoundsFixture(t)
	before := time.Now().UnixMilli()
	call := f.callMessage(f.parent, "task", "call-fg")
	child := f.spawn(f.parent, "call-fg", true)

	round := f.last(child)
	assert.EqualValues(t, 1, round.seq)
	assert.Equal(t, "spawn", round.kind)
	assert.True(t, round.blocking)
	assert.GreaterOrEqual(t, round.startedAt.Int64, before)
	assert.Equal(t, f.firstInput(child), round.startInput.Int64, "the initial input opens round 1")
	assert.Equal(t, call, round.fromMessage.Int64, "the parent's message carrying the task call")
	assert.False(t, round.endState.Valid)

	background := f.spawn(f.parent, "call-unmatched", false)
	unmatched := f.last(background)
	assert.False(t, unmatched.blocking)
	assert.False(t, unmatched.fromMessage.Valid, "an unmatched call is left unknown, never guessed")
}

func TestRounds_NestedSpawnPointsAtTheSubagentCaller(t *testing.T) {
	f := newRoundsFixture(t)
	f.callMessage(f.parent, "task", "outer")
	child := f.spawn(f.parent, "outer", false)
	call := f.callMessage(child, "task", "inner")
	grandchild, err := f.links.Create(f.ctx, Create{
		ProjectID: f.project, ParentID: child, RootID: f.parent, Model: "m",
		TaskCallID: "inner", Blocking: true, State: sessionwire.SubagentStateSpawned, InitialInput: "nested", Depth: 2,
	})
	require.NoError(t, err)

	round := f.last(grandchild)
	assert.Equal(t, call, round.fromMessage.Int64, "the call lives in the subagent's own transcript")
	f.requireAgreement(grandchild)
}

func TestRounds_ForegroundRoundEndsAndDelivers(t *testing.T) {
	f := newRoundsFixture(t)
	f.callMessage(f.parent, "task", "fg")
	child := f.spawn(f.parent, "fg", true)
	f.commitAnswer(child)

	f.finalize(child, false)
	ended := f.last(child)
	assert.Equal(t, "completed", ended.endState.String)
	assert.Equal(t, "completed", ended.outcome)
	assert.False(t, ended.deliveredAt.Valid)

	f.deliver(child)
	delivered := f.last(child)
	assert.True(t, delivered.deliveredAt.Valid)
	assert.Equal(t, f.inboxID(f.parent, "task:"+strconv.FormatInt(child, 10)+":1"), delivered.deliveredInput.Int64,
		"the parent's tool-result input")

	f.deliver(child)
	assert.Equal(t, delivered, f.last(child), "a repeated delivery changes nothing")
}

func TestRounds_FollowUpsOpenLaterRounds(t *testing.T) {
	f := newRoundsFixture(t)
	f.callMessage(f.parent, "task", "bg")
	child := f.spawn(f.parent, "bg", false)
	f.commitAnswer(child)
	f.finalize(child, false)
	f.deliver(child)
	assert.Equal(
		t,
		f.inboxID(f.parent, "subagent:"+strconv.FormatInt(child, 10)+":1"),
		f.last(child).deliveredInput.Int64,
	)

	send := f.callMessage(f.parent, "send_to_subagent", "send-1")
	opening := f.followUp(child, f.parent, "send-1", "more please")
	later := f.followUp(child, f.parent, "send-2", "and this")
	rearmed, err := f.links.Rearm(f.ctx, child)
	require.NoError(t, err)
	require.True(t, rearmed)
	f.requireAgreement(child)

	second := f.last(child)
	assert.EqualValues(t, 2, second.seq)
	assert.Equal(t, "follow_up", second.kind)
	assert.False(t, second.blocking, "every round after the first is background")
	assert.Equal(t, opening, second.startInput.Int64, "the earliest pending input opens the round, not a later one")
	assert.NotEqual(t, later, second.startInput.Int64)
	assert.Equal(t, send, second.fromMessage.Int64, "the caller's send_to_subagent message")

	f.finalize(child, true)
	assert.Equal(t, "error", f.last(child).endState.String)
	f.deliver(child)

	// An errored child reopens only for user or agent input; an earlier process wake cannot open it.
	f.enqueue(child, sessionwire.InputSourceProcess, "process done")
	legacy := f.enqueue(child, sessionwire.InputSourceAgent, "queued before the upgrade")
	rearmed, err = f.links.Rearm(f.ctx, child)
	require.NoError(t, err)
	require.True(t, rearmed)
	third := f.last(child)
	assert.EqualValues(t, 3, third.seq)
	assert.Equal(t, "follow_up", third.kind)
	assert.Equal(t, legacy, third.startInput.Int64)
	assert.False(t, third.fromMessage.Valid, "a follow-up without caller attributes has no anchor")
	f.requireAgreement(child)
}

func TestRounds_StopEndsTheRoundAndResumeOpensTheNext(t *testing.T) {
	f := newRoundsFixture(t)
	child := f.spawn(f.parent, "stop", false)
	f.acceptPending(child)

	require.NoError(t, f.links.MarkLinkStopped(f.ctx, child))
	f.requireAgreement(child)
	stopped := f.last(child)
	assert.Equal(t, "stopped", stopped.endState.String)
	assert.Empty(t, stopped.outcome)
	assert.False(t, stopped.deliveredAt.Valid, "a stopped round delivers nothing")

	require.NoError(t, f.links.MarkLinkStopped(f.ctx, child))
	assert.Equal(t, stopped, f.last(child), "stopping a stopped link is a no-op")

	wake := f.enqueue(child, sessionwire.InputSourceProcess, "process done")
	require.NoError(t, f.links.Resume(f.ctx, child))
	f.requireAgreement(child)
	resumed := f.last(child)
	assert.EqualValues(t, 2, resumed.seq)
	assert.Equal(t, "wake", resumed.kind, "the child's own background work reopened it")
	assert.Equal(t, wake, resumed.startInput.Int64)
	assert.False(t, resumed.fromMessage.Valid)
}

func TestRounds_KillEndsOnlyAnOpenRound(t *testing.T) {
	f := newRoundsFixture(t)
	open := f.spawn(f.parent, "open", false)
	require.NoError(t, f.links.Kill(f.ctx, open))
	f.requireAgreement(open)
	killed := f.last(open)
	assert.Equal(t, "killed", killed.endState.String)
	assert.Equal(t, "killed", killed.outcome)
	assert.True(t, killed.endedAt.Valid)

	stopped := f.spawn(f.parent, "stopped", false)
	require.NoError(t, f.links.MarkLinkStopped(f.ctx, stopped))
	require.NoError(t, f.links.Kill(f.ctx, stopped))
	f.requireAgreement(stopped)
	assert.Equal(t, "stopped", f.last(stopped).endState.String, "a kill keeps the recorded stop")
}

func TestRounds_FailStartEndsTheRound(t *testing.T) {
	f := newRoundsFixture(t)
	child := f.spawn(f.parent, "fg", true)
	failed, err := f.links.FailStart(f.ctx, child, "no capacity")
	require.NoError(t, err)
	require.NotNil(t, failed)
	f.requireAgreement(child)
	round := f.last(child)
	assert.Equal(t, "error", round.endState.String)
	assert.Equal(t, "error", round.outcome)
}

func TestRounds_SuppressedDeliveryRecordsNoInput(t *testing.T) {
	f := newRoundsFixture(t)
	child := f.spawn(f.parent, "bg", false)
	f.commitAnswer(child)
	f.finalize(child, false)
	require.NoError(t, f.sessions.UpdateSessionStatus(f.ctx, f.parent, sessionwire.SessionStatusStopping))

	f.deliver(child)
	round := f.last(child)
	assert.True(t, round.deliveredAt.Valid, "the link is settled, so the round is too")
	assert.False(t, round.deliveredInput.Valid, "no result row reached the stopping parent")
}

// A transition whose round row is missing rolls back instead of letting the record drift from the link.
func TestRounds_MissingRoundFailsClosed(t *testing.T) {
	transitions := []struct {
		name    string
		prepare func(*roundsFixture, int64)
		run     func(*roundsFixture, int64) error
	}{
		{name: "Finalize", run: func(f *roundsFixture, child int64) error {
			f.acceptPending(child)
			_, err := f.links.Finalize(f.ctx, child, false)
			return err
		}},
		{name: "FailStart", run: func(f *roundsFixture, child int64) error {
			_, err := f.links.FailStart(f.ctx, child, "no capacity")
			return err
		}},
		{name: "MarkLinkStopped", run: func(f *roundsFixture, child int64) error {
			return f.links.MarkLinkStopped(f.ctx, child)
		}},
		{
			name:    "deliver",
			prepare: func(f *roundsFixture, child int64) { f.commitAnswer(child); f.finalize(child, false) },
			run: func(f *roundsFixture, child int64) error {
				link, err := f.links.GetLink(f.ctx, child)
				require.NoError(f.t, err)
				_, err = f.links.DeliverCompletion(f.ctx, *link, "result")
				return err
			},
		},
	}
	for _, tt := range transitions {
		t.Run(tt.name, func(t *testing.T) {
			f := newRoundsFixture(t)
			child := f.spawn(f.parent, "fg", true)
			if tt.prepare != nil {
				tt.prepare(f, child)
			}
			before, err := f.links.GetLink(f.ctx, child)
			require.NoError(t, err)
			_, err = f.db.ExecContext(f.ctx, `DELETE FROM subagent_rounds WHERE child_id = ?`, child)
			require.NoError(t, err)

			require.ErrorIs(t, tt.run(f, child), errRoundMissing)
			after, err := f.links.GetLink(f.ctx, child)
			require.NoError(t, err)
			assert.Equal(t, before, after, "the link change rolled back with the round write")
			var results int
			require.NoError(t, f.db.QueryRowContext(f.ctx,
				`SELECT COUNT(*) FROM session_inbox WHERE session_id = ?`, f.parent).Scan(&results))
			assert.Zero(t, results, "no result reached the parent")
		})
	}

	t.Run("Kill", func(t *testing.T) {
		f := newRoundsFixture(t)
		child := f.spawn(f.parent, "fg", true)
		_, err := f.db.ExecContext(f.ctx, `DELETE FROM subagent_rounds WHERE child_id = ?`, child)
		require.NoError(t, err)
		require.NoError(t, f.links.Kill(f.ctx, child), "a kill must always succeed")
		link, err := f.links.GetLink(f.ctx, child)
		require.NoError(t, err)
		assert.Equal(t, sessionwire.SubagentStateKilled, link.State)
	})
}

// A failing round write rolls back the link transition that carried it.
func TestRounds_FailedRoundWriteRollsBackTheTransition(t *testing.T) {
	transitions := []struct {
		name    string
		trigger string
		prepare func(*roundsFixture, int64)
		run     func(*roundsFixture, int64) error
	}{
		{
			name: "FailStart", trigger: "UPDATE",
			run: func(f *roundsFixture, child int64) error {
				_, err := f.links.FailStart(f.ctx, child, "opening refused")
				return err
			},
		},
		{
			name: "failed Finalize", trigger: "UPDATE",
			run: func(f *roundsFixture, child int64) error {
				_, err := f.links.Finalize(f.ctx, child, true)
				return err
			},
		},
		{
			name: "Finalize", trigger: "UPDATE",
			prepare: func(f *roundsFixture, child int64) { f.acceptPending(child) },
			run: func(f *roundsFixture, child int64) error {
				_, err := f.links.Finalize(f.ctx, child, false)
				return err
			},
		},
		{
			name: "Rearm", trigger: "INSERT",
			prepare: func(f *roundsFixture, child int64) {
				f.finalize(child, false)
				f.deliver(child)
				f.followUp(child, f.parent, "send", "again")
			},
			run: func(f *roundsFixture, child int64) error {
				_, err := f.links.Rearm(f.ctx, child)
				return err
			},
		},
		{
			name: "Resume", trigger: "INSERT",
			prepare: func(f *roundsFixture, child int64) {
				require.NoError(f.t, f.links.MarkLinkStopped(f.ctx, child))
				f.followUp(child, f.parent, "send", "again")
			},
			run: func(f *roundsFixture, child int64) error { return f.links.Resume(f.ctx, child) },
		},
	}
	for _, tt := range transitions {
		t.Run(tt.name, func(t *testing.T) {
			f := newRoundsFixture(t)
			child := f.spawn(f.parent, "bg", false)
			f.commitAnswer(child)
			if tt.prepare != nil {
				tt.prepare(f, child)
			}
			before, err := f.links.GetLink(f.ctx, child)
			require.NoError(t, err)
			pending, err := f.sessions.ListPending(f.ctx, child)
			require.NoError(t, err)
			record, err := f.sessions.GetSession(f.ctx, child)
			require.NoError(t, err)
			rounds := f.rounds(child)
			_, err = f.db.ExecContext(f.ctx, `CREATE TEMP TRIGGER reject_round BEFORE `+tt.trigger+
				` ON subagent_rounds BEGIN SELECT RAISE(ABORT, 'injected'); END`)
			require.NoError(t, err)

			require.ErrorContains(t, tt.run(f, child), "injected")
			after, err := f.links.GetLink(f.ctx, child)
			require.NoError(t, err)
			assert.Equal(t, before, after, "the link change rolled back with the round write")
			assert.Equal(t, rounds, f.rounds(child))
			afterPending, err := f.sessions.ListPending(f.ctx, child)
			require.NoError(t, err)
			assert.Equal(t, pending, afterPending, "message cancellation rolls back with the round")
			afterRecord, err := f.sessions.GetSession(f.ctx, child)
			require.NoError(t, err)
			assert.Equal(t, record.Status, afterRecord.Status)
		})
	}

	t.Run("Create", func(t *testing.T) {
		f := newRoundsFixture(t)
		_, err := f.db.ExecContext(f.ctx, `CREATE TEMP TRIGGER reject_round BEFORE INSERT ON subagent_rounds
			BEGIN SELECT RAISE(ABORT, 'injected'); END`)
		require.NoError(t, err)
		_, err = f.links.Create(f.ctx, Create{
			ProjectID: f.project, ParentID: f.parent, RootID: f.parent, Model: "m",
			TaskCallID: "c", State: sessionwire.SubagentStateSpawned, InitialInput: "x",
		})
		require.ErrorContains(t, err, "injected")
		var links, children int
		require.NoError(t, f.db.QueryRowContext(f.ctx, `SELECT COUNT(*) FROM subagent_links`).Scan(&links))
		require.NoError(t, f.db.QueryRowContext(f.ctx,
			`SELECT COUNT(*) FROM sessions WHERE parent_id = ?`, f.parent).Scan(&children))
		assert.Zero(t, links)
		assert.Zero(t, children, "no child session survives a failed spawn")
	})
}
