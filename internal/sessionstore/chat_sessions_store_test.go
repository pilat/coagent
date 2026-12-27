package sessionstore

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/sessionwire"
)

func TestChatSessions_ScheduledRoots(t *testing.T) {
	t.Parallel()
	store, db, project := newTestStore(t)
	cron := chatTestRoot(t, store, project)
	once := chatTestRoot(t, store, project)
	sleep := chatTestRoot(t, store, project)
	for _, id := range []int64{cron.ID} {
		_, err := db.ExecContext(
			t.Context(),
			`INSERT INTO schedules(session_id,cron_expr,input_message) VALUES (?, '0 9 * * *', '')`,
			id,
		)
		require.NoError(t, err)
	}
	for id, meta := range map[int64]string{once.ID: `{}`, sleep.ID: `{"tool_call_id":"sleep-call"}`} {
		_, err := db.ExecContext(
			t.Context(),
			`INSERT INTO schedules(session_id,one_shot_at,metadata,input_message) VALUES (?,?,?,'')`,
			id,
			time.Now().Add(time.Hour),
			meta,
		)
		require.NoError(t, err)
	}
	entries, err := store.ChatSessions(t.Context())
	require.NoError(t, err)
	require.Len(t, entries, 3)
	for _, entry := range entries {
		assert.Equal(t, entry.ID != sleep.ID, entry.Scheduled)
	}
}

func TestChatSessions_LiveOwnedRootsInActivityOrder(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	store, db, project := newTestStore(t)
	old, _, err := store.CreateRoot(ctx, RootCreate{
		ProjectID: project, Model: "model", Attributes: map[string]any{},
		Name: "test", WorkDir: "/project",
	})
	require.NoError(t, err)
	root, _, err := store.ReplaceRoot(ctx, old.ID, "test", "/project")
	require.NoError(t, err)
	chatTestOutput(t, store, root.ID, "first answer")
	chatTestOutput(t, store, root.ID, "latest answer\nsecond line")
	stopped := chatTestRoot(t, store, project)
	require.NoError(t, store.UpdateSessionStatus(ctx, stopped.ID, sessionwire.SessionStatusStopped))
	killed := chatTestRoot(t, store, project)
	chatTestOutput(t, store, killed.ID, "killed answer")
	_, err = store.MarkSessionKilledWithOutput(ctx, killed.ID, 0)
	require.NoError(t, err)
	child, err := store.CreateSubagentSession(ctx, project, root.ID, root.ID, "general", "model", "")
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `UPDATE sessions SET attributes = '{}' WHERE id = ?`, child)
	require.NoError(t, err)

	sessions, err := store.ChatSessions(ctx)
	require.NoError(t, err)
	require.Len(t, sessions, 2)
	byID := make(map[int64]ChatSession)
	for _, session := range sessions {
		byID[session.ID] = session
	}
	assert.Equal(t, root.ID, byID[root.ID].ID)
	assert.Equal(t, "test", byID[root.ID].Name)
	assert.False(t, byID[root.ID].Scheduled)
	assert.False(t, byID[root.ID].Activity.IsZero())
	require.Contains(t, byID, stopped.ID)
	assert.Equal(t, stopped.ID, sessions[0].ID)
}

// The asker is the sender of the newest pending or model-accepted sent input. Completion facts, outcome signals,
// call results, handled commands and cancelled input never take its place.
func TestChatSessions_LastAskIsTheNewestSentInput(t *testing.T) {
	orchestrator := map[string]any{
		sessionwire.InputAttributeSenderSessionID: 42,
		sessionwire.InputAttributeSenderName:      "test · lead",
	}
	app := map[string]any{sessionwire.InputAttributeSenderApp: "bot"}
	signal := map[string]any{
		sessionwire.InputAttributeSignalTargetID: 7,
		sessionwire.InputAttributeSignalNotice:   "🔔 #7 test answered",
	}
	call := map[string]any{"call_id": "c", "tool_id": "task"}
	type step struct {
		source sessionwire.InputSource
		attrs  map[string]any
		state  sessionwire.InputState
	}
	for _, tt := range []struct {
		name  string
		steps []step
		want  *SessionInput
	}{
		{name: "no input"},
		{name: "human", steps: []step{{sessionwire.InputSourceUser, nil, sessionwire.InputStateAccepted}}, want: &SessionInput{Source: "user"}},
		{name: "orchestrator, then host facts", steps: []step{
			{sessionwire.InputSourceAgent, orchestrator, sessionwire.InputStateAccepted},
			{sessionwire.InputSourceProcess, nil, sessionwire.InputStateAccepted},
			{sessionwire.InputSourceSubagent, signal, sessionwire.InputStateAccepted},
			{sessionwire.InputSourceCallResult, call, sessionwire.InputStatePending},
		}, want: &SessionInput{Source: "agent", SenderSessionID: 42}},
		{name: "queued app message after a human one", steps: []step{
			{sessionwire.InputSourceUser, nil, sessionwire.InputStateAccepted},
			{sessionwire.InputSourceAgent, app, sessionwire.InputStatePending},
		}, want: &SessionInput{Source: "agent", SenderApp: "bot"}},
		{
			name: "scheduled turn", steps: []step{{sessionwire.InputSourceSchedule, nil, sessionwire.InputStateAccepted}},
			want: &SessionInput{Source: "schedule"},
		},
		{name: "handled command and cancelled message after an orchestrator", steps: []step{
			{sessionwire.InputSourceAgent, orchestrator, sessionwire.InputStateAccepted},
			{sessionwire.InputSourceUser, nil, sessionwire.InputStateHandled},
			{sessionwire.InputSourceUser, nil, sessionwire.InputStateCancelled},
		}, want: &SessionInput{Source: "agent", SenderSessionID: 42}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			ctx := t.Context()
			store, _, project := newTestStore(t)
			root := chatTestRoot(t, store, project)
			for _, step := range tt.steps {
				input, err := enqueueFact(ctx, store, root.ID, step.source, "input", step.attrs)
				require.NoError(t, err)
				if step.state == sessionwire.InputStatePending {
					continue
				}
				_, err = store.Commit(ctx, sessionwire.Commit{SessionID: root.ID, Accept: []sessionwire.Accept{{
					InputID: input.ID, State: step.state, Content: "input", Reason: "resolved", LinkRef: -1,
					ModelBound: step.state == sessionwire.InputStateAccepted,
				}}})
				require.NoError(t, err)
			}
			sessions, err := store.ChatSessions(ctx)
			require.NoError(t, err)
			require.Len(t, sessions, 1)
			assert.Equal(t, tt.want, sessions[0].LastAsk)
		})
	}
}

func TestChatSessions_SessionTitle(t *testing.T) {
	t.Parallel()
	store, _, project := newTestStore(t)
	root := chatTestRoot(t, store, project)
	require.NoError(t, store.SetSessionTitle(t.Context(), root.ID, "fix login 500"))
	sessions, err := store.ChatSessions(t.Context())
	require.NoError(t, err)
	require.Len(t, sessions, 1)
	assert.Equal(t, "test · fix login 500", sessions[0].Name)
}
