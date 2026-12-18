package daemon

import (
	"context"
	"sync"

	"github.com/pilat/coagent/internal/agentserver"
	"github.com/pilat/coagent/internal/session"
	"github.com/pilat/coagent/internal/sessionwire"
)

// Agent serves a tree's history and binds live events to a calling session.
type Agent interface {
	session.Store
	Events(sessionID int64) session.Events
	Model(sessionID int64) session.Model
}

// ConnectAgent binds an agent to the server with its tree's bearer token.
type ConnectAgent func(server *agentserver.Server, token string) Agent

type treeAgents struct {
	server  *agentserver.Server
	connect ConnectAgent
	mu      sync.Mutex
	byRoot  map[int64]Agent
}

func newTreeAgents(store agentserver.Store, events agentserver.Events, connect ConnectAgent) *treeAgents {
	return &treeAgents{
		server:  agentserver.New(store, events),
		connect: connect,
		byRoot:  make(map[int64]Agent),
	}
}

func (a *treeAgents) open(record *sessionwire.SessionRecord) (session.Store, session.Events, session.Model) {
	agent := a.of(sessionRootID(record))

	return agent, agent.Events(record.ID), agent.Model(record.ID)
}

func (a *treeAgents) of(rootID int64) Agent {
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
