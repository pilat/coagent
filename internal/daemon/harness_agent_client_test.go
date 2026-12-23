package daemon

import (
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
		go func() { returned <- h.agentClient(root) }()
		<-launch.entered
		assert.Empty(t, returned, "a queued launch has no connected client")
		close(launch.release)
		expected := <-decorated
		<-observing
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
