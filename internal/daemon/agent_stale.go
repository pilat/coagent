package daemon

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/pilat/coagent/internal/sessionwire"
)

const neighbourEndTimeout = 30 * time.Second

func (s *Service) startRunAgent(
	ctx context.Context,
	root *sessionwire.SessionRecord,
	current *runner,
) (*treeAgent, error) {
	if err := s.checkBoxFolder(ctx, root); err != nil {
		return nil, err
	}

	if !s.agents.projectStale(root.ProjectID) {
		return s.startTreeAgent(ctx, root)
	}

	busy, err := s.runAgentBusy(ctx, root.ID, current)
	if err != nil {
		return nil, err
	}

	if busy {
		return s.startTreeAgent(ctx, root)
	}

	ended, err := s.endIdleAgents(ctx, s.agents.neighbours(root))
	if err != nil {
		return nil, err
	}

	if !ended {
		return s.startTreeAgent(ctx, root)
	}

	s.agents.mu.Lock()

	entry := s.agents.byRoot[root.ID]
	if entry != nil && entry.reads == 0 {
		s.agents.retire(root.ID)
	}
	s.agents.mu.Unlock()

	return s.startTreeAgent(ctx, root)
}

func (s *Service) runAgentBusy(ctx context.Context, rootID int64, current *runner) (bool, error) {
	tree, err := s.loadTree(ctx, rootID)
	if err != nil {
		return false, err
	}

	return s.treeOccupied(ctx, tree, current)
}

func (s *Service) treeOccupied(ctx context.Context, tree *tree, current *runner) (bool, error) {
	if s.processRecoveryPending(tree.rootID) {
		return true, nil
	}

	for _, live := range s.liveRunners(tree) {
		if live != current {
			return true, nil
		}
	}

	processes, err := s.processStore.ListRunningByRoot(ctx, tree.rootID)
	if err != nil {
		return false, fmt.Errorf("list processes before replacing tree %d agent: %w", tree.rootID, err)
	}

	s.agents.mu.Lock()
	defer s.agents.mu.Unlock()

	entry := s.agents.byRoot[tree.rootID]

	return len(processes) != 0 || entry != nil && entry.reads != 0, nil
}

// endIdleAgents reports whether every given agent has left its box; it stops at the first one at work.
func (s *Service) endIdleAgents(ctx context.Context, agents []projectAgent) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, neighbourEndTimeout)
	defer cancel()

	for _, neighbour := range agents {
		entry, err := s.endIdleNeighbour(ctx, neighbour)
		if errors.Is(err, errNeighbourBusy) {
			return false, nil
		}

		if err != nil {
			return false, err
		}

		if entry == nil {
			continue
		}

		select {
		case <-entry.gone:
		case <-ctx.Done():
			return false, nil
		}
	}

	return true, nil
}

func (s *Service) endIdleNeighbour(ctx context.Context, neighbour projectAgent) (*treeAgent, error) {
	s.agents.mu.Lock()
	present := s.agents.byRoot[neighbour.rootID] == neighbour.entry
	s.agents.mu.Unlock()

	if !present {
		return neighbour.entry, nil
	}

	// Two stale trees may try to end each other while holding their own locks.
	unlock, free := s.trees.tryLock(neighbour.rootID)
	if !free {
		return nil, errNeighbourBusy
	}
	defer unlock()

	busy, err := s.runAgentBusy(ctx, neighbour.rootID, nil)
	if err != nil {
		s.agents.use(neighbour.rootID)
		return nil, err
	}

	return s.retireIdleAgent(neighbour.rootID, busy, nil)
}

// A box can keep a removed folder mounted, so only the host can tell that it is gone.
func (s *Service) checkBoxFolder(ctx context.Context, root *sessionwire.SessionRecord) error {
	workDir, err := s.store.GetProjectWorkDir(ctx, root.ProjectID)
	if err != nil {
		return fmt.Errorf("load work directory for tree %d: %w", root.ID, err)
	}

	if err := s.environments.CheckFolder(ctx, workDir); err != nil {
		return fmt.Errorf("resolve project root: %w", err)
	}

	return nil
}
