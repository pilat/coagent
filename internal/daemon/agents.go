package daemon

import (
	"context"
	"fmt"
	"sync"

	"go.uber.org/zap"

	"github.com/pilat/coagent/internal/agentserver"
	"github.com/pilat/coagent/internal/environment"
	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/orchestrator"
	"github.com/pilat/coagent/internal/sessionwire"
)

var _ agentserver.Subagents = (*Service)(nil)

type treeAgents struct {
	server       *agentserver.Server
	environments environment.Service
	mu           sync.Mutex
	byRoot       map[int64]*treeAgent
}

type treeAgent struct {
	agent *environment.Agent
	token string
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
	environments environment.Service,
	sources *agentserver.Sources,
) *treeAgents {
	return &treeAgents{
		server: agentserver.New(
			store,
			events,
			processes,
			subagents,
			host,
			schedules,
			memories,
			mcpServers,
			budgets,
			configuration,
			search,
			sources,
		),
		environments: environments,
		byRoot:       make(map[int64]*treeAgent),
	}
}

func (a *treeAgents) start(rootID int64, tree sessionwire.Tree) (*treeAgent, error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	if agent, ok := a.byRoot[rootID]; ok {
		return agent, nil
	}

	token, err := a.server.Open(rootID, tree)
	if err != nil {
		return nil, fmt.Errorf("open tree control: %w", err)
	}

	entry := &treeAgent{
		agent: a.environments.StartAgent(a.server.Transport(), token),
		token: token,
	}
	a.byRoot[rootID] = entry

	return entry, nil
}

func (a *treeAgents) running(rootID int64) *treeAgent {
	a.mu.Lock()
	defer a.mu.Unlock()

	return a.byRoot[rootID]
}

func (a *treeAgents) take(rootID int64) *treeAgent {
	a.mu.Lock()
	defer a.mu.Unlock()

	entry := a.byRoot[rootID]
	delete(a.byRoot, rootID)

	return entry
}

func (a *treeAgents) close() {
	a.mu.Lock()
	entries := a.byRoot
	a.byRoot = make(map[int64]*treeAgent)
	a.mu.Unlock()

	for _, entry := range entries {
		entry.agent.Stop()
	}

	for _, entry := range entries {
		<-entry.agent.Done()
		a.server.End(entry.token)
	}
}

func (s *Service) endTreeAgent(ctx context.Context, sessionID int64, ending *treeEnding) error {
	tree, err := s.loadTree(ctx, sessionID)
	if err != nil {
		return err
	}

	if sessionID != tree.rootID {
		return nil
	}

	if len(s.liveRunners(tree)) != 0 {
		return nil
	}

	entry := s.agents.take(tree.rootID)
	if entry == nil {
		return nil
	}

	return ending.outsideFence(ctx, func() error {
		entry.agent.Stop()
		<-entry.agent.Done()
		s.agents.server.End(entry.token)

		return nil
	})
}

func (s *Service) retireTreeToolResources(ctx context.Context, sessionID int64) error {
	t, err := s.loadTree(ctx, sessionID)
	if err != nil {
		return err
	}

	ids, err := t.subtree(sessionID)
	if err != nil {
		return err
	}

	for _, id := range ids {
		answer := s.agents.server.RetireSession(t.rootID, id)
		if err := awaitRetirement(ctx, answer); err != nil {
			return fmt.Errorf("retire session %d tools: %w", id, err)
		}
	}

	return nil
}

// Queueing before the fence opens prevents a rearm from overtaking resource retirement.
func (s *Service) retireChildToolResources(ctx context.Context, childID int64) <-chan error {
	record, err := s.store.GetSession(ctx, childID)
	if err != nil {
		answer := make(chan error, 1)
		answer <- err

		return answer
	}

	rootID := sessionRootID(record)

	return s.agents.server.RetireSession(rootID, record.ID)
}

func (s *Service) awaitChildToolRetirement(ctx context.Context, childID int64, answer <-chan error) {
	err := awaitRetirement(ctx, answer)
	if err != nil && ctx.Err() == nil {
		logger.Ctx(ctx).
			Named("daemon.completion").
			Warn("retire_child_tools", zap.Int64("child", childID), zap.Error(err))
	}
}

func awaitRetirement(ctx context.Context, answer <-chan error) error {
	if answer == nil {
		return nil
	}

	var err error

	select {
	case err = <-answer:
	case <-ctx.Done():
		err = ctx.Err()
	}

	if err != nil {
		return fmt.Errorf("retire session tool resources: %w", err)
	}

	return nil
}
