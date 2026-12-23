package daemon

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"go.uber.org/zap"

	"github.com/pilat/coagent/internal/agentserver"
	"github.com/pilat/coagent/internal/backgroundprocess"
	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/orchestrator"
	"github.com/pilat/coagent/internal/sessionwire"
)

var errTreeSettled = errors.New("tree process recovery is already settled")

type processLedger struct {
	backgroundprocess.Store
	life *lifetime
}

func (s processLedger) InsertProcess(ctx context.Context, process sessionwire.Process) error {
	if s.life.closed() {
		return errDaemonShuttingDown
	}

	if err := s.Store.InsertProcess(ctx, process); err != nil {
		return fmt.Errorf("register process %s: %w", process.ID, err)
	}

	return nil
}

// Recovery waits outside the caller's tree fence and leaves the asking input pending.
func (s *Service) processesSettled(ctx context.Context, rec *sessionwire.SessionRecord) (bool, error) {
	rootID := sessionRootID(rec)
	if !s.processRecoveryPending(rootID) {
		return true, nil
	}

	if !s.agents.exhausted(rootID) {
		s.startProcessRecovery(rec.ID)
	}

	return false, nil
}

func (s *Service) processRecoveryPending(rootID int64) bool {
	_, pending := s.unrecovered.Load(rootID)
	return pending
}

func (s *Service) reportProcessRecoveryFailure(ctx context.Context, rec *sessionwire.SessionRecord, err error) error {
	if rec.ParentID != 0 {
		return fmt.Errorf("start subagent %d: %w", rec.ID, err)
	}

	s.reportSessionUnstarted(ctx, rec.ID, err)
	s.signalOutcome(ctx, rec.ID, orchestrator.SignalError, 0, orchestrator.Actor{})
	s.publishIdle(rec.ID)

	return nil
}

func (s *Service) cancelSessionSubtreeProcesses(
	ctx context.Context,
	sessionID int64,
	intent sessionwire.ProcessIntent,
	ending *treeEnding,
) (int, error) {
	tree, err := s.loadTree(ctx, sessionID)
	if err != nil {
		return 0, err
	}

	sessionIDs, err := tree.subtree(sessionID)
	if err != nil {
		return 0, err
	}

	count, recordErr := s.processes.RecordCancel(ctx, sessionIDs, intent)

	joinErr := ending.outsideFence(ctx, func() error {
		return s.agents.server.CancelProcesses(ctx, tree.rootID, sessionIDs, intent)
	})
	if joinErr != nil {
		return count, errors.Join(recordErr, fmt.Errorf("cancel subtree processes: %w", joinErr))
	}

	settleErr := s.processes.SettleCancelled(ctx, sessionIDs, intent)

	return count, errors.Join(recordErr, settleErr)
}

func (s *Service) recoverProcesses(ctx context.Context) error {
	running, err := s.processStore.ListRunning(ctx)
	if err != nil {
		return fmt.Errorf("list leftover processes: %w", err)
	}

	roots := make(map[int64]struct{})

	for _, process := range running {
		roots[process.RootSessionID] = struct{}{}
	}

	var workers sync.WaitGroup

	for rootID := range roots {
		s.unrecovered.Store(rootID, true)
		workers.Go(func() {
			if err := s.recoverTreeProcesses(ctx, rootID); err != nil {
				logger.Ctx(ctx).
					Named("daemon.process").
					Error("recover_tree_processes", zap.Int64("root_id", rootID), zap.Error(err))
			}
		})
	}

	workers.Wait()

	return nil
}

func (s *Service) recoverTreeProcesses(ctx context.Context, rootID int64) error {
	if err := s.awaitRecoveryRunners(ctx, rootID); err != nil {
		return err
	}

	processes, err := s.startRecoveryAgent(ctx, rootID)
	if err != nil {
		return err
	}

	if err := s.recoverProcessRows(ctx, rootID, processes); err != nil {
		return fmt.Errorf("recover processes for tree %d: %w", rootID, err)
	}

	return nil
}

