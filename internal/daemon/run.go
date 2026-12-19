package daemon

import (
	"context"
	"errors"
	"fmt"

	"go.uber.org/zap"

	"github.com/pilat/coagent/internal/agentserver"
	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/orchestrator"
	"github.com/pilat/coagent/internal/sessionevent"
	"github.com/pilat/coagent/internal/sessionwire"
)

// A stale runnability projection must not spin runners without new input.
const maxEmptyLoopIterations = 3

type runOutcome struct {
	again       bool
	hadInput    bool
	errored     bool
	publishIdle bool
	answered    bool
	suspended   bool
	budgetFired bool
}

func (s *Service) runSession(ctx context.Context, rs *runner) {
	defer s.life.leave()

	var last runOutcome
	defer func() { s.finishRunner(ctx, rs, last, recover()) }()

	rec, err := s.store.GetSession(ctx, rs.sessionID)
	if err != nil {
		return
	}

	s.announceSession(ctx, rs, rec)

	emptyRuns := 0

	for {
		answered := last.answered
		last = s.runOnce(ctx, rs)

		last.answered = last.answered || answered
		if !last.again {
			return
		}

		if last.hadInput {
			emptyRuns = 0
			continue
		}

		emptyRuns++
		if emptyRuns >= maxEmptyLoopIterations {
			logger.Ctx(ctx).Named("daemon.runner").
				Error("session_loop_spin_guard", zap.Int64("session_id", rs.sessionID), zap.Int("empty_runs", emptyRuns))

			return
		}
	}
}

func (s *Service) runOnce(ctx context.Context, rs *runner) runOutcome {
	id := rs.sessionID

	rec, err := s.store.GetSession(ctx, id)
	if err != nil {
		return runOutcome{}
	}

	idle := true

	run, pending, err := s.activateRun(ctx, rs)
	if err != nil {
		s.reportSessionUnstarted(ctx, id, err)

		return runOutcome{errored: true, publishIdle: idle}
	}
	defer s.applier.RestartIfApplied(id)

	result := run.Wait(ctx)

	rs.SetContext(nil)
	s.updateLive(id)

	if result.Panicked {
		return runOutcome{errored: true}
	}

	if result.OpenError != "" {
		s.reportSessionUnstarted(ctx, id, errors.New(result.OpenError))

		return runOutcome{errored: true, publishIdle: idle}
	}

	if result.Skipped {
		return runOutcome{publishIdle: idle}
	}

	s.runners.recordDefer(id, result.DeferNoticeAnnounced)
	var runErr error

	if result.RunError != "" {
		runErr = errors.New(result.RunError)
	}

	runErr = s.settleRunBudget(ctx, rec, result, runErr)

	return s.concludeRun(ctx, rs, result, runErr, runOutcome{hadInput: pending}, idle)
}

func (s *Service) activateRun(ctx context.Context, rs *runner) (*agentserver.Run, bool, error) {
	unlock, err := s.lockSessionTree(ctx, rs.sessionID)
	if err != nil {
		return nil, false, err
	}
	defer unlock()

	rec, err := s.store.GetSession(ctx, rs.sessionID)
	if err != nil {
		return nil, false, fmt.Errorf("load session before construction: %w", err)
	}

	rows, err := s.store.ListPending(ctx, rs.sessionID)
	if err != nil {
		return nil, false, fmt.Errorf("load input before activation: %w", err)
	}

	pending, err := s.pendingRunnable(ctx, rs.sessionID, rows)
	if err != nil {
		return nil, false, err
	}

	opening, err := s.openSession(ctx, rs.sessionID, rs.workDir, rec, rs.PreserveStopped())
	if err != nil {
		return nil, false, err
	}

	rootID := sessionRootID(rec)
	s.agents.start(rootID)
	run := s.agents.server.Activate(rootID, opening, pending, settledActivation(rec, rs.HasRun()))

	return run, pending, nil
}

func (s *Service) concludeRun(ctx context.Context, rs *runner, result sessionwire.RunEnd,
	runErr error, out runOutcome, idle bool,
) runOutcome {
	out.answered = result.Answered
	out.suspended = result.Suspended
	out.budgetFired = result.BudgetFired

	if runErr != nil {
		s.handleRunError(ctx, rs.sessionID, result.ErrorReported, runErr)

		out.errored = true
		out.publishIdle = idle

		return out
	}

	if result.BudgetFired {
		return out
	}

	if result.Suspended {
		s.publishWaiting(ctx, rs.sessionID)
		return out
	}

	if rs.PreserveStopped() {
		rec, err := s.store.GetSession(ctx, rs.sessionID)
		if err != nil || rec.Status == sessionwire.SessionStatusStopped {
			return out
		}
	}

	out.again = true

	return out
}

