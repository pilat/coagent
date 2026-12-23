package daemon

import (
	"context"
	"fmt"
	"slices"

	"github.com/pilat/coagent/internal/budget"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionwire"
)

type treeEnding struct {
	service *Service
	rootID  int64
	fence   func()
	unlock  func()
}

func (s *Service) lockTreeEnding(ctx context.Context, sessionID int64) (*treeEnding, error) {
	record, err := s.store.GetSession(ctx, sessionID)
	if err != nil {
		return nil, fmt.Errorf("load ending tree: %w", err)
	}

	rootID := sessionRootID(record)

	unlock, err := s.endings.lock(ctx, rootID)
	if err != nil {
		return nil, err
	}

	fence, err := s.trees.lock(ctx, rootID)
	if err != nil {
		unlock()
		return nil, err
	}

	return &treeEnding{
		service: s,
		rootID:  rootID,
		fence:   fence,
		unlock:  unlock,
	}, nil
}

func (e *treeEnding) outsideFence(ctx context.Context, wait func() error) error {
	e.fence()

	err := wait()
	fence, lockErr := e.service.trees.lock(context.WithoutCancel(ctx), e.rootID)
	e.fence = fence

	if lockErr != nil {
		return fmt.Errorf("reacquire ending fence: %w", lockErr)
	}

	return err
}

func (e *treeEnding) end() {
	e.fence()
	e.unlock()
}

func (s *Service) stopTreeWork(
	ctx context.Context,
	sessionID int64,
	options stopTreeOptions,
	ending *treeEnding,
) (*stopPlan, error) {
	var covered []int64

	for {
		plan, err := s.beginStop(ctx, sessionID)
		if err != nil {
			return nil, fmt.Errorf("begin stop tree: %w", err)
		}

		ids := plan.SessionIDs()
		s.runners.forget(ids)
		runners := s.runners.among(ids)

		if covered != nil && len(runners) == 0 && !slices.ContainsFunc(ids, func(id int64) bool {
			return !slices.Contains(covered, id)
		}) {
			return plan, nil
		}

		// Signal the entire tree before waiting for any one runner: a foreground
		// parent can otherwise keep a child alive while stop is waiting on it.
		for _, rs := range runners {
			rs.Cancel()
		}

		if err := ending.outsideFence(ctx, func() error {
			joinRunners(runners)
			return nil
		}); err != nil {
			return nil, err
		}

		if err := s.stopTreeBackgroundProcesses(ctx, sessionID, options, ending); err != nil {
			return nil, err
		}

		if err := ending.outsideFence(ctx, func() error {
			return s.retireTreeToolResources(ctx, sessionID)
		}); err != nil {
			return nil, err
		}

		covered = ids
	}
}

func joinRunners(runners []*runner) {
	for _, rs := range runners {
		<-rs.Done()
	}
}

func (s *Service) recordFinishedChildren(ctx context.Context, sessionID int64) error {
	t, err := s.loadTree(ctx, sessionID)
	if err != nil {
		return err
	}

	ids, err := t.subtree(sessionID)
	if err != nil {
		return err
	}

	for _, id := range ids {
		links, err := s.links.ListPendingChildLinks(ctx, id)
		if err != nil {
			return fmt.Errorf("load finished children: %w", err)
		}

		for _, link := range links {
			if link.Terminal() && !link.Blocking {
				s.recordBackgroundCompletion(ctx, link)
			}
		}
	}

	return nil
}

func (s *Service) awaitParkTree(ctx context.Context, rootID int64) (*treeEnding, error) {
	for {
		record, err := s.budgets.Get(ctx, rootID)
		switch {
		case err != nil:
			return nil, fmt.Errorf("load budget before park join: %w", err)
		case record.State != budget.Fired:
			return nil, errParkSuperseded
		}

		t, err := s.loadTree(ctx, rootID)
		if err != nil {
			return nil, err
		}

		for _, r := range s.liveRunners(t) {
			select {
			case <-r.Done():
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}

		ending, err := s.lockTreeEnding(ctx, rootID)
		if err != nil {
			return nil, err
		}

		t, err = s.loadTree(ctx, rootID)
		if err != nil {
			ending.end()
			return nil, err
		}

		if len(s.liveRunners(t)) == 0 {
			return ending, nil
		}

		ending.end()
	}
}

func (s *Service) finishInterruptedStop(
	ctx context.Context,
	sessionID int64,
	stop sessionstore.InterruptedExplicitStop,
	owed bool,
) error {
	ending, err := s.lockTreeEnding(ctx, sessionID)
	if err != nil {
		return err
	}
	defer ending.end()

	if err := s.stopTreeCleanup(ctx, sessionID, stopTreeOptions{keepRootStopping: owed}, ending); err != nil {
		return fmt.Errorf("recover stopping session %d: %w", sessionID, err)
	}

	if !owed {
		return nil
	}

	cancelled, err := s.recoveredStopCancellationCount(ctx, sessionID, stop.ReceivedAt)
	if err != nil {
		return err
	}

	if err := s.completeExplicitStop(ctx, sessionID, stop.InputID, cancelled); err != nil {
		return fmt.Errorf("recover explicit stop for session %d: %w", sessionID, err)
	}

	return nil
}

func (s *Service) settleInterruptedKill(ctx context.Context, sessionID int64) error {
	ending, err := s.lockTreeEnding(ctx, sessionID)
	if err != nil {
		return err
	}
	defer ending.end()

	if _, err := s.cancelSessionSubtreeProcesses(
		ctx,
		sessionID,
		sessionwire.ProcessIntentSessionKilled,
		ending,
	); err != nil {
		return fmt.Errorf("cancel processes for interrupted kill %d: %w", sessionID, err)
	}

	return nil
}

func (s *Service) stopTreeBackgroundProcesses(
	ctx context.Context,
	sessionID int64,
	options stopTreeOptions,
	ending *treeEnding,
) error {
	if options.preserveBackgroundProcesses {
		return nil
	}

	cancelled, err := s.cancelSessionSubtreeProcesses(ctx, sessionID, sessionwire.ProcessIntentSessionStopped, ending)
	if err != nil {
		return fmt.Errorf("cancel background processes: %w", err)
	}

	if options.cancelledProcesses != nil {
		*options.cancelledProcesses += cancelled
	}

	return nil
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
		s.agents.release(tree.rootID)
		return nil
	}

	s.agents.mu.Lock()
	entry := s.agents.retire(tree.rootID)
	s.agents.mu.Unlock()

	if entry == nil {
		return nil
	}

	return ending.outsideFence(ctx, func() error {
		<-entry.gone

		return nil
	})
}
