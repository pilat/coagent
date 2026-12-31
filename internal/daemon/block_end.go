package daemon

import (
	"context"
	"errors"
	"fmt"

	"go.uber.org/zap"

	"github.com/pilat/coagent/internal/budget"
	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/pipeline"
	"github.com/pilat/coagent/internal/sessionwire"
)

const (
	interruptedByRestart = "interrupted by a restart of the server"
	sessionStopped       = "its session was stopped"
)

// endSessionBlock moves a run on once the session that carries out one of its blocks has ended it.
// Every other session, and one whose block has ended before, changes nothing.
func (s *Service) endSessionBlock(ctx context.Context, sessionID int64) error {
	execution, err := s.pipelines.SessionExecution(ctx, sessionID)
	if err != nil {
		return fmt.Errorf("look for the block of session %d: %w", sessionID, err)
	}

	if execution.ID == 0 || execution.State != controllerapi.BlockRunning {
		return nil
	}

	end, ended, err := s.blockEnd(ctx, sessionID)
	if err != nil || !ended {
		return err
	}

	return s.endBlock(ctx, execution.ID, end)
}

// settleSessionBlock asks for the end where nobody can act on a failure; the next restart asks again.
func (s *Service) settleSessionBlock(ctx context.Context, sessionID int64) {
	if err := s.endSessionBlock(ctx, sessionID); err != nil {
		logger.Ctx(ctx).Named("daemon.run").Error("end_block_failed",
			zap.Int64("session_id", sessionID), zap.Error(err))
	}
}

func (s *Service) endBlock(ctx context.Context, executionID int64, end pipeline.Output) error {
	progress, err := s.pipelines.EndBlock(ctx, executionID, end)
	if err != nil {
		return fmt.Errorf("carry on after execution %d: %w", executionID, err)
	}

	s.startCommands(ctx, progress)

	return nil
}

// stopSessionBlock ends the block whatever its session looks like: a session parked at its budget counts as working.
func (s *Service) stopSessionBlock(ctx context.Context, sessionID int64) error {
	execution, err := s.pipelines.SessionExecution(ctx, sessionID)
	if err != nil {
		return fmt.Errorf("look for the block of session %d: %w", sessionID, err)
	}

	if execution.ID == 0 {
		return nil
	}

	return s.endBlock(ctx, execution.ID, pipeline.Output{State: controllerapi.BlockStopped, Reason: sessionStopped})
}

func (s *Service) stopStoppedBlock(ctx context.Context, sessionID int64, ending *treeEnding) error {
	needed, err := s.pipelines.SessionNeedsStop(ctx, sessionID)
	if err != nil {
		return fmt.Errorf("check whether session %d still needs stopping: %w", sessionID, err)
	}

	if !needed {
		return nil
	}

	ctx = context.WithoutCancel(ctx)

	cleanupErr := s.stopTreeCleanup(ctx, sessionID, stopTreeOptions{keepRootStopping: true}, ending)

	stoppedErr := s.store.UpdateSessionStatus(ctx, sessionID, sessionwire.SessionStatusStopped)
	if err := errors.Join(cleanupErr, stoppedErr); err != nil {
		return err
	}

	return s.stopSessionBlock(ctx, sessionID)
}

// blockEnd derives from stored rows alone whether a session has ended its block, so a restart can ask again.
func (s *Service) blockEnd(ctx context.Context, sessionID int64) (pipeline.Output, bool, error) {
	record, err := s.store.GetSession(ctx, sessionID)
	if err != nil {
		return pipeline.Output{}, false, fmt.Errorf("load the session of a block: %w", err)
	}

	if record.KilledAt != nil {
		return pipeline.Output{State: controllerapi.BlockStopped, Reason: "its session was killed"}, true, nil
	}

	switch record.Status {
	case sessionwire.SessionStatusStopped:
		return s.stoppedBlockEnd(ctx, sessionID)
	case sessionwire.SessionStatusError:
		reason, err := s.store.LatestMessage(ctx, sessionID)
		if err != nil {
			return pipeline.Output{}, false, fmt.Errorf("load why a block failed: %w", err)
		}

		return pipeline.Output{State: controllerapi.BlockFailed, Reason: reason}, true, nil
	case sessionwire.SessionStatusCompleted:
		return s.answeredBlockEnd(ctx, sessionID)
	case sessionwire.SessionStatusActive, sessionwire.SessionStatusSuspended, sessionwire.SessionStatusStopping,
		sessionwire.SessionStatusTerminating, sessionwire.SessionStatusKilled:
	}

	return pipeline.Output{}, false, nil
}

