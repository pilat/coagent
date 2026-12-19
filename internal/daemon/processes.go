package daemon

import (
	"context"
	"errors"
	"fmt"

	"go.uber.org/zap"

	"github.com/pilat/coagent/internal/backgroundprocess"
	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/orchestrator"
	"github.com/pilat/coagent/internal/sessionwire"
)

// ProcessSupervisor joins live owners before the server settles their rows; a kill permanently closes the named sessions.
type ProcessSupervisor interface {
	CancelSessions(ctx context.Context, sessionIDs []int64, intent sessionwire.ProcessIntent) error
	CancelAll(ctx context.Context) error
	RecoverProcesses(ctx context.Context, processes []sessionwire.Process) (map[string]sessionwire.OutputPreview, error)
}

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

// Reopened sessions must inherit their root's durable launch ban before tools exist.
func (s *Service) closeProcessAdmission(ctx context.Context, sessionID int64) error {
	if err := s.supervisor.CancelSessions(ctx, []int64{sessionID}, sessionwire.ProcessIntentSessionKilled); err != nil {
		return fmt.Errorf("close process admission for session %d: %w", sessionID, err)
	}

	return nil
}

// processesSettled retries pending tree recovery before a run and reports a blocked root without consuming its input.
func (s *Service) processesSettled(ctx context.Context, rec *sessionwire.SessionRecord) (bool, error) {
	rootID := sessionRootID(rec)
	if !s.processRecoveryPending(rootID) {
		return true, nil
	}

	if err := s.recoverTreeProcesses(ctx, rootID); err != nil {
		return false, s.reportProcessRecoveryFailure(ctx, rec, err)
	}

	s.resumeRecoveredTree(rootID)

	return true, nil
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

	joinErr := s.supervisor.CancelSessions(ctx, sessionIDs, intent)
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

	byRoot := make(map[int64][]sessionwire.Process)

	for _, process := range running {
		byRoot[process.RootSessionID] = append(byRoot[process.RootSessionID], process)
	}

	for rootID, processes := range byRoot {
		if err := s.recoverProcessRows(ctx, processes); err != nil {
			s.unrecovered.Store(rootID, true)
			logger.Ctx(ctx).
				Named("daemon.process").
				Error("recover_tree_processes", zap.Int64("root_id", rootID), zap.Error(err))
		}
	}

	return nil
}

func (s *Service) recoverTreeProcesses(ctx context.Context, rootID int64) error {
	processes, err := s.processStore.ListRunningByRoot(ctx, rootID)
	if err != nil {
		return fmt.Errorf("list leftover processes for tree %d: %w", rootID, err)
	}

	if err := s.recoverProcessRows(ctx, processes); err != nil {
		return fmt.Errorf("recover processes for tree %d: %w", rootID, err)
	}

	s.unrecovered.Delete(rootID)

	return nil
}

func (s *Service) recoverProcessRows(ctx context.Context, processes []sessionwire.Process) error {
	previews, err := s.supervisor.RecoverProcesses(ctx, processes)
	if err != nil {
		return fmt.Errorf("confirm old process groups: %w", err)
	}

	if _, err := s.processes.InterruptNonterminal(ctx, processes, previews); err != nil {
		return fmt.Errorf("interrupt nonterminal processes: %w", err)
	}

	return nil
}
