package daemon

import (
	"context"
	"fmt"

	"github.com/pilat/coagent/internal/sessionwire"
)

func (s *Service) startRunAgent(
	ctx context.Context,
	root *sessionwire.SessionRecord,
	current *runner,
) (*treeAgent, error) {
	if !s.agents.stale(root.ID) {
		return s.startTreeAgent(ctx, root)
	}

	tree, err := s.loadTree(ctx, root.ID)
	if err != nil {
		return nil, err
	}

	for _, live := range s.liveRunners(tree) {
		if live != current {
			return s.startTreeAgent(ctx, root)
		}
	}

	processes, err := s.processStore.ListRunningByRoot(ctx, root.ID)
	if err != nil {
		return nil, fmt.Errorf("list processes before replacing tree %d agent: %w", root.ID, err)
	}

	if len(processes) != 0 {
		return s.startTreeAgent(ctx, root)
	}

	s.agents.mu.Lock()

	entry := s.agents.byRoot[root.ID]
	if entry != nil && entry.reads == 0 && entry.process != nil && entry.process.Stale() {
		s.agents.retire(root.ID)
	}
	s.agents.mu.Unlock()

	return s.startTreeAgent(ctx, root)
}

func (a *treeAgents) stale(rootID int64) bool {
	a.mu.Lock()
	defer a.mu.Unlock()

	entry := a.byRoot[rootID]

	return entry != nil && entry.process != nil && entry.process.Stale()
}
