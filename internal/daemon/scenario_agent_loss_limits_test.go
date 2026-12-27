package daemon

import (
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/agent"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestScenario_ThreeLossesStopTheTree(t *testing.T) {
	t.Run("the next message retries", func(t *testing.T) {
		s := newAgentLossFixture(t)
		reported := make(chan bool, 1)
		s.mgr.store = &lossReportStore{
			Store:     s.mgr.store,
			agents:    s.mgr.agents,
			exhausted: reported,
		}
		loseThreeAgents(t, s, nil)
		assert.False(t, receiveRetirementValue(t, reported), "a published error must already permit the next input")
		assertThreeLossesStopped(t, s)
		closeOnce(s.release)
		s.reply(s.root, "retry the interrupted turn", "resumed after agent loss")
		assert.False(t, s.mgr.processRecoveryPending(s.root))
		assert.Len(t, lossErrorRows(s.harness, s.root), 1)
		assert.Equal(t, 1, s.countOutbox(s.root, func(text string) bool { return text == "resumed after agent loss" }))
	})
	t.Run("a reported run resets the count", testReportedRunResetsLosses)
	t.Run("an admitted waiting child cannot start a fourth agent", testWaitingChildStopsAtThreeLosses)
}

func loseThreeAgents(t *testing.T, s *agentLossFixture, beforeLast func()) {
	t.Helper()
	for loss := range agentLossLimit {
		if loss == agentLossLimit-1 && beforeLast != nil {
			beforeLast()
		}
		s.loseAgent(s.root)
		if loss < agentLossLimit-1 {
			waitForScenarioSignal(t, s.requests, "replacement agent's provider request")
		}
	}
}

func assertThreeLossesStopped(t *testing.T, s *agentLossFixture) {
	t.Helper()
	s.waitUntil("the third loss reports its single error", func() bool {
		return len(lossErrorRows(s.harness, s.root)) == 1 && !s.mgr.HasActiveLoop(s.root)
	})
	want := "⚠️ Session error: the session's agent ended unexpectedly three times in a row\n\n" +
		"The session is still alive — send a message to retry."
	assert.Equal(t, []string{want}, lossErrorRows(s.harness, s.root))
	assert.Equal(t, int32(3), s.starts.Load())
	assert.Nil(t, s.treeAgent(s.root))
	assert.True(t, s.mgr.processRecoveryPending(s.root))
	assertLossInputRecoverable(t, s.harness, s.root)
}

func testReportedRunResetsLosses(t *testing.T) {
	requests := make(chan struct{}, 16)
	first := make(chan struct{})
	second := make(chan struct{})
	var starts atomic.Int32
	h := newHarness(t, harnessOptions{respond: func(_ string, messages []llmwire.Message) *llmwire.Response {
		requests <- struct{}{}
		if hasUserContaining(messages, "second turn") {
			<-second
			return textReply("second turn completed")
		}
		<-first
		return textReply("first turn completed")
	}})
	t.Cleanup(func() { closeOnce(first) })
	t.Cleanup(func() { closeOnce(second) })
	h.agentConnections.observe = func(agent.Server, string) { starts.Add(1) }
	root := h.send("first turn", nil)
	waitForScenarioSignal(t, requests, "first turn's provider request")
	h.loseAgent(root)
	waitForScenarioSignal(t, requests, "first turn's replacement request")
	closeOnce(first)
	h.waitAnswer(root, "first turn completed")
	for len(requests) > 0 {
		<-requests
	}
	h.say(root, "second turn")
	waitForScenarioSignal(t, requests, "second turn's provider request")
	for range 2 {
		h.loseAgent(root)
		waitForScenarioSignal(t, requests, "second turn's replacement request")
	}
	closeOnce(second)
	h.waitAnswer(root, "second turn completed")
	assert.Empty(t, lossErrorRows(h, root))
	assert.Equal(t, int32(4), starts.Load())
}

func testWaitingChildStopsAtThreeLosses(t *testing.T) {
	s := newAgentLossFixture(t)
	var held []int64
	t.Cleanup(func() {
		for _, parent := range held {
			s.mgr.runners.release(true, parent)
		}
	})
	for index := range maxChildren {
		parent := int64(index + 100)
		require.True(t, s.mgr.runners.tryAdmit(true, parent))
		held = append(held, parent)
	}
	child, err := s.mgr.Spawn(s.ctx, sessionwire.SubagentSpawn{
		ParentID:  s.root,
		AgentType: "general",
		Prompt:    "waiting child",
		Blocking:  false,
	})
	require.NoError(t, err)
	require.True(t, s.mgr.runners.waitingForAdmission(child.ChildID))
	loseThreeAgents(t, s, func() {
		last := len(held) - 1
		s.mgr.runners.release(true, held[last])
		held = held[:last]
	})
	assertThreeLossesStopped(t, s)
	s.waitUntil("the waiting child's recovery attempt has finished", func() bool {
		return !s.mgr.recoveries.active(child.ChildID)
	})
	assert.True(t, s.mgr.processRecoveryPending(s.root))
	assert.Equal(t, int32(3), s.starts.Load())
	assert.False(t, s.mgr.HasActiveLoop(child.ChildID))
	assert.Empty(t, s.messages(child.ChildID))
	assert.Equal(t, sessionwire.SubagentStateSpawned, s.link(child.ChildID).State)
}
