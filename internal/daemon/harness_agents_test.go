package daemon

import (
	"context"
	"sync"

	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/agent"
	"github.com/pilat/coagent/internal/agentclient"
	"github.com/pilat/coagent/internal/coagenthome"
	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/environment"
	"github.com/pilat/coagent/internal/processsupervisor"
	"github.com/pilat/coagent/internal/sessionwire"
)

type harnessAgentConnections struct {
	mu        sync.Mutex
	byToken   map[string]agent.Server
	processes map[string]*processsupervisor.Supervisor
	observe   func(agent.Server, string)
	waiting   func(agent.Server, bool)
	cuts      map[string]context.CancelFunc
	socket    string
	trees     map[string]sessionwire.Tree
}

type harnessEnvironment struct {
	environment.Service
	program     func(ctx context.Context, token string) error
	connections *harnessAgentConnections
	runCommand  commandProgram
}

type harnessAgent struct {
	cancel  context.CancelFunc
	started chan struct{}
	done    chan struct{}
	err     error
}

func (e *harnessEnvironment) StartAgent(tree sessionwire.Tree, token string) environment.Agent {
	e.connections.mu.Lock()
	e.connections.trees[token] = tree
	e.connections.mu.Unlock()
	ctx, cancel := context.WithCancel(context.Background())
	a := &harnessAgent{cancel: cancel, started: make(chan struct{}), done: make(chan struct{})}
	close(a.started)
	go func() {
		defer close(a.done)
		defer cancel()
		a.err = e.program(ctx, token)
	}()
	return a
}

func (a *harnessAgent) Done() <-chan struct{}                  { return a.done }
func (a *harnessAgent) Started() <-chan struct{}               { return a.started }
func (*harnessEnvironment) PrepareBoxes(context.Context) error { return nil }
func (a *harnessAgent) Err() error {
	select {
	case <-a.done:
		return a.err
	default:
		return nil
	}
}
func (*harnessAgent) Stale() bool { return false }
func (a *harnessAgent) Kill()     { a.cancel() }

func (h *harness) newEnvironments(cfg *config.Config) environment.Service {
	outputRoot, err := coagenthome.Join(coagenthome.ProcessesDirName)
	require.NoError(h.t, err)
	h.agentConnections = &harnessAgentConnections{
		byToken:   make(map[string]agent.Server),
		processes: make(map[string]*processsupervisor.Supervisor),
		cuts:      make(map[string]context.CancelFunc),
		trees:     make(map[string]sessionwire.Tree),
	}
	return &harnessEnvironment{
		connections: h.agentConnections,
		Service:     environment.New(cfg.UnifiedConfig, nil),
		runCommand:  h.opts.runCommand,
		program: func(ctx context.Context, token string) error {
			transport, closeTransport := agentclient.NewTransport(h.agentConnections.socket)
			defer closeTransport()
			connection, cut := context.WithCancel(ctx)
			defer cut()
			var server agent.Server = agentclient.New(&harnessAgentTransport{Transport: transport, connection: connection}, token)
			if h.decorateAgent != nil {
				server = h.decorateAgent(server)
			}
			build := h.build
			build.Supervisor = processsupervisor.New(outputRoot)
			h.agentConnections.mu.Lock()
			h.agentConnections.byToken[token] = server
			h.agentConnections.processes[token] = build.Supervisor
			h.agentConnections.cuts[token] = cut
			observe := h.agentConnections.observe
			h.agentConnections.mu.Unlock()
			if observe != nil {
				observe(server, token)
			}
			return agent.New(server, build).Run(ctx)
		},
	}
}

func (h *harness) loseAgent(rootID int64) {
	h.t.Helper()
	entry := h.treeAgent(rootID)
	require.NotNil(h.t, entry)
	var cut context.CancelFunc
	h.waitUntil("agent connection can be cut", func() bool {
		h.agentConnections.mu.Lock()
		defer h.agentConnections.mu.Unlock()
		cut = h.agentConnections.cuts[entry.token]
		return cut != nil
	})
	cut()
}

func (h *harness) agentClient(rootID int64) agent.Server {
	h.t.Helper()
	entry := h.startTreeAgentWithoutWaiting(rootID)
	var server agent.Server
	h.waitUntil("decorated agent program connected", func() bool {
		h.agentConnections.mu.Lock()
		server = h.agentConnections.byToken[entry.token]
		h.agentConnections.mu.Unlock()
		ready := server != nil && h.mgr.agents.server.Attached(entry.token)
		if h.agentConnections.waiting != nil {
			h.agentConnections.waiting(server, ready)
		}
		return ready
	})
	return server
}

func (h *harness) startTreeAgentWithoutWaiting(rootID int64) *treeAgent {
	h.t.Helper()
	unlock, err := h.mgr.lockSessionTree(h.ctx, rootID)
	require.NoError(h.t, err)
	defer unlock()
	root, err := h.store.GetSession(h.ctx, rootID)
	require.NoError(h.t, err)
	tree, err := h.mgr.startTreeAgent(h.ctx, root)
	require.NoError(h.t, err)
	return tree
}

func (h *harness) startInboxWake() {
	h.wakeOnce.Do(func() { h.mgr.startWake() })
}

func (h *harness) treeAgent(rootID int64) *treeAgent {
	h.mgr.agents.mu.Lock()
	defer h.mgr.agents.mu.Unlock()

	return h.mgr.agents.byRoot[rootID]
}

func (h *harness) resume() {
	h.t.Helper()
	h.startInboxWake()
	h.mgr.resumeAfterRestart(h.ctx, nil)
}
