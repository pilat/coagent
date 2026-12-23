package daemon

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/agent"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestScenario_AMessageDuringALossRunsAfterTheSweep(t *testing.T) {
	h := newHarness(t, harnessOptions{respond: func(_ string, messages []llmwire.Message) *llmwire.Response {
		assert.True(t, hasUserContaining(messages, "message during recovery"))
		return textReply("message ran after recovery")
	}})
	h.startInboxWake()
	root := h.createRoot(nil)
	process := startScenarioProcess(t, h, root, root, "sleep 60")
	gate := &recoveryAnswerGate{
		requests:  make(map[uint64]bool),
		skipped:   true,
		entered:   make(chan struct{}, 1),
		release:   make(chan struct{}),
		cancelled: make(chan struct{}),
	}
	t.Cleanup(func() { closeOnce(gate.release) })
	h.decorateAgent = func(server agent.Server) agent.Server {
		return &recoveryGateAgent{
			Server: server,
			gate:   gate,
		}
	}
	h.loseAgent(root)
	waitForScenarioSignal(t, gate.entered, "replacement's process confirmation is held")
	sendRecoveryInput(t, h, root, "message during recovery")
	assert.False(t, h.mgr.HasActiveLoop(root))
	assert.Empty(t, h.messages(root))
	assert.True(t, h.mgr.processRecoveryPending(root))
	pending, err := h.store.ListPending(h.ctx, root)
	require.NoError(t, err)
	require.Len(t, pending, 1)
	assert.Equal(t, sessionwire.InputSourceUser, pending[0].Source)
	closeOnce(gate.release)
	h.waitAnswer(root, "message ran after recovery")
	h.waitProcess(process.ID, sessionwire.ProcessStateInterrupted)
	assert.Equal(t, 1, h.processInputs(process.ID))
}
