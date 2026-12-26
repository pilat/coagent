package processsupervisor

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"time"

	"go.uber.org/zap"

	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/sessionwire"
)

func (s *Supervisor) supervise(ctx context.Context, launched *Process) {
	natural, exitCode := s.waitForExit(ctx, launched)
	s.joinGuardian(launched)

	if err := launched.collector.Close(); err != nil {
		natural = sessionwire.ProcessStateOutputDrainTimeout
		exitCode = nil
	}

	if natural == sessionwire.ProcessStateOutputDrainTimeout {
		exitCode = nil
	}

	if launched.collector.overflowed() {
		natural = sessionwire.ProcessStateOutputLimitExceeded
		exitCode = nil
	}

	end := sessionwire.ProcessEnd{
		State:      natural,
		ExitCode:   exitCode,
		OutputSize: launched.collector.Size(),
		Preview:    OutputPreview(launched.record.OutputPath),
	}

	s.mu.Lock()
	end.HostIntent = launched.intent
	recordAfter := launched.recordAfter
	s.mu.Unlock()

	if recordAfter != nil {
		<-recordAfter
	}

	launched.result, launched.err = finalizeWithRetry(
		ctx,
		launched.ledger,
		launched.record.SessionID,
		launched.record.ID,
		end,
	)
	if launched.err != nil {
		logger.Ctx(ctx).Named("processsupervisor.supervise").Warn(
			"process_finalize_failed", zap.String("process", launched.record.ID), zap.Error(launched.err),
		)
	}
}

func (s *Supervisor) waitForExit(ctx context.Context, launched *Process) (sessionwire.ProcessState, *int) {
	timer := time.NewTimer(time.Until(launched.record.Deadline))
	defer timer.Stop()

	flush := time.NewTicker(outputSizeFlush)
	defer flush.Stop()

	waitErr := make(chan error, 1)
	go func() { waitErr <- launched.cmd.Wait() }()

	for {
		select {
		case err := <-waitErr:
			state, exitCode := classifyExit(err)
			if errors.Is(err, exec.ErrWaitDelay) {
				_ = killProcessGroup(launched.processGroup)
			}

			return state, exitCode
		case <-timer.C:
			launched.stop(sessionwire.ProcessIntentDeadline)

			<-waitErr //nolint:errcheck // the deadline decides the outcome, not the exit error

			return sessionwire.ProcessStateTimedOut, nil
		case <-flush.C:
			if err := launched.ledger.UpdateProcessOutput(
				ctx,
				launched.record.SessionID,
				launched.record.ID,
				launched.collector.Size(),
			); err != nil {
				logger.Ctx(ctx).Named("processsupervisor.supervise").Warn(
					"output_size_update_failed", zap.String("process", launched.record.ID), zap.Error(err),
				)
			}
		}
	}
}

func (s *Supervisor) joinGuardian(launched *Process) {
	// The group id can be reused as soon as the guardian's Wait returns.
	s.mu.Lock()
	launched.reaped = true
	s.mu.Unlock()

	_ = launched.leaseWriter.Close()
	_ = launched.guardian.Wait()
}

func classifyExit(err error) (sessionwire.ProcessState, *int) {
	if errors.Is(err, exec.ErrWaitDelay) {
		return sessionwire.ProcessStateOutputDrainTimeout, nil
	}

	code := 0
	if err == nil {
		return sessionwire.ProcessStateCompleted, &code
	}

	if exitErr, ok := errors.AsType[*exec.ExitError](err); ok {
		failed := exitErr.ExitCode()

		return sessionwire.ProcessStateFailed, &failed
	}

	return sessionwire.ProcessStateOutputDrainTimeout, nil
}

// Only an uncommitted terminalization is retried; a committed completion must never be replayed.
func finalizeWithRetry(
	ctx context.Context,
	ledger Ledger,
	sessionID int64,
	processID string,
	end sessionwire.ProcessEnd,
) (sessionwire.Process, error) {
	var err error

	for attempt := range finalizeAttempts {
		var finalized sessionwire.Process

		finalized, err = ledger.FinalizeProcess(ctx, sessionID, processID, end)
		if err == nil {
			return finalized, nil
		}

		if attempt == finalizeAttempts-1 {
			break
		}

		select {
		case <-ctx.Done():
			return sessionwire.Process{}, fmt.Errorf("finalize process: %w", ctx.Err())
		case <-time.After(finalizeRetryDelay):
		}
	}

	return sessionwire.Process{}, fmt.Errorf("finalize process after retries: %w", err)
}
