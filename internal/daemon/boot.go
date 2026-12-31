package daemon

import (
	"context"
	"fmt"
	"time"

	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionwire"
)

// Start re-establishes in-flight children and re-delivers undelivered completions
// after a restart. Only PASS 0 blocks; the resumes run asynchronously.
func (s *Service) Start(ctx context.Context) error {
	if !s.life.enter() {
		return errDaemonShuttingDown
	}

	defer s.life.leave()

	if err := s.environments.PrepareBoxes(ctx); err != nil {
		return fmt.Errorf("prepare boxes: %w", err)
	}

	// Must precede the sweep: a session left mid-clear or mid-kill by the previous
	// run would otherwise be resumed in that half-torn state.
	if err := s.finishInterruptedKills(ctx); err != nil {
		return fmt.Errorf("finish interrupted kills: %w", err)
	}

	// Finish durable stops before recovery can restart their trees.
	records, err := s.store.ListAllSessions(ctx)
	if err != nil {
		return fmt.Errorf("list sessions for stop recovery: %w", err)
	}

	owedStops := make(map[int64]sessionstore.InterruptedExplicitStop)

	stops, selectErr := s.store.SelectInterruptedExplicitStops(ctx)
	if selectErr != nil {
		return fmt.Errorf("select interrupted explicit stops: %w", selectErr)
	}

	for _, stop := range stops {
		owedStops[stop.SessionID] = stop
	}

	if err := s.recoverStoppingSessions(ctx, records, owedStops); err != nil {
		return err
	}

	if err := s.convergeStoppedSessions(ctx, records, owedStops); err != nil {
		return err
	}

	if err := s.reconcileArmedBudgets(ctx); err != nil {
		return err
	}

	// Recovery can resume a lost tree, so the global call sweep must finish before agents start.
	if err := s.settleUnresolvedCalls(ctx); err != nil {
		return err
	}

	if err := s.recoverProcesses(ctx); err != nil {
		return fmt.Errorf("list background processes for startup recovery: %w", err)
	}

	if err := s.recoverRuns(ctx); err != nil {
		return fmt.Errorf("recover runs: %w", err)
	}

	s.startWake()
	s.startIdleAgents()

	if !s.life.Go("daemon.recovery", func(ctx context.Context) { s.resumeAfterRestart(ctx, nil) }) {
		return errDaemonShuttingDown
	}

	return nil
}

func (s *Service) recoveredStopCancellationCount(
	ctx context.Context,
	rootID int64,
	since time.Time,
) (int, error) {
	count, err := s.processStore.CountTerminalByIntentSince(
		ctx, rootID, sessionwire.ProcessIntentSessionStopped, since,
	)
	if err != nil {
		return 0, fmt.Errorf("count stopped processes for session %d: %w", rootID, err)
	}

	return count, nil
}

// The terminating fence survives crashes, so cleanup can safely rerun before recovery.
func (s *Service) finishInterruptedKills(ctx context.Context) error {
	records, err := s.store.ListAllSessions(ctx)
	if err != nil {
		return fmt.Errorf("list sessions for kill recovery: %w", err)
	}

	interrupted := make([]*sessionwire.SessionRecord, 0)

	for _, rec := range records {
		if rec.Status == sessionwire.SessionStatusTerminating && rec.KilledAt == nil {
			interrupted = append(interrupted, rec)
		}
	}

	if len(interrupted) == 0 {
		return nil
	}

	cleanupCtx := context.WithoutCancel(ctx)

	for _, record := range interrupted {
		if err := s.settleInterruptedKill(cleanupCtx, record.ID); err != nil {
			return err
		}
	}

	for _, record := range interrupted {
		cancelled, err := s.processStore.CountTerminalByIntentSince(
			cleanupCtx, record.ID, sessionwire.ProcessIntentSessionKilled, record.UpdatedAt,
		)
		if err != nil {
			return fmt.Errorf("count processes for interrupted kill %d: %w", record.ID, err)
		}

		if _, err := s.store.MarkSessionKilledWithOutput(
			cleanupCtx, record.ID, cancelled,
		); err != nil {
			return fmt.Errorf("finish killed session %d: %w", record.ID, err)
		}

		s.removeSchedules(cleanupCtx, record.ID)
		s.killDescendants(cleanupCtx, record.ID)
	}

	return nil
}

func (s *Service) recoverStoppingSessions(
	ctx context.Context,
	records []*sessionwire.SessionRecord,
	owedStops map[int64]sessionstore.InterruptedExplicitStop,
) error {
	stopping := make(map[int64]bool)

	for _, rec := range records {
		if rec.Status == sessionwire.SessionStatusStopping {
			stopping[rec.ID] = true
		}
	}

	for _, rec := range records {
		if !stopping[rec.ID] || stopping[rec.ParentID] {
			continue
		}

		stop, owed := owedStops[rec.ID]
		if err := s.finishInterruptedStop(ctx, rec.ID, stop, owed); err != nil {
			return err
		}
	}

	return nil
}

func (s *Service) convergeStoppedSessions(
	ctx context.Context,
	records []*sessionwire.SessionRecord,
	owedStops map[int64]sessionstore.InterruptedExplicitStop,
) error {
	for _, rec := range records {
		if rec.Status != sessionwire.SessionStatusStopped {
			continue
		}

		if stop, owed := owedStops[rec.ID]; owed {
			if err := s.completeRecoveredStop(ctx, stop); err != nil {
				return err
			}
		}
	}

	return nil
}

func (s *Service) completeRecoveredStop(ctx context.Context, stop sessionstore.InterruptedExplicitStop) error {
	unlock, err := s.lockSessionTree(ctx, stop.SessionID)
	if err != nil {
		return err
	}
	defer unlock()

	cancelled, err := s.recoveredStopCancellationCount(ctx, stop.SessionID, stop.ReceivedAt)
	if err != nil {
		return err
	}

	if err := s.completeExplicitStop(ctx, stop.SessionID, stop.InputID, cancelled); err != nil {
		return recoveredStopError(ctx, stop.SessionID, fmt.Errorf("converge explicit stop: %w", err))
	}

	return nil
}
