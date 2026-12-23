package daemon

import (
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/agent"
	"github.com/pilat/coagent/internal/budget"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestScenario_AParkGoesOnWhenItsAgentIsLost(t *testing.T) {
	h := newHarness(t, harnessOptions{respond: endingLossReplies})
	_, registered := decorateEndingLoss(h)
	collector := h.collect()
	root := h.send("work until its budget fires", nil)
	waitForScenarioSignal(t, registered, "budgeted run's command registered")
	fireHandoffBudget(t, h, root)
	h.mgr.startPark(root)
	h.waitUntil("park waits for the live runner", func() bool { return h.mgr.parks.active(root) })
	assert.True(t, h.mgr.HasActiveLoop(root))
	h.loseAgent(root)
	h.waitUntil("lost runner releases the budget park", func() bool {
		return h.session(root).Status == sessionwire.SessionStatusStopped && !h.mgr.parks.active(root) &&
			!h.mgr.processRecoveryPending(root) && !h.mgr.HasActiveLoop(root)
	})
	record, err := h.store.Get(h.ctx, root)
	require.NoError(t, err)
	assert.Equal(t, budget.Fired, record.State)
	assert.Empty(t, lastAssistantTextDTO(h.messages(root)))
	assert.Equal(t, 1, h.countOutbox(root, func(content string) bool { return content == "checkpoint" }))
	assert.Zero(t, recoveryErrorCount(collector, root))
	assert.Empty(t, lossErrorRows(h, root))
	h.reply(root, "later input", "later answer")
}

func TestScenario_ALossWhileTheDaemonEndsStartsNothing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "executions")
	command := "echo once >> '" + path + "'; sleep 60"
	h := newHarness(t, harnessOptions{respond: func(_ string, messages []llmwire.Message) *llmwire.Response {
		if hasToolResultFor(messages, "bash") {
			return textReply("boot settled the lost turn")
		}
		return callReply("shutdown-loss-bash", "bash", mustQuoteCommand(command))
	}})
	var launched atomic.Int64
	h.agentConnections.observe = func(agent.Server, string) { launched.Add(1) }
	root := h.createRoot(nil)
	lifecycleInput(h.ctx, t, h.mgr, root, "work before the daemon ends")
	require.NoError(t, h.mgr.start(h.ctx, root))
	h.waitUntil("command wrote its one line", func() bool {
		data, err := os.ReadFile(path)
		return err == nil && string(data) == "once\n"
	})
	ending := make(chan struct{})
	h.mgr.ending = ending
	close(ending)
	gone := captureLostAgent(h, root)
	h.waitUntil("lost runner releases admission", func() bool { return !h.mgr.HasActiveLoop(root) })
	h.mgr.life.wait()
	synctest.Test(t, func(t *testing.T) {
		// The worker's cancellation channel belongs to this bubble.
		defer h.shutdown()
		h.mgr.agentLost(root, gone)
		synctest.Wait()
		h.mgr.life.wait()
		assert.Equal(t, int64(1), launched.Load())
		assert.True(t, h.mgr.processRecoveryPending(root))
		assert.Nil(t, h.treeAgent(root))
		assert.Empty(t, lossErrorRows(h, root))
	})
	second := h.restart(nil)
	require.NoError(t, second.mgr.Start(second.ctx))
	second.waitAnswer(root, "boot settled the lost turn")
	assert.Equal(t, interruptedCallNotice, lastToolResultContent(second.messages(root), "bash"))
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "once\n", string(data))
}

func TestScenario_BootRecoversItsTreesTogether(t *testing.T) {
	first := newHarness(t, harnessOptions{respond: trivialRespond})
	rootA := first.createRoot(nil)
	rootB := first.createRoot(nil)
	processA := plantRecoveryProcess(t, first, rootA, "first concurrent recovery", false)
	processB := plantRecoveryProcess(t, first, rootB, "second concurrent recovery", false)
	second := first.restart(nil)
	entered := make(chan struct{}, 2)
	release := make(chan struct{})
	t.Cleanup(func() { closeOnce(release) })
	second.decorateAgent = func(server agent.Server) agent.Server {
		return &recoveryGateAgent{
			Server: server,
			gate: &recoveryAnswerGate{
				requests:  make(map[uint64]bool),
				skipped:   true,
				entered:   entered,
				release:   release,
				cancelled: make(chan struct{}),
			},
		}
	}
	collector := second.collect()
	booted := make(chan error, 1)
	go func() { booted <- second.mgr.Start(second.ctx) }()
	waitForScenarioSignal(t, entered, "first tree's recovery answer held")
	waitForScenarioSignal(t, entered, "second tree's recovery answer held at the same time")
	for _, root := range []int64{rootA, rootB} {
		assert.True(t, second.mgr.processRecoveryPending(root))
		assert.False(t, second.mgr.HasActiveLoop(root))
	}
	closeOnce(release)
	require.NoError(t, receiveEndingLoss(t, booted))
	for _, process := range []sessionwire.Process{processA, processB} {
		second.waitProcess(process.ID, sessionwire.ProcessStateInterrupted)
		second.waitAnswer(process.RootSessionID, "done")
		assertRecoveryInputs(t, second, process.ID, 1)
		assert.False(t, second.mgr.processRecoveryPending(process.RootSessionID))
		assert.Zero(t, recoveryErrorCount(collector, process.RootSessionID))
	}
}
