package daemon

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestHarnessScenario_StopRunLeavesTheOperatorsLaterPendingTurnAlone(t *testing.T) {
	respond, entered := blockedRespond(t)
	h := newHarness(t, harnessOptions{respond: func(system string, messages []llmwire.Message) *llmwire.Response {
		if hasUserContaining(messages, "a question of mine") {
			return textReply("done")
		}
		return respond(system, messages)
	}})
	id := h.startRun(onlyAsk("ask"), nil)
	waitForScenarioSignal(t, entered, "model call")
	require.NoError(t, h.mgr.StopRun(h.ctx, id, ""))
	session := h.execution(id, "Ask").SessionID
	h.waitWalk("stopped runner is gone", func() bool {
		return h.session(session).Status == sessionwire.SessionStatusStopped && !h.mgr.HasActiveLoop(session)
	})
	release := holdRunnerCapacity(t, h)
	h.say(session, "a question of mine")
	h.waitUntil("question waits for capacity", func() bool { return h.mgr.WaitingForAdmission(session) })
	require.NoError(t, h.mgr.StopRun(h.ctx, id, ""))
	pending, err := h.store.ListPending(h.ctx, session)
	require.NoError(t, err)
	require.Len(t, pending, 1, "repeating StopRun must keep the queued question")
	assert.Equal(t, "a question of mine", pending[0].RawContent)
	release()
	h.mgr.drain(h.ctx)
	h.waitAnswer(session, "done")
	assert.Equal(t, controllerapi.RunStopped, h.runDetails(id).Run.State)
}

func holdRunnerCapacity(t *testing.T, h *harness) func() {
	t.Helper()
	held := 0
	release := func() {
		for held > 0 {
			h.mgr.runners.release(false, 0)
			held--
		}
	}
	t.Cleanup(release)
	for range maxTotal {
		require.True(t, h.mgr.runners.tryAdmit(false, 0))
		held++
	}

	return release
}
