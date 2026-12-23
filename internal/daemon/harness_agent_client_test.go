package daemon

import (
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/agent"
	"github.com/pilat/coagent/internal/environment"
	"github.com/pilat/coagent/internal/sessionwire"
)

type heldClientLaunch struct {
	environment.Service
	entered chan struct{}
	release chan struct{}
}

type connectedClientAgent struct {
	agent.Server
}

func TestAgentClient_WaitsForItsDecoratedConnection(t *testing.T) {
	h := newHarness(t, harnessOptions{respond: trivialRespond})
	root := h.createRoot(nil)
	{
		defer h.shutdown()
		launch := &heldClientLaunch{
			Service: h.mgr.agents.environments,
			entered: make(chan struct{}),
			release: make(chan struct{}),
		}
		h.mgr.agents.environments = launch
		decorated := make(chan agent.Server, 1)
		observing := make(chan struct{})
		observed := make(chan struct{})
		defer func() {
			closeOnce(launch.release)
			closeOnce(observed)
		}()
		h.decorateAgent = func(server agent.Server) agent.Server {
			program := &connectedClientAgent{Server: server}
			decorated <- program
			return program
		}
		h.agentConnections.observe = func(agent.Server, string) {
			close(observing)
			<-observed
		}
		returned := make(chan agent.Server, 1)
		launchWait, attachWait := observeAgentClientWaits(t, h)
		go func() { returned <- h.agentClient(root) }()
		<-launch.entered
		requireBarrierSignal(t, launchWait, "client did not check its queued launch")
		assert.Empty(t, returned, "a queued launch has no connected client")
		close(launch.release)
		expected := <-decorated
		<-observing
		requireBarrierSignal(t, attachWait, "client did not check its decorated connection")
		assert.Empty(t, returned, "the launch observer must finish before the client connects")
		close(observed)
		actual := <-returned
		assert.Same(t, expected, actual)
		entry := h.treeAgent(root)
		require.NotNil(t, entry)
		assert.True(t, h.mgr.agents.server.Attached(entry.token))
	}
}

// StartAgent exposes the queue window before the program can publish its connection.
func (e *heldClientLaunch) StartAgent(tree sessionwire.Tree, token string) environment.Agent {
	close(e.entered)
	<-e.release
	return e.Service.StartAgent(tree, token)
}

func observeAgentClientWaits(t *testing.T, h *harness) (<-chan struct{}, <-chan struct{}) {
	t.Helper()
	launch := make(chan struct{})
	attach := make(chan struct{})
	var first sync.Once
	var second sync.Once
	h.agentConnections.waiting = func(server agent.Server, ready bool) {
		if server == nil {
			first.Do(func() {
				assert.False(t, ready, "a queued launch was considered connected")
				close(launch)
			})
		} else {
			second.Do(func() {
				assert.False(t, ready, "an unobserved decoration was considered attached")
				close(attach)
			})
		}
	}
	return launch, attach
}
