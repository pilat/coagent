package daemon

import (
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/environment"
	"github.com/pilat/coagent/internal/sessionwire"
)

type harnessEgress struct{}

type lifetimeNetwork struct {
	t      *testing.T
	events chan string
	token  string
	agent  *lifetimeNetworkAgent
}

type lifetimeNetworkEnvironment struct {
	environment.Service
	network *lifetimeNetwork
}

type lifetimeNetworkAgent struct {
	started chan struct{}
	done    chan struct{}
	once    sync.Once
	cause   error
}

func TestTreeAgents_OpenTheNetworkForTheirLife(t *testing.T) {
	for _, failed := range []bool{false, true} {
		t.Run(map[bool]string{false: "agent ends", true: "launch fails"}[failed], func(t *testing.T) {
			h := newHarness(t, harnessOptions{respond: trivialRespond})
			program := &lifetimeNetworkAgent{started: make(chan struct{}), done: make(chan struct{})}
			t.Cleanup(program.Kill)
			if failed {
				program.cause = assert.AnError
				program.Kill()
			} else {
				close(program.started)
			}
			network := &lifetimeNetwork{t: t, events: make(chan string, 3), agent: program}
			h.mgr.agents.egress = network
			h.mgr.agents.environments = &lifetimeNetworkEnvironment{
				Service: h.mgr.environments,
				network: network,
			}
			root := h.createRoot(nil)
			entry, err := h.mgr.agents.start(root, sessionwire.Tree{ProjectID: h.projectID, WorkDir: h.workDir()})
			require.NoError(t, err)
			require.Equal(t, "open", network.next())
			require.Equal(t, "launch", network.next())
			if !failed {
				select {
				case event := <-network.events:
					t.Fatalf("network ended while the agent was alive: %s", event)
				default:
				}
				program.Kill()
			}
			waitForScenarioSignal(t, entry.gone, "agent and its network end")
			require.Equal(t, "end", network.next())
			require.Empty(t, network.events)
		})
	}
}

func (harnessEgress) Open(string) {}
func (harnessEgress) End(string)  {}

func (n *lifetimeNetwork) Open(token string) {
	n.token = token
	n.events <- "open"
}

func (n *lifetimeNetwork) End(token string) {
	assert.Equal(n.t, n.token, token, "a different tree's network was ended")
	select {
	case <-n.agent.Done():
	default:
		n.t.Error("network ended before its agent was gone")
	}
	n.events <- "end"
}

func (n *lifetimeNetwork) next() string {
	n.t.Helper()
	select {
	case event := <-n.events:
		return event
	case <-time.After(3 * time.Second):
		n.t.Fatal("network lifecycle did not advance")
		return ""
	}
}

func (e *lifetimeNetworkEnvironment) StartAgent(_ sessionwire.Tree, token string) environment.Agent {
	assert.Equal(e.network.t, e.network.token, token, "agent launched before its network opened")
	e.network.events <- "launch"
	return e.network.agent
}

func (a *lifetimeNetworkAgent) Started() <-chan struct{} { return a.started }
func (a *lifetimeNetworkAgent) Done() <-chan struct{}    { return a.done }
func (a *lifetimeNetworkAgent) Err() error               { return a.cause }
func (*lifetimeNetworkAgent) Stale() bool                { return false }
func (a *lifetimeNetworkAgent) Kill() {
	a.once.Do(func() { close(a.done) })
}