func (s *Service) finishRunner(ctx context.Context, rs *runner, out runOutcome, panicValue any) {
	id := rs.sessionID
	if panicValue != nil {
		logger.Ctx(ctx).Named("daemon.runner").
			Error("session_panic", zap.Int64("session_id", id), zap.Any("panic", panicValue))
	}

	cleanup := context.WithoutCancel(ctx)

	if s.life.closed() {
		s.releaseRunner(rs)
		return
	}

	unlock, err := s.lockSessionTree(cleanup, id)
	if err != nil {
		logger.Ctx(cleanup).Named("daemon.runner").Error("finish_runner_fence_failed", zap.Error(err))
		s.releaseRunner(rs)

		return
	}

	closed := s.life.closed()
	errored := out.errored || panicValue != nil || (ctx.Err() != nil && !closed)

	s.removeRunner(rs)
	var deliver func()

	if !closed {
		if rs.PreserveStopped() {
			s.preserveRunnerStopped(cleanup, id)
		}

		deliver = s.finishRunnerDelivery(ctx, rs, out, errored)
	}

	unlock()
	rs.Complete()

	if deliver != nil {
		deliver()
	}

	if s.life.closed() {
		return
	}

	s.drain(cleanup)

	if ctx.Err() == nil && !errored {
		s.restartPendingAfterExit(cleanup, id)
	}
}

func (s *Service) finishRunnerDelivery(ctx context.Context, rs *runner, out runOutcome, errored bool) func() {
	cleanup := context.WithoutCancel(ctx)
	id := rs.sessionID

	deliver := s.finalizeChildLocked(cleanup, id, errored)
	s.signalOutcome(ctx, id, runSignalKind(out, errored), 0, orchestrator.Actor{})

	if out.publishIdle && ctx.Err() == nil {
		s.publishIdle(id)
	}

	return deliver
}

func (s *Service) announceSession(ctx context.Context, rs *runner, rec *sessionwire.SessionRecord) {
	projectName, _ := s.store.GetProjectName(ctx, rs.projectID)
	s.publish(rs.sessionID, sessionevent.Notification{
		Type: sessionevent.NotifySessionCreated,
		Name: fmt.Sprintf("%s - %d", projectName, rs.sessionID), WorkDir: rs.workDir, Attributes: rec.Attributes,
	})
}

func (s *Service) restartPendingAfterExit(ctx context.Context, sessionID int64) {
	link, err := s.links.GetLink(ctx, sessionID)
	if err != nil {
		return
	}

	rows, err := s.store.ListPending(ctx, sessionID)
	if err != nil {
		return
	}

	runnable, err := s.pendingRunnable(ctx, sessionID, rows)
	if err != nil || !runnable || (link != nil && link.Terminal()) {
		return
	}

	if link == nil {
		if _, err := s.resumeRecoverableRoot(ctx, sessionID); err != nil {
			logger.Ctx(ctx).Named("daemon.runner").Error(
				"restart_pending_session", zap.Int64("session_id", sessionID), zap.Error(err))
		}

		return
	}

	if err := s.start(ctx, sessionID); err != nil {
		logger.Ctx(ctx).Named("daemon.runner").Error(
			"restart_pending_session", zap.Int64("session_id", sessionID), zap.Error(err))
	}
}

// Failed starts preserve input; only the first failure for that work is reported.
// Shutdown cancellation leaves recovery to the next boot without an error receipt.
func (s *Service) reportSessionUnstarted(ctx context.Context, sessionID int64, err error) {
	if ctx.Err() != nil {
		return
	}

	message := fmt.Sprintf(
		"⚠️ Session error: %s\n\nThe session is still alive — send a message to retry.",
		logger.Redact(err.Error()),
	)

	reported, outputErr := s.store.RecordSessionStartFailure(ctx, sessionID, message)
	if outputErr != nil {
		logger.Ctx(ctx).Named("daemon.runner").Warn("enqueue_unstarted_error_output", zap.Error(outputErr))
		return
	}

	if !reported {
		return
	}

	s.publish(sessionID, sessionevent.Notification{
		Type:    sessionevent.NotifyMessage,
		Message: message,
	})
}

func (s *Service) publishIdle(sessionID int64) {
	if s.HasActiveLoop(sessionID) {
		return
	}

	s.publish(sessionID, sessionevent.Notification{
		Type: sessionevent.NotifyStateChanged, Status: controllerapi.StateIdle,
	})
}

// The end report follows agent cleanup, so failure publication cannot race the previous run.
func (s *Service) handleRunError(ctx context.Context, sessionID int64, reported bool, runErr error) {
	if ctx.Err() != nil {
		// Shutdown leaves the session resumable without an error receipt.
		return
	}

	logger.Ctx(ctx).Warn("session_error", zap.Int64("session_id", sessionID), zap.Error(runErr))

	if reported {
		return
	}

	message := fmt.Sprintf(
		"⚠️ Session error: %s\n\nThe session is still alive — send a message to continue.",
		logger.Redact(runErr.Error()),
	)

	s.publish(sessionID, sessionevent.Notification{Type: sessionevent.NotifyMessage, Message: message})
}

func (s *Service) preserveRunnerStopped(cleanup context.Context, sessionID int64) {
	record, loadErr := s.store.GetSession(cleanup, sessionID)
	if loadErr == nil && record.Status == sessionwire.SessionStatusActive {
		if statusErr := s.store.UpdateSessionStatus(
			cleanup,
			sessionID,
			sessionwire.SessionStatusStopped,
		); statusErr != nil {
			logger.Ctx(cleanup).Named("daemon.runner").Error("preserve_stopped_status", zap.Error(statusErr))
		}
	}
}

func settledActivation(rec *sessionwire.SessionRecord, hasRun bool) bool {
	return hasRun || rec.CompletionCheckConfirmedAnswerID == nil
}