func (s *Service) recoverProcessRows(ctx context.Context, rootID int64, processes []sessionwire.Process) error {
	var previews map[string]sessionwire.OutputPreview

	if len(processes) != 0 {
		var err error

		previews, err = s.agents.server.RecoverProcesses(ctx, rootID, processes)
		if err != nil {
			return fmt.Errorf("confirm old process groups: %w", err)
		}
	}

	unlock, err := s.trees.lock(ctx, rootID)
	if err != nil {
		return err
	}
	defer unlock()

	if !s.processRecoveryPending(rootID) {
		return errTreeSettled
	}

	if _, err := s.processes.InterruptNonterminal(ctx, processes, previews); err != nil {
		return fmt.Errorf("interrupt nonterminal processes: %w", err)
	}

	if err := s.settleTreeCalls(ctx, rootID); err != nil {
		return err
	}

	s.unrecovered.Delete(rootID)

	return nil
}

func (s *Service) startProcessRecovery(sessionID int64) {
	if s.recoveries.begin(sessionID) && !s.life.Go("daemon.recovery", func(ctx context.Context) {
		defer s.recoveries.end(sessionID, func() { s.startProcessRecovery(sessionID) })

		s.retryProcessRecovery(ctx, sessionID)
	}) {
		s.recoveries.end(sessionID, nil)
	}
}

func (s *Service) retryProcessRecovery(ctx context.Context, sessionID int64) {
	log := logger.Ctx(ctx).Named("daemon.process")

	record, err := s.store.GetSession(ctx, sessionID)
	if err != nil {
		log.Error("load_recovery_session", zap.Int64("session_id", sessionID), zap.Error(err))
		return
	}

	rootID := sessionRootID(record)

	recoveryErr := s.recoverTreeProcesses(ctx, rootID)
	if errors.Is(recoveryErr, agentserver.ErrAgentEnded) {
		return
	}

	unlock, err := s.trees.lock(ctx, rootID)
	if err != nil {
		return
	}

	if ctx.Err() != nil {
		unlock()
		return
	}

	if recoveryErr != nil && !errors.Is(recoveryErr, errTreeSettled) && s.processRecoveryPending(rootID) {
		record, err = s.store.GetSession(ctx, rootID)
		if err == nil {
			err = s.reportProcessRecoveryFailure(ctx, record, recoveryErr)
		}
	} else {
		err = s.startLocked(ctx, sessionID)
	}

	unlock()

	_, refused := errors.AsType[refusal](err)
	if err != nil && ctx.Err() == nil && !refused {
		log.Error("resume_recovery_session", zap.Int64("session_id", sessionID), zap.Error(err))
	}

	if recoveryErr == nil {
		s.resumeRecoveredTree(rootID)
	}
}

func (s *Service) startRecoveryAgent(ctx context.Context, rootID int64) ([]sessionwire.Process, error) {
	unlock, err := s.trees.lock(ctx, rootID)
	if err != nil {
		return nil, err
	}
	defer unlock()

	if !s.processRecoveryPending(rootID) {
		return nil, errTreeSettled
	}

	if s.life.closed() {
		return nil, errDaemonShuttingDown
	}

	processes, err := s.processStore.ListRunningByRoot(ctx, rootID)
	if err != nil {
		return nil, fmt.Errorf("list leftover processes for tree %d: %w", rootID, err)
	}

	if len(processes) == 0 {
		return processes, nil
	}

	root, err := s.store.GetSession(ctx, rootID)
	if err != nil {
		return nil, fmt.Errorf("load tree %d before process recovery: %w", rootID, err)
	}

	if _, err := s.startTreeAgent(ctx, root); err != nil {
		return nil, errors.New(sessionwire.AssemblyErrorText(err.Error()))
	}

	return processes, nil
}
