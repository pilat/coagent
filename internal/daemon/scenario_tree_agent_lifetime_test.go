package daemon

import (
	"context"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/internal/agent"
	"github.com/pilat/coagent/internal/agentclient"
)

type leavingTreeAgent struct {
	agent.Server
	leaving chan struct{}
	release <-chan struct{}
}

func TestScenario_AFollowUpRightAfterAStopRunsOnANewAgent(t *testing.T) {
	h := newHarness(t, harnessOptions{respond: trivialRespond})
	root := h.ask("first input", "done")
	previous := h.treeAgent(root)
	require.NotNil(t, previous)
	h.say(root, "/stop")
	h.reply(root, "immediate follow-up", "done")
	next := h.treeAgent(root)
	require.NotNil(t, next)
	assert.NotSame(t, previous, next)
	assert.NotEqual(t, previous.token, next.token)
	assert.True(t, hasUserContaining(h.messages(root), "immediate follow-up"))
	_, err := h.agentClient(root).ListPending(h.ctx, root)
	require.NoError(t, err)
}

func TestTreeAgents_AStartWhileAnAgentLeavesGetsANewOne(t *testing.T) {
	h := newHarness(t, harnessOptions{respond: trivialRespond})
	leaving := make(chan struct{})
	release := make(chan struct{})
	t.Cleanup(func() { closeOnce(release) })
	var first atomic.Bool
	h.decorateAgent = func(server agent.Server) agent.Server {
		if first.CompareAndSwap(false, true) {
			return &leavingTreeAgent{
				Server:  server,
				leaving: leaving,
				release: release,
			}
		}
		return server
	}
	root := h.ask("warm the first agent", "done")
	previous := h.treeAgent(root)
	previousClient := agentclient.New(h.agentTransport(), previous.token)
	ending := h.treeEnding(root)
	ended := make(chan error, 1)
	go func() {
		err := h.mgr.endTreeAgent(h.ctx, root, ending)
		ending.end()
		ended <- err
	}()
	waitForScenarioSignal(t, leaving, "first agent leaves while its token is still valid")
	assert.Nil(t, h.treeAgent(root))
	next := h.startTreeAgentWithoutWaiting(root)
	require.NotNil(t, next)
	assert.NotEqual(t, previous.token, next.token)
	h.say(root, "run while the first agent leaves")
	closeOnce(release)
	require.NoError(t, <-ended)
	h.waitAnswer(root, "done")
	nextClient := h.agentClient(root)
	assert.Same(t, next, h.treeAgent(root))
	assert.NotEqual(t, previous.token, next.token)
	_, err := nextClient.ListPending(h.ctx, root)
	require.NoError(t, err, "ending the first token must preserve its successor")
	_, err = previousClient.ListPending(h.ctx, root)
	require.ErrorContains(t, err, "the agent's token is not valid")
}

func TestScenario_ABackgroundSubagentRunsWhileItsRootIsIdle(t *testing.T) {
	s := newHeldEndingScenario(t, true)
	s.agentClient(s.root)
	token := s.treeAgent(s.root).token
	assert.False(t, s.mgr.HasActiveLoop(s.root))
	assert.True(t, s.mgr.HasActiveLoop(s.target))
	s.reply(s.root, "work while the background child runs", "done")
	assert.True(t, s.mgr.HasActiveLoop(s.target))
	s.say(s.root, "HOLD_RESTART")
	waitForScenarioSignal(t, s.reopened, "root's concurrent provider request")
	assert.True(t, s.mgr.HasActiveLoop(s.root))
	assert.True(t, s.mgr.HasActiveLoop(s.target))
	assert.Equal(t, token, s.treeAgent(s.root).token)
	s.mgr.agents.mu.Lock()
	count := len(s.mgr.agents.byRoot)
	s.mgr.agents.mu.Unlock()
	assert.Equal(t, 1, count)
	closeOnce(s.resume)
	s.waitAnswer(s.root, "done")
	stopped := s.stopChild()
	closeOnce(s.hold.release)
	require.NoError(t, <-stopped)
}

func (s *leavingTreeAgent) Follow(ctx context.Context, consume func(*agentv1.AttachResponse)) error {
	err := s.Server.Follow(ctx, consume)
	close(s.leaving)
	<-s.release
	return err
}
