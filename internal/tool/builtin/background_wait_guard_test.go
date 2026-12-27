package builtin

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/subagent"
	"github.com/pilat/coagent/internal/transcript"
)

func TestBackgroundWaitGuardRejectsSleepUntilCompletionDelivered(t *testing.T) {
	f := newLedgerFixture(t.Context(), t)
	sessions := f.sessions
	parent := f.rootID
	children := subagent.NewStore(f.db, sessions)
	childID, err := children.Create(t.Context(), subagent.Create{
		ProjectID:  f.projectID,
		ParentID:   parent,
		RootID:     parent,
		Model:      "model",
		TaskCallID: "task-1",
		State:      sessionwire.SubagentStateRunning,
	})
	require.NoError(t, err)
	guarded := NewSleepTool(f.ledgers, NewWaitGuard(f.ledgers, parent), parent)
	_, err = guarded.Execute(t.Context(), json.RawMessage(`{"duration":"20ms"}`))
	require.ErrorContains(t, err, "result arrives automatically in a later turn")

	_, err = guarded.Execute(t.Context(), nil)
	require.Error(t, err)
	require.ErrorContains(t, err, "result arrives automatically in a later turn")
	require.ErrorContains(t, err, "end the response")
	schedules, err := f.ledgers.ListSchedules(t.Context(), parent)
	require.NoError(t, err)
	assert.Empty(t, schedules, "the sleep side effect must not be staged")

	_, err = sessions.Commit(t.Context(), sessionwire.Commit{
		SessionID: childID,
		Messages: []*transcript.Message{{
			Role:       "assistant",
			Content:    "done",
			FinishType: "stop",
		}},
	})
	require.NoError(t, err)
	link, err := children.Finalize(t.Context(), childID, false)
	require.NoError(t, err)
	delivered, err := subagent.NewStore(f.db, sessions).DeliverBackgroundCompletion(t.Context(), *link, 1)
	require.NoError(t, err)
	require.True(t, delivered)
	result, err := guarded.Execute(t.Context(), json.RawMessage(`{"duration":"20ms"}`))
	require.NoError(t, err)
	assert.Equal(t, "Sleep completed (20ms).", result.Output)
	schedules, err = f.ledgers.ListSchedules(t.Context(), parent)
	require.NoError(t, err)
	assert.Empty(t, schedules)
}
