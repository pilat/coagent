package daemon

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/llm/llmtest"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestScenario_WorkStartedWhileAStopWaitsIsStopped(t *testing.T) {
	s := newHeldEndingScenario(t, true)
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
	s.followUp(s.root, grandchild.ChildID, "HOLD_RESTART")
	waitForScenarioSignal(t, s.reopened, "completed descendant starts another run during the stop wait")
	secondHold := s.holdRunner(grandchild.ChildID)
	closeOnce(s.resume)
	waitForScenarioSignal(t, secondHold.entered, "descendant's resumed model request")
	closeOnce(s.hold.release)
	waitForScenarioSignal(t, secondHold.cancelled, "stop replans and cancels newly started work")
	closeOnce(secondHold.release)
	require.NoError(t, <-stopped)
	assert.False(t, s.mgr.HasActiveLoop(s.target))
	assert.False(t, s.mgr.HasActiveLoop(grandchild.ChildID))
	assert.Equal(t, sessionwire.SessionStatusStopped, s.session(grandchild.ChildID).Status)
	assert.Equal(t, sessionwire.SubagentStateStopped, s.link(grandchild.ChildID).State)
	require.NoError(t, llmtest.ValidateToolPairing(s.messages(grandchild.ChildID)))
}

func TestScenario_AKillReachesAChildSpawnedWhileItWaits(t *testing.T) {
	s := newHeldEndingScenario(t, false)
	connection := s.agentClient(s.root)
	child, err := connection.Spawn(s.ctx, sessionwire.SubagentSpawn{
		ParentID:  s.root,
		AgentType: "general",
		Prompt:    "WAIT_DESCENDANT child",
		Blocking:  false,
	})
	require.NoError(t, err)
	waitForScenarioSignal(t, s.descendantEntered, "running child")
	killed := make(chan error, 1)
	go func() { killed <- s.mgr.sendToSession(s.ctx, s.root, "/kill") }()
	waitForScenarioSignal(t, s.hold.cancelled, "kill waits for root's held run")
	grandchild, err := connection.Spawn(s.ctx, sessionwire.SubagentSpawn{
		ParentID:  child.ChildID,
		AgentType: "general",
		Prompt:    "WAIT_DESCENDANT grandchild",
		Blocking:  false,
	})
	require.NoError(t, err)
	waitForScenarioSignal(t, s.descendantEntered, "grandchild spawned during kill")
	closeOnce(s.hold.release)
	require.NoError(t, <-killed)
	for _, id := range []int64{child.ChildID, grandchild.ChildID} {
		assert.False(t, s.mgr.HasActiveLoop(id))
		assert.Equal(t, sessionwire.SubagentStateKilled, s.link(id).State)
		assert.NotNil(t, s.session(id).KilledAt)
	}
	assert.NotNil(t, s.session(s.root).KilledAt)
}
