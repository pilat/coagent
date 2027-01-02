package runstore

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/pipeline/pipelinetest"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestStopRun_LeavesAnAppsLaterPendingMessageAlone(t *testing.T) {
	t.Parallel()
	checkLaterAppMessage(t, sessionwire.InputStatePending)
}

func TestStopRun_LeavesAnAppsLaterAcceptedMessageAlone(t *testing.T) {
	t.Parallel()
	checkLaterAppMessage(t, sessionwire.InputStateAccepted)
}

func TestStopRun_AHandledAppStopKeepsItsUnfinishedStop(t *testing.T) {
	t.Parallel()
	f, id, first := stoppedRunForAppInput(t)
	_, err := f.store.RunAgain(t.Context(), id, "A", 0)
	require.NoError(t, err)
	second := f.execution(id, "A").SessionID
	stopped, err := f.store.StopRun(t.Context(), id)
	require.NoError(t, err)
	assert.Equal(t, []int64{first, second}, stopped.Sessions, "a handled app command is not new work")
}

func checkLaterAppMessage(t *testing.T, state sessionwire.InputState) {
	t.Helper()
	f, id, first := stoppedRunForAppInput(t)
	input, err := f.sessions.Enqueue(t.Context(), sessionstore.Input{
		SessionID: first, Source: sessionwire.InputSourceAgent, Content: "new work from the app",
		Attributes: map[string]any{
			sessionwire.InputAttributeSenderApp: "client", sessionwire.InputAttributeSenderName: "app client",
		},
	})
	require.NoError(t, err)
	if state == sessionwire.InputStateAccepted {
		_, err = f.sessions.Commit(t.Context(), sessionwire.Commit{
			SessionID: first,
			Accept: []sessionwire.Accept{{
				InputID: input.Input.ID, State: state, Content: "new work from the app", LinkRef: -1, ModelBound: true,
			}},
		})
		require.NoError(t, err)
	}
	assertAppInput(t, f, input.Input.ID, sessionwire.InputSourceAgent, state)
	record, err := f.sessions.GetSession(t.Context(), first)
	require.NoError(t, err)
	assert.Equal(t, sessionwire.SessionStatusActive, record.Status, "the app's message reactivates the old session")
	_, err = f.store.RunAgain(t.Context(), id, "A", 0)
	require.NoError(t, err)
	second := f.execution(id, "A").SessionID
	stopped, err := f.store.StopRun(t.Context(), id)
	require.NoError(t, err)
	assert.Equal(t, []int64{second}, stopped.Sessions, "the old session is carrying the app's later work")
}

func stoppedRunForAppInput(t *testing.T) (*fixture, int64, int64) {
	t.Helper()
	f := newFixture(t)
	id := f.start(f.save(pipelinetest.Connected("A", ">A")), nil)
	session := f.execution(id, "A").SessionID
	stopped, err := f.store.StopRun(t.Context(), id)
	require.NoError(t, err)
	require.Equal(t, []int64{session}, stopped.Sessions)
	f.completeAppStop(session)
	return f, id, session
}

func (f *fixture) completeAppStop(session int64) {
	f.t.Helper()
	input, err := f.sessions.Enqueue(f.t.Context(), sessionstore.Input{
		SessionID: session, Source: sessionwire.InputSourceUser, Content: "/stop",
		Attributes: map[string]any{
			sessionwire.InputAttributeSenderApp: "client", sessionwire.InputAttributeSenderName: "app client",
		},
	})
	require.NoError(f.t, err)
	_, err = f.sessions.BeginLifecycleInput(f.t.Context(), input.Input.ID, "stop", "Session stopping")
	require.NoError(f.t, err)
	_, err = f.sessions.CancelPendingInputsForStop(f.t.Context(), []int64{session}, "stop")
	require.NoError(f.t, err)
	_, err = f.sessions.CompleteExplicitStop(f.t.Context(), session, input.Input.ID, 0)
	require.NoError(f.t, err)
	assertAppInput(f.t, f, input.Input.ID, sessionwire.InputSourceUser, sessionwire.InputStateHandled)
}

func assertAppInput(
	t testing.TB,
	f *fixture,
	input int64,
	source sessionwire.InputSource,
	state sessionwire.InputState,
) {
	t.Helper()
	var storedSource sessionwire.InputSource
	var storedState sessionwire.InputState
	var app string
	var message int64
	require.NoError(t, f.db.QueryRowContext(t.Context(), `SELECT source, state,
		json_extract(attributes, '$.sender_app'), COALESCE(accepted_message_id, 0)
		FROM session_inbox WHERE id = ?`, input).Scan(&storedSource, &storedState, &app, &message))
	assert.Equal(t, source, storedSource)
	assert.Equal(t, state, storedState)
	assert.Equal(t, "client", app)
	if state == sessionwire.InputStateAccepted {
		assert.Positive(t, message)
	} else {
		assert.Zero(t, message)
	}
}
