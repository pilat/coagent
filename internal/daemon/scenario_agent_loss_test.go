package daemon

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestScenario_ALostAgentsTurnGoesOn(t *testing.T) {
	path := filepath.Join(t.TempDir(), "executions")
	command := "echo once >> '" + path + "'; sleep 60"
	h := newHarness(t, harnessOptions{respond: func(_ string, messages []llmwire.Message) *llmwire.Response {
		if hasToolResultFor(messages, "bash") {
			return textReply("the interrupted turn continued")
		}
		return callReply("lost-bash", "bash", `{"command":`+mustQuoteJSON(command)+`}`)
	}})
	root := h.send("run once", nil)
	h.waitUntil("command wrote its line", func() bool {
		data, err := os.ReadFile(path)
		return err == nil && len(data) > 0
	})
	h.loseAgent(root)
	timer := time.NewTimer(10 * time.Second)
	defer timer.Stop()
	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()
	for lastAssistantTextDTO(h.messages(root)) != "the interrupted turn continued" || h.mgr.HasActiveLoop(root) {
		data, err := os.ReadFile(path)
		require.NoError(t, err)
		require.Equal(t, "once\n", string(data), "a lost call must never be executed twice")
		select {
		case <-tick.C:
		case <-timer.C:
			t.Fatal("lost agent's turn did not continue within 10 seconds")
		}
	}
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, "once\n", string(data))
	require.Equal(t, interruptedCallNotice, lastToolResultContent(h.messages(root), "bash"))
}

func TestScenario_ALostAgentsProcessesAreInterruptedOnce(t *testing.T) {
	h := newHarness(t, harnessOptions{respond: trivialRespond})
	h.startInboxWake()
	root := h.createRoot(nil)
	process := startScenarioProcess(t, h, root, root, "sleep 60")
	previous := h.treeAgent(root)
	collector := h.collect()
	h.loseAgent(root)
	collector.waitIdleAfter(root, "done")
	final := h.waitProcess(process.ID, sessionwire.ProcessStateInterrupted)
	assert.Equal(t, sessionwire.ProcessIntentNone, final.HostIntent)
	assert.Equal(t, 1, h.processInputs(process.ID))
	assert.True(t, hasUserContaining(
		h.messages(root),
		"state: interrupted\nreason: the coagent daemon or the agent process of this session stopped while it was running",
	))
	assert.NotSame(t, previous, h.treeAgent(root))
	h.agentConnections.mu.Lock()
	assert.Len(t, h.agentConnections.byToken, 2)
	h.agentConnections.mu.Unlock()
	assert.Zero(t, recoveryErrorCount(collector, root))
	assert.Equal(t, 1, countPublishedMessage(collector.snapshot(), root, "done"))
}

func TestScenario_ALostIdleAgentIsNotReplaced(t *testing.T) {
	h := newHarness(t, harnessOptions{respond: trivialRespond})
	// The inbox worker stays off so recovery can be joined before asserting that no replacement started.
	root := h.createRoot(nil)
	lifecycleInput(h.ctx, t, h.mgr, root, "finish the turn")
	require.NoError(t, h.mgr.start(h.ctx, root))
	h.waitAnswer(root, "done")
	h.mgr.life.wait()
	previous := h.treeAgent(root)
	h.loseAgent(root)
	waitForScenarioSignal(t, previous.gone, "idle agent is gone")
	h.mgr.life.wait()
	h.waitUntil("idle tree is settled without a replacement", func() bool {
		return !h.mgr.processRecoveryPending(root)
	})
	assert.Nil(t, h.treeAgent(root))
	assert.False(t, h.mgr.HasActiveLoop(root))
	h.agentConnections.mu.Lock()
	assert.Len(t, h.agentConnections.byToken, 1)
	h.agentConnections.mu.Unlock()
	h.reply(root, "the next turn", "done")
	h.agentConnections.mu.Lock()
	assert.Len(t, h.agentConnections.byToken, 2)
	h.agentConnections.mu.Unlock()
}

func TestScenario_AnotherTreeNoticesNothing(t *testing.T) {
	entered := make(chan struct{})
	release := make(chan struct{})
	h := newHarness(t, harnessOptions{respond: func(_ string, messages []llmwire.Message) *llmwire.Response {
		if hasUserContaining(messages, "unaffected tree") {
			closeOnce(entered)
			<-release
			return textReply("unaffected answer")
		}
		return textReply("recovered answer")
	}})
	t.Cleanup(func() { closeOnce(release) })
	collector := h.collect()
	first := h.createRoot(nil)
	process := startScenarioProcess(t, h, first, first, "sleep 60")
	second := h.send("unaffected tree", nil)
	waitForScenarioSignal(t, entered, "other tree is in its turn")
	otherAgent := h.treeAgent(second)
	h.loseAgent(first)
	collector.waitIdleAfter(first, "recovered answer")
	h.waitProcess(process.ID, sessionwire.ProcessStateInterrupted)
	assert.Same(t, otherAgent, h.treeAgent(second))
	assert.True(t, h.mgr.HasActiveLoop(second))
	assert.Zero(t, recoveryErrorCount(collector, second))
	closeOnce(release)
	collector.waitIdleAfter(second, "unaffected answer")
	assert.Equal(t, 1, countPublishedMessage(collector.snapshot(), second, "unaffected answer"))
	assert.NotContains(t, strings.Join(visibleEventMessages(collector.snapshot(), second), "\n"), "interrupted")
}
