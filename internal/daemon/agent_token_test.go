package daemon

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/agentserver"
	"github.com/pilat/coagent/internal/budget"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/sessionbuild"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/subagent"
)

type observedTreeAgent struct {
	agent sessionbuild.Agent
	token string
}

type finalizingTreeAgent struct {
	sessionbuild.Agent
	finalized *atomic.Bool
}

func TestStop_FinalizesProcessesBeforeTheTokenEnds(t *testing.T) {
	h := newHarness(t, harnessOptions{respond: trivialRespond})
	var finalized atomic.Bool
	connect := h.mgr.agents.connect
	h.mgr.agents.connect = func(server *agentserver.Server, token string) sessionbuild.Agent {
		return &finalizingTreeAgent{Agent: connect(server, token), finalized: &finalized}
	}
	root := h.createRoot(nil)
	process := startScenarioProcess(t, h, root, root, "sleep 30")
	agent := requireTreeAgent(t, h, root)
	h.say(root, "/stop")
	assert.True(t, finalized.Load(), "the process must finalize through its live tree token")
	final := h.waitProcess(process.ID, sessionwire.ProcessStateCancelled)
	assert.Equal(t, sessionwire.ProcessIntentSessionStopped, final.HostIntent)
	_, err := agent.ListPending(h.ctx, root)
	require.ErrorContains(t, err, "the agent's token is not valid")
}

func TestStopEndsTheTreesTokenAndTheNextInputOpensANewOne(t *testing.T) {
	entered := make(chan struct{})
	release := make(chan struct{})
	var first sync.Once
	h := newHarness(t, harnessOptions{respond: func(_ string, messages []llmwire.Message) *llmwire.Response {
		if hasUserContaining(messages, "follow-up") {
			return textReply("new token answer")
		}
		first.Do(func() {
			close(entered)
			<-release
		})
		return textReply("interrupted answer")
	}})
	defer closeOnce(release)
	connections := observeTreeConnections(h)
	root := h.send("start work", nil)
	waitForScenarioSignal(t, entered, "first agent model call")
	h.waitUntil("first agent connected", func() bool { return len(connections) > 0 })
	old := <-connections
	require.Same(t, old.agent, requireTreeAgent(t, h, root))
	h.say(root, "/stop")
	_, present := currentTreeAgent(h, root)
	assert.False(t, present)
	assert.Equal(t, sessionwire.SessionStatusStopped, h.session(root).Status)
	_, err := old.agent.ListPending(h.ctx, root)
	require.ErrorContains(t, err, "the agent's token is not valid")
	closeOnce(release)
	h.reply(root, "follow-up", "new token answer")
	h.waitUntil("replacement agent connected", func() bool { return len(connections) > 0 })
	next := <-connections
	assert.NotEqual(t, old.token, next.token)
	assert.NotSame(t, old.agent, next.agent)
	assert.Same(t, next.agent, requireTreeAgent(t, h, root))
	_, err = next.agent.LoadActiveMessages(h.ctx, root)
	require.NoError(t, err)
}

func TestStopSubagentKeepsTheTreesToken(t *testing.T) {
	entered := make(chan struct{})
	release := make(chan struct{})
	var first sync.Once
	h := newHarness(t, harnessOptions{respond: func(string, []llmwire.Message) *llmwire.Response {
		first.Do(func() {
			close(entered)
			<-release
		})
		return textReply("interrupted child")
	}})
	defer closeOnce(release)
	root := h.createRoot(nil)
	h.startInboxWake()
	child, err := h.mgr.Spawn(h.ctx, subagent.SpawnRequest{
		ParentID: root, AgentType: "general", Prompt: "hold child", Blocking: false,
	})
	require.NoError(t, err)
	waitForScenarioSignal(t, entered, "background child model call")
	agent := requireTreeAgent(t, h, root)
	stopped, err := h.mgr.StopChild(h.ctx, root, child.ChildID)
	require.NoError(t, err)
	assert.True(t, stopped.Changed)
	assert.Equal(t, sessionwire.SessionStatusStopped, h.session(child.ChildID).Status)
	assert.Same(t, agent, requireTreeAgent(t, h, root))
	_, err = agent.ListPending(h.ctx, child.ChildID)
	require.NoError(t, err)
}

func TestBudgetParkKeepsTheTreesToken(t *testing.T) {
	h := newHarness(t, harnessOptions{respond: trivialRespond})
	root := h.ask("warm the agent", "done")
	agent := requireTreeAgent(t, h, root)
	fireHandoffBudget(t, h, root, "token-park")
	h.mgr.startPark(root)
	h.waitUntil("budget tree parked", func() bool {
		return h.session(root).Status == sessionwire.SessionStatusStopped && !h.mgr.parks.active(root)
	})
	assert.Same(t, agent, requireTreeAgent(t, h, root))
	record, err := h.store.Get(h.ctx, root)
	require.NoError(t, err)
	assert.Equal(t, budget.Fired, record.State)
	_, err = agent.LoadActiveMessages(h.ctx, root)
	require.NoError(t, err)
}

func (a *finalizingTreeAgent) FinalizeProcess(
	ctx context.Context,
	sessionID int64,
	processID string,
	end sessionwire.ProcessEnd,
) (sessionwire.Process, error) {
	process, err := a.Agent.FinalizeProcess(ctx, sessionID, processID, end)
	if err == nil {
		a.finalized.Store(true)
	}
	return process, err
}

func observeTreeConnections(h *harness) <-chan observedTreeAgent {
	connections := make(chan observedTreeAgent, 2)
	connect := h.mgr.agents.connect
	h.mgr.agents.connect = func(server *agentserver.Server, token string) sessionbuild.Agent {
		agent := connect(server, token)
		connections <- observedTreeAgent{agent: agent, token: token}
		return agent
	}
	return connections
}

func requireTreeAgent(t *testing.T, h *harness, rootID int64) sessionbuild.Agent {
	t.Helper()
	agent, present := currentTreeAgent(h, rootID)
	require.True(t, present, "tree %d has a connected agent", rootID)
	return agent
}

func currentTreeAgent(h *harness, rootID int64) (sessionbuild.Agent, bool) {
	h.mgr.agents.mu.Lock()
	defer h.mgr.agents.mu.Unlock()
	agent, present := h.mgr.agents.byRoot[rootID]
	return agent, present
}
