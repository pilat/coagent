package daemon

import (
	"context"
	"fmt"
	"time"

	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/tool"
	"github.com/pilat/coagent/internal/transcript"
)

const interruptedCallNotice = "⚠️ This tool call was interrupted before completion (e.g., daemon restart) " +
	"and was not re-executed — the operation may have partially completed. " +
	"Check the current state before retrying."

// Start re-establishes in-flight children and re-delivers undelivered completions
// after a restart. Only PASS 0 blocks; the resumes run asynchronously.
func (s *Service) Start(ctx context.Context) error {
	if !s.life.enter() {
		return errDaemonShuttingDown
	}

	defer s.life.leave()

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

	if err := s.recoverProcesses(ctx); err != nil {
		return fmt.Errorf("list background processes for startup recovery: %w", err)
	}

	if err := s.reconcileArmedBudgets(ctx); err != nil {
		return err
	}

	if err := s.settleUnresolvedCalls(ctx); err != nil {
		return err
	}

	s.startWake()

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
		if _, err := s.cancelSessionSubtreeProcesses(
			cleanupCtx, record.ID, sessionwire.ProcessIntentSessionKilled,
		); err != nil {
			return fmt.Errorf("cancel processes for interrupted kill %d: %w", record.ID, err)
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
		s.killDescendants(cleanupCtx, record.ID, 0)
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

		if stop, owed := owedStops[rec.ID]; owed {
			if err := s.stopTreeCleanup(ctx, rec.ID, stopTreeOptions{keepRootStopping: true}); err != nil {
				return fmt.Errorf("recover stopping session %d: %w", rec.ID, err)
			}

			cancelled, err := s.recoveredStopCancellationCount(ctx, rec.ID, stop.ReceivedAt)
			if err != nil {
				return err
			}

			if err := s.completeExplicitStop(ctx, rec.ID, stop.InputID, cancelled); err != nil {
				return fmt.Errorf("recover explicit stop for session %d: %w", rec.ID, err)
			}

			continue
		}

		if err := s.stopTreeCleanup(ctx, rec.ID, stopTreeOptions{}); err != nil {
			return fmt.Errorf("recover stopping session %d: %w", rec.ID, err)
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
			cancelled, err := s.recoveredStopCancellationCount(ctx, rec.ID, stop.ReceivedAt)
			if err != nil {
				return err
			}

			if err := s.completeExplicitStop(ctx, rec.ID, stop.InputID, cancelled); err != nil {
				return fmt.Errorf("converge explicit stop for session %d: %w", rec.ID, err)
			}
		}
	}

	return nil
}

// orphanSweepCandidate skips lifecycles this pass does not own: /stop settles a
// parked tree from the same durable set, and killed or finished is not resumed.
func orphanSweepCandidate(rec *sessionwire.SessionRecord) bool {
	if rec.KilledAt != nil {
		return false
	}

	return rec.Status == sessionwire.SessionStatusActive ||
		rec.Status == sessionwire.SessionStatusSuspended ||
		rec.Status == sessionwire.SessionStatusError
}

func orphanedCallNotice(_ string) string {
	return "The daemon restarted while this call was out with the world, and its producer did not survive. " +
		"The outcome is unknown — check the current state before retrying."
}

func (s *Service) settleUnresolvedCalls(ctx context.Context) error {
	records, err := s.store.ListAllSessions(ctx)
	if err != nil {
		return fmt.Errorf("list sessions for call recovery: %w", err)
	}

	for _, record := range records {
		if !orphanSweepCandidate(record) {
			continue
		}

		messages, err := s.store.LoadActiveMessages(ctx, record.ID)
		if err != nil {
			return fmt.Errorf("load interrupted transcript %d: %w", record.ID, err)
		}

		calls, err := transcript.UnresolvedStoredCalls(messages)
		if err != nil {
			return fmt.Errorf("scan interrupted transcript %d: %w", record.ID, err)
		}
		var external, internal []transcript.PendingToolCall

		for _, call := range calls {
			if tool.IsExternalCall(call.Name) {
				external = append(external, call)
			} else {
				internal = append(internal, call)
			}
		}

		if len(external) > 0 {
			owners, err := s.callOwners(ctx, record.ID)
			if err != nil {
				return err
			}

			for _, call := range external {
				if owners[call.ID] == call.Name {
					continue
				}

				if _, err := s.store.Enqueue(ctx, sessionstore.Input{
					SessionID: record.ID,
					Source:    sessionwire.InputSourceCallResult,
					Content: orphanedCallNotice(
						call.Name,
					),
					Attributes:  map[string]any{"call_id": call.ID, "tool_id": call.Name},
					DeliveryKey: "orphan:" + call.ID,
				}); err != nil {
					return fmt.Errorf("cancel orphaned call %s: %w", call.ID, err)
				}
			}
		}

		if len(internal) > 0 {
			if err := s.settleCalls(ctx, record.ID, internal, interruptedCallNotice); err != nil {
				return fmt.Errorf("settle interrupted tools %d: %w", record.ID, err)
			}
		}
	}

	return nil
}