// stoppedBlockEnd leaves a tree parked at its budget checkpoint in its block: the operator's next message resumes it.
func (s *Service) stoppedBlockEnd(ctx context.Context, sessionID int64) (pipeline.Output, bool, error) {
	record, err := s.budgets.Get(ctx, sessionID)
	if err != nil && !errors.Is(err, budget.ErrNotFound) {
		return pipeline.Output{}, false, fmt.Errorf("load the budget of a block: %w", err)
	}

	if err == nil && record.State == budget.Fired {
		return pipeline.Output{}, false, nil
	}

	return pipeline.Output{State: controllerapi.BlockStopped, Reason: sessionStopped}, true, nil
}

func (s *Service) answeredBlockEnd(ctx context.Context, sessionID int64) (pipeline.Output, bool, error) {
	quiet, err := s.outcomeQuiet(ctx, sessionID)
	if err != nil || !quiet {
		return pipeline.Output{}, false, err
	}

	answer, answered, err := s.store.Answer(ctx, sessionID)
	if err != nil {
		return pipeline.Output{}, false, fmt.Errorf("load the answer of a block: %w", err)
	}

	if !answered {
		return pipeline.Output{}, false, nil
	}

	return pipeline.Output{State: controllerapi.BlockDone, Text: answer}, true, nil
}

// recoverRuns settles what an earlier server left running: a command cannot be resumed and is never repeated by
// itself; a session may have ended its block right before the server went away.
func (s *Service) recoverRuns(ctx context.Context) error {
	executions, err := s.pipelines.RunningExecutions(ctx)
	if err != nil {
		return fmt.Errorf("list unfinished blocks: %w", err)
	}

	for _, execution := range executions {
		if _, present := s.commands.Load(execution.ID); present {
			continue
		}

		if execution.SessionID != 0 {
			if err := s.settleRecoveredBlock(ctx, execution.SessionID); err != nil {
				return err
			}

			continue
		}

		if err := s.endBlock(ctx, execution.ID, pipeline.Output{
			State: controllerapi.BlockFailed, Reason: interruptedByRestart,
		}); err != nil {
			logger.Ctx(ctx).Named("daemon.run").Error("recover_block_failed",
				zap.Int64("run_id", execution.RunID), zap.String("block", execution.Block), zap.Error(err))
		}
	}

	return nil
}

func (s *Service) settleRecoveredBlock(ctx context.Context, sessionID int64) error {
	unlock, err := s.lockSessionTree(ctx, sessionID)
	if err != nil {
		return err
	}
	defer unlock()

	s.settleSessionBlock(ctx, sessionID)

	return nil
}

// refuseBlockClear keeps a block's session in its run: a replacement would carry out no block.
func (s *Service) refuseBlockClear(ctx context.Context, sessionID int64) error {
	execution, err := s.pipelines.SessionExecution(ctx, sessionID)
	if err != nil {
		return fmt.Errorf("look for the block of session %d: %w", sessionID, err)
	}

	if execution.ID == 0 {
		return nil
	}

	return fmt.Errorf("this session is a block of run #%d; run the block again instead", execution.RunID)
}

func recoveredStopError(ctx context.Context, sessionID int64, err error) error {
	if !errors.Is(err, errStoppedBlockEnd) {
		return err
	}

	logger.Ctx(ctx).Named("daemon.run").Error("end_block_failed",
		zap.Int64("session_id", sessionID), zap.Error(err))

	return nil
}
