package daemon

import (
	"context"
	"fmt"

	"github.com/pilat/coagent/internal/environment"
	"github.com/pilat/coagent/internal/sessionwire"
)

func (s *Service) startRunAgent(
	ctx context.Context,
	root *sessionwire.SessionRecord,
	current *runner,
) (*treeAgent, error) {
	if err := s.checkBoxFolder(ctx, root); err != nil {
		return nil, err
	}

	stale := s.agents.stale(root.ID)
	if stale == nil {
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
	if entry == stale && entry.reads == 0 {
		s.agents.retire(root.ID)
	}
	s.agents.mu.Unlock()

	return s.startTreeAgent(ctx, root)
}

// A box can keep a removed folder mounted, so only the host can tell that it is gone.
func (s *Service) checkBoxFolder(ctx context.Context, root *sessionwire.SessionRecord) error {
	if s.config.UnifiedConfig == nil || !s.config.UnifiedConfig.Sandbox.Enabled {
		return nil
	}

	workDir, err := s.store.GetProjectWorkDir(ctx, root.ProjectID)
	if err != nil {
		return fmt.Errorf("load work directory for tree %d: %w", root.ID, err)
	}

	if err := s.environments.CheckFolder(ctx, workDir); err != nil {
		return fmt.Errorf("resolve project root: %w", err)
	}

	return nil
}

func (a *treeAgents) stale(rootID int64) *treeAgent {
	a.mu.Lock()
	entry := a.byRoot[rootID]

	var process environment.Agent
	if entry != nil {
		process = entry.process
	}
	a.mu.Unlock()

	if process != nil && process.Stale() {
		return entry
	}

	return nil
}
