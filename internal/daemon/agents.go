package daemon

import (
	"context"
	"sync"

	"github.com/pilat/coagent/internal/agentserver"
	"github.com/pilat/coagent/internal/orchestrator"
	"github.com/pilat/coagent/internal/sessionbuild"
	"github.com/pilat/coagent/internal/sessionwire"
)

var _ agentserver.Subagents = (*Service)(nil)

// ConnectAgent binds an agent to the server with its tree's bearer token.
type ConnectAgent func(server *agentserver.Server, token string) sessionbuild.Agent

type treeAgents struct {
	server  *agentserver.Server
	connect ConnectAgent
	mu      sync.Mutex
	byRoot  map[int64]sessionbuild.Agent
}

func newTreeAgents(
	store agentserver.Store,
	events agentserver.Events,
	processes agentserver.Processes,
	subagents agentserver.Subagents,
	host orchestrator.Host,
	schedules agentserver.Schedules,
	memories agentserver.Memories,
	mcpServers agentserver.MCPServers,
	budgets agentserver.Budgets,
	configuration agentserver.Configuration,
	search agentserver.WebSearch,
	connect ConnectAgent,
) *treeAgents {
	return &treeAgents{
		server: agentserver.New(
			store, events, processes, subagents, host, schedules, memories, mcpServers, budgets, configuration, search,
		),
		connect: connect,
		byRoot:  make(map[int64]sessionbuild.Agent),
	}
}

func (a *treeAgents) open(record *sessionwire.SessionRecord) sessionbuild.Agent {
	return a.of(sessionRootID(record))
}

func (a *treeAgents) of(rootID int64) sessionbuild.Agent {
	a.mu.Lock()
	defer a.mu.Unlock()

	if agent, ok := a.byRoot[rootID]; ok {
		return agent
	}

	agent := a.connect(a.server, a.server.Open(rootID))
	a.byRoot[rootID] = agent

	return agent
}

func (a *treeAgents) end(rootID int64) {
	a.mu.Lock()
	defer a.mu.Unlock()

	delete(a.byRoot, rootID)
	a.server.End(rootID)
}

func (s *Service) endTreeAgent(ctx context.Context, sessionID int64) error {
	tree, err := s.loadTree(ctx, sessionID)
	if err != nil {
		return err
	}

	if sessionID != tree.rootID {
		return nil
	}

	if len(s.liveRunners(tree)) == 0 {
		s.agents.end(tree.rootID)
	}

	return nil
}
