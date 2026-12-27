package daemon

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.uber.org/zap"

	"github.com/pilat/coagent/internal/logger"
)

const (
	agentIdlePoll      = 15 * time.Second
	agentIdleLimit     = 30 * time.Minute
	agentReadIdleLimit = time.Minute
)

func (s *Service) startIdleAgents() {
	s.life.Go("daemon.agent", func(ctx context.Context) {
		tick := time.NewTicker(agentIdlePoll)
		defer tick.Stop()

		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
				for _, root := range s.agents.roots() {
					if err := s.stopIdleAgent(ctx, root); err != nil && ctx.Err() == nil {
						logger.Ctx(ctx).
							Named("daemon.agent").
							Warn("stop_idle_agent", zap.Int64("root_id", root), zap.Error(err))
					}
				}
			}
		}
	})
}

func (s *Service) stopIdleAgent(ctx context.Context, rootID int64) error {
	busy, err := s.treeBusy(ctx, rootID)
	if err != nil || busy {
		s.agents.use(rootID)
		return err
	}

	if !s.agents.idle(rootID) {
		return nil
	}

	unlock, err := s.trees.lock(ctx, rootID)
	if err != nil {
		return err
	}
	defer unlock()

	_, err = s.retireIdleAgent(ctx, rootID, (*treeAgent).idle)
	if errors.Is(err, errNeighbourBusy) {
		return nil
	}

	return err
}

// Callers hold the tree lock; reads and age are checked under the retirement lock.
func (s *Service) retireIdleAgent(
	ctx context.Context,
	rootID int64,
	eligible func(*treeAgent) bool,
) (*treeAgent, error) {
	busy, err := s.treeBusy(ctx, rootID)
	if err != nil {
		s.agents.use(rootID)
		return nil, err
	}

	s.agents.mu.Lock()
	defer s.agents.mu.Unlock()

	entry := s.agents.byRoot[rootID]
	if entry == nil {
		return s.agents.leaving[rootID], nil
	}

	if busy {
		entry.use()
		return nil, errNeighbourBusy
	}

	if entry.reads != 0 || eligible != nil && !eligible(entry) {
		return nil, errNeighbourBusy
	}

	return s.agents.retire(rootID), nil
}

func (s *Service) treeBusy(ctx context.Context, rootID int64) (bool, error) {
	if s.processRecoveryPending(rootID) {
		return true, nil
	}

	tree, err := s.loadTree(ctx, rootID)
	if err != nil {
		return false, err
	}

	if len(s.liveRunners(tree)) != 0 {
		return true, nil
	}

	processes, err := s.processStore.ListRunningByRoot(ctx, rootID)
	if err != nil {
		return false, fmt.Errorf("list live processes for tree %d: %w", rootID, err)
	}

	if len(processes) != 0 {
		return true, nil
	}

	for id := range tree.byID {
		sleeps, err := s.schedules.PendingSleeps(ctx, id)
		if err != nil {
			return false, fmt.Errorf("list pending sleeps for session %d: %w", id, err)
		}

		if len(sleeps) != 0 {
			return true, nil
		}
	}

	return false, nil
}

func (a *treeAgents) roots() []int64 {
	a.mu.Lock()
	defer a.mu.Unlock()

	roots := make([]int64, 0, len(a.byRoot))
	for root := range a.byRoot {
		roots = append(roots, root)
	}

	return roots
}

func (a *treeAgents) reading(entry *treeAgent) func() {
	a.mu.Lock()
	entry.reads++
	entry.use()
	a.mu.Unlock()

	return func() {
		a.mu.Lock()
		entry.reads--
		entry.use()
		a.mu.Unlock()
	}
}

func (a *treeAgents) use(rootID int64) {
	a.mu.Lock()
	defer a.mu.Unlock()

	if entry := a.byRoot[rootID]; entry != nil {
		entry.use()
	}
}

func (a *treeAgents) idle(rootID int64) bool {
	a.mu.Lock()
	defer a.mu.Unlock()

	entry := a.byRoot[rootID]

	return entry != nil && entry.idle()
}

func (e *treeAgent) use() {
	e.lastUse = time.Now()
}

func (e *treeAgent) idle() bool {
	limit := agentReadIdleLimit
	if e.ran {
		limit = agentIdleLimit
	}

	return e.reads == 0 && time.Since(e.lastUse) >= limit
}
