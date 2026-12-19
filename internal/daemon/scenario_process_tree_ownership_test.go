package daemon

import (
	"os"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/agent"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestScenario_AKillOfATreeWithoutAnAgentSettlesItsRows(t *testing.T) {
	h := newHarness(t, harnessOptions{respond: trivialRespond})
	root := h.createRoot(nil)
	process := plantRecoveryProcess(t, h, root, "ledger-only kill", false)
	require.NoError(t, os.Mkdir(process.OutputPath+".guard", 0o700))
	_, present := currentTreeAgent(h, root)
	require.False(t, present)
	h.say(root, "/kill")
	final := h.waitProcess(process.ID, sessionwire.ProcessStateCancelled)
	assert.Equal(t, sessionwire.ProcessIntentSessionKilled, final.HostIntent)
	assert.NotNil(t, h.session(root).KilledAt)
	_, present = currentTreeAgent(h, root)
	assert.False(t, present)
	h.agentConnections.mu.Lock()
	assert.Empty(t, h.agentConnections.byToken, "a ledger-only kill starts no agent")
	h.agentConnections.mu.Unlock()
	assert.Zero(t, h.processInputs(process.ID))
}

func TestScenario_AProcessOfOneTreeSurvivesTheStopOfAnother(t *testing.T) {
	h := newHarness(t, harnessOptions{respond: trivialRespond})
	first := h.createRoot(nil)
	second := h.createRoot(nil)
	firstProcess := startScenarioProcess(t, h, first, first, "echo $$; sleep 30")
	secondProcess := startScenarioProcess(t, h, second, second, "echo $$; sleep 30")
	firstPID := launchedCommandPID(t, h, firstProcess.OutputPath)
	secondPID := launchedCommandPID(t, h, secondProcess.OutputPath)
	h.say(first, "/stop")
	assert.True(t, launchedCommandGone(firstPID))
	assert.False(t, launchedCommandGone(secondPID))
	final := h.waitProcess(firstProcess.ID, sessionwire.ProcessStateCancelled)
	assert.Equal(t, sessionwire.ProcessIntentSessionStopped, final.HostIntent)
	h.waitProcess(secondProcess.ID, sessionwire.ProcessStateRunning)
	assert.Zero(t, h.processInputs(firstProcess.ID))
	h.say(second, "/stop")
	assert.True(t, launchedCommandGone(secondPID))
}

func TestScenario_AStopReachesAProcessOfADescendantThatYielded(t *testing.T) {
	retiring := make(chan struct{})
	release := make(chan struct{})
	t.Cleanup(func() { closeOnce(release) })

	var target atomic.Int64

	s := newHeldEndingScenario(t, true, func(server agent.Server) agent.Server {
		return &retirementAnswerGate{
			Server:  server,
			child:   &target,
			entered: retiring,
			release: release,
		}
	})
	target.Store(s.target)
	grandchild, err := s.mgr.Spawn(s.ctx, sessionwire.SubagentSpawn{
		ParentID:  s.target,
		AgentType: "general",
		Prompt:    "finish before stop",
		Blocking:  false,
	})
	require.NoError(t, err)
	s.waitDelivered(grandchild.ChildID)
	s.waitAnswer(grandchild.ChildID, "done")
	require.Equal(t, sessionwire.SubagentStateCompleted, s.link(grandchild.ChildID).State)
	stopped := s.stopChild()
	closeOnce(s.hold.release)
	waitForScenarioSignal(t, retiring, "first cancellation finished and target retirement answer is held")
	s.followUp(s.root, grandchild.ChildID, "HOLD_RESTART")
	waitForScenarioSignal(t, s.reopened, "finished descendant wakes during stop")
	process := startScenarioProcess(t, s.harness, grandchild.ChildID, s.root, "echo $$; sleep 30")
	pid := launchedCommandPID(t, s.harness, process.OutputPath)
	closeOnce(s.resume)
	s.waitUntil("descendant yields during stop's first retirement", func() bool {
		return !s.mgr.HasActiveLoop(grandchild.ChildID) &&
			s.session(grandchild.ChildID).Status == sessionwire.SessionStatusCompleted
	})
	require.Equal(t, sessionwire.SubagentStateRunning, s.link(grandchild.ChildID).State)
	closeOnce(release)
	require.NoError(t, receiveRetirementValue(t, stopped))
	assert.True(t, launchedCommandGone(pid))
	final := s.waitProcess(process.ID, sessionwire.ProcessStateCancelled)
	assert.Equal(t, sessionwire.ProcessIntentSessionStopped, final.HostIntent)
	assert.Zero(t, s.processInputs(process.ID))
	assert.Equal(t, sessionwire.SessionStatusStopped, s.session(grandchild.ChildID).Status)
	assert.Equal(t, sessionwire.SubagentStateStopped, s.link(grandchild.ChildID).State)
	assert.False(t, s.mgr.HasActiveLoop(grandchild.ChildID))
}
