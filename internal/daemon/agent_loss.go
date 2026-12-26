package daemon

import (
	"context"
	"errors"
	"fmt"

	"go.uber.org/zap"

	"github.com/pilat/coagent/internal/agentserver"
	"github.com/pilat/coagent/internal/logger"
)

const agentLossNotice = "the session's agent ended unexpectedly three times in a row"

func (a *treeAgents) finished(rootID int64) {
	a.clearLosses(rootID)
	a.mu.Lock()
	defer a.mu.Unlock()

	if entry := a.byRoot[rootID]; entry != nil {
		entry.ran = true
		entry.use()
	}
}

func (a *treeAgents) clearLosses(rootID int64) {
	a.mu.Lock()
	defer a.mu.Unlock()

	delete(a.losses, rootID)
}

func (a *treeAgents) exhausted(rootID int64) bool {
	a.mu.Lock()
	defer a.mu.Unlock()

	return a.losses[rootID] >= agentLossLimit
}

func (s *Service) agentLost(rootID int64, gone <-chan struct{}) {
	tree, err := s.loadTree(s.life.ctx, rootID)
	if err != nil {
		logger.Ctx(s.life.ctx).
			Named("daemon.agent").
			Error("load_lost_tree", zap.Int64("root_id", rootID), zap.Error(err))

		return
	}

	runners := s.liveRunners(tree)

	s.life.Go("daemon.recovery", func(ctx context.Context) {
		<-gone

		if s.serviceEnding() || ctx.Err() != nil {
			return
		}

		logger.Ctx(ctx).Named("daemon.agent").Warn("agent_lost", zap.Int64("root_id", rootID))

		ending, err := s.lockTreeEnding(ctx, rootID)
		if err != nil {
			return
		}

		ending.end()
		joinRunners(runners)

		if !s.processRecoveryPending(rootID) {
			return
		}

		if s.agents.exhausted(rootID) {
			s.reportAgentLoss(ctx, rootID, errors.New(agentLossNotice))
			return
		}

		if err := s.recoverTreeProcesses(ctx, rootID); err != nil {
			s.reportAgentLoss(ctx, rootID, err)
			return
		}

		s.resumeRecoveredTree(rootID)
	})
}

func (s *Service) reportAgentLoss(ctx context.Context, rootID int64, recoveryErr error) {
	log := logger.Ctx(ctx).Named("daemon.agent")

	if errors.Is(recoveryErr, errTreeSettled) || errors.Is(recoveryErr, agentserver.ErrAgentEnded) {
		return
	}

	unlock, err := s.trees.lock(ctx, rootID)
	if err != nil {
		return
	}
	defer unlock()

	if ctx.Err() != nil || !s.processRecoveryPending(rootID) {
		return
	}

	root, err := s.store.GetSession(ctx, rootID)
	if err != nil {
		log.Error("report_agent_loss", zap.Int64("root_id", rootID), zap.Error(err))
		return
	}

	if s.agents.exhausted(rootID) {
		s.agents.clearLosses(rootID)
	}

	if err := s.reportProcessRecoveryFailure(ctx, root, recoveryErr); err != nil {
		log.Error("report_agent_loss", zap.Int64("root_id", rootID), zap.Error(err))
	}
}

func (s *Service) awaitRecoveryRunners(ctx context.Context, rootID int64) error {
	unlock, err := s.trees.lock(ctx, rootID)
	if err != nil {
		return err
	}

	if !s.processRecoveryPending(rootID) {
		unlock()
		return errTreeSettled
	}

	tree, err := s.loadTree(ctx, rootID)
	if err != nil {
		unlock()
		return err
	}

	runners := s.liveRunners(tree)

	unlock()

	for _, runner := range runners {
		select {
		case <-runner.Done():
		case <-ctx.Done():
			return fmt.Errorf("join lost runners for tree %d: %w", rootID, ctx.Err())
		}
	}

	return nil
}

func (s *Service) settleTreeCalls(ctx context.Context, rootID int64) error {
	tree, err := s.loadTree(ctx, rootID)
	if err != nil {
		return err
	}

	for _, record := range tree.byID {
		if err := s.settleSessionCalls(ctx, record); err != nil {
			return err
		}
	}

	return nil
}

func (s *Service) serviceEnding() bool {
	select {
	case <-s.ending:
		return true
	default:
		return false
	}
}
