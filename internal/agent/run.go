package agent

import (
	"context"

	"go.uber.org/zap"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/session"
	"github.com/pilat/coagent/internal/sessionbuild"
	"github.com/pilat/coagent/internal/sessionwire"
)

func (a *Agent) run(ctx context.Context, activation *agentv1.Activate, r *run) {
	defer a.work.Done()
	defer r.cancel()

	sessionID := activation.GetSessionId()
	report := sessionwire.RunEnd{}

	defer a.report(ctx, sessionID, &report)

	if r.retirement != nil {
		select {
		case <-r.retirement:
		case <-ctx.Done():
			report.OpenError = ctx.Err().Error()
			return
		}
	}

	opening, err := a.server.OpenSession(ctx, sessionID)
	if err != nil {
		report.OpenError = err.Error()
		return
	}

	sess, cleanup, err := sessionbuild.Build(ctx, a.input(opening))
	if err != nil {
		report.OpenError = sessionwire.AssemblyErrorText(err.Error())
		return
	}
	defer cleanup()

	a.install(r, sess, opening.Record.AgentType)

	if !activation.GetInputPending() && activation.GetActivationSettled() && !sess.HasPendingWork() {
		report.Skipped = true
		return
	}

	if err := a.server.ReportRunStart(ctx, sessionID); err != nil {
		report.OpenError = err.Error()
		return
	}

	result, err := sess.Run(ctx)
	report.Answered = result.Final != ""
	report.Suspended = result.Suspended
	report.BudgetFired = result.BudgetFired
	report.ErrorReported = result.ErrorNotice != ""
	report.DeferNoticeAnnounced = result.DeferNoticeAnnounced

	if err != nil {
		report.RunError = err.Error()
	}
}

func (a *Agent) input(opening sessionwire.Opening) sessionbuild.BuildInput {
	in := a.build.WithAgent(a.server, opening.Record.ID)
	in.Record = opening.Record
	in.WorkDir = opening.WorkDir
	in.RepoRoot = opening.RepoRoot
	in.ModelID = opening.Model
	in.Effort = opening.Effort
	in.ModelPriced = opening.ModelPriced
	in.ExternalCalls = opening.ExternalCalls
	in.Schedules = opening.Schedules
	in.Status = opening.Status
	in.ActiveSubagents = opening.ActiveSubagents
	in.OrchestratorMode = opening.OrchestratorMode
	in.CompactionDeferAnnounced = opening.CompactionDeferAnnounced
	in.PreserveStoppedStatus = opening.PreserveStopped
	in.OutputEnabled = opening.Record.ParentID == 0
	in.Resources = a.resources

	return in
}

func (a *Agent) install(r *run, sess *session.Session, agentType string) {
	a.mu.Lock()
	defer a.mu.Unlock()

	r.session = sess
	r.agentType = agentType

	if choice := r.choice; choice != nil {
		sess.SwitchModel(sessionbuild.ModelFacts(a.build.Config, agentType, choice.GetModel(), choice.GetEffort()))
	}
}

func (a *Agent) report(ctx context.Context, sessionID int64, report *sessionwire.RunEnd) {
	log := logger.Ctx(ctx).Named("agent.run")

	if value := recover(); value != nil {
		report.Panicked = true

		log.Error("session_panic", zap.Int64("session_id", sessionID), zap.Any("panic", value), zap.Stack("stack"))
	}

	a.mu.Lock()
	delete(a.runs, sessionID)
	a.mu.Unlock()

	if err := a.server.ReportRunEnd(context.WithoutCancel(ctx), sessionID, *report); err != nil {
		log.Error("report_run_end", zap.Int64("session_id", sessionID), zap.Error(err))
	}
}
