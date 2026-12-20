package daemon

import (
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/budget"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/transcript"
)

func TestScenario_ABootBudgetKeepsItsStoppedCallText(t *testing.T) {
	var calls atomic.Int32
	first := newHarness(t, harnessOptions{respond: func(_ string, messages []llmwire.Message) *llmwire.Response {
		calls.Add(1)
		assert.Equal(t, "Stopped by user.", lastToolResultContent(messages, "read"))
		return textReply("the parked tree resumed")
	}})
	root := first.createRoot(nil)
	_, err := first.store.Commit(first.ctx, sessionwire.Commit{
		SessionID: root,
		Messages:  []*transcript.Message{storedAssistant(`[{"id":"expired-read","name":"read"}]`)},
	})
	require.NoError(t, err)
	duration := int64(60)
	_, err = first.store.Arm(first.ctx, budget.Mutation{
		RootSessionID:   root,
		InputID:         1,
		DurationSeconds: &duration,
		Receipt:         "Budget armed",
	})
	require.NoError(t, err)
	_, err = first.db.ExecContext(first.ctx,
		`UPDATE session_budgets SET armed_at = ? WHERE root_session_id = ?`,
		time.Now().UTC().Add(-time.Hour), root,
	)
	require.NoError(t, err)
	second := first.restart(nil)
	require.NoError(t, second.mgr.Start(second.ctx))
	assert.Equal(t, sessionwire.SessionStatusStopped, second.session(root).Status)
	assert.Equal(t, "Stopped by user.", lastToolResultContent(second.messages(root), "read"))
	assert.Equal(t, 1, countToolResultsFor(second.messages(root), "read"))
	record, err := second.store.Get(second.ctx, root)
	require.NoError(t, err)
	assert.Equal(t, budget.Fired, record.State)
	assert.Zero(t, calls.Load())
	second.reply(root, "resume after budget boot", "the parked tree resumed")
	assert.Positive(t, calls.Load())
}
