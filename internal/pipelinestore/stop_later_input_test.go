package pipelinestore

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/pipeline/pipelinetest"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestStopRun_LeavesTheOperatorsLaterPendingInputAlone(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	id := f.start(f.save(pipelinetest.Connected("A", ">A")), nil)
	session := f.execution(id, "A").SessionID
	stopped, err := f.store.StopRun(t.Context(), id)
	require.NoError(t, err)
	require.Equal(t, []int64{session}, stopped.Sessions)
	input, err := f.sessions.Enqueue(t.Context(), sessionstore.Input{
		SessionID: session, Source: sessionwire.InputSourceUser, Content: "a later question",
	})
	require.NoError(t, err)
	require.Equal(t, sessionwire.InputStatePending, input.Input.State)
	stopped, err = f.store.StopRun(t.Context(), id)
	require.NoError(t, err)
	assert.Empty(t, stopped.Sessions, "a pending question is the operator's next turn")
}

func TestStopRun_StillStopsAfterAnOnlyHandledCommand(t *testing.T) {
	t.Parallel()
	for _, command := range []string{"/stop", "/status"} {
		t.Run(command, func(t *testing.T) {
			f := newFixture(t)
			id := f.start(f.save(pipelinetest.Connected("A", ">A")), nil)
			session := f.execution(id, "A").SessionID
			_, err := f.store.StopRun(t.Context(), id)
			require.NoError(t, err)
			input, err := f.sessions.Enqueue(t.Context(), sessionstore.Input{
				SessionID: session, Source: sessionwire.InputSourceUser, Content: command,
			})
			require.NoError(t, err)
			_, err = f.sessions.Commit(t.Context(), sessionwire.Commit{
				SessionID: session, Mode: sessionwire.CommitLifecycle,
				Accept: []sessionwire.Accept{
					{
						InputID: input.Input.ID,
						State:   sessionwire.InputStateHandled,
						Reason:  "command handled",
						LinkRef: -1,
					},
				},
			})
			require.NoError(t, err)
			stopped, err := f.store.StopRun(t.Context(), id)
			require.NoError(t, err)
			assert.Equal(t, []int64{session}, stopped.Sessions, "a handled command is no new conversation")
		})
	}
}
