package daemon

import (
	"context"
	"fmt"
	"time"

	"go.uber.org/zap"

	"github.com/pilat/coagent/internal/budget"
	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/configapply"
	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/loader"
	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/mcpstore"
	"github.com/pilat/coagent/internal/orchestrator"
	"github.com/pilat/coagent/internal/schedule"
	"github.com/pilat/coagent/internal/session"
	"github.com/pilat/coagent/internal/sessionbuild"
	"github.com/pilat/coagent/internal/sessionprompt"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/subagent"
	"github.com/pilat/coagent/internal/tool"
	"github.com/pilat/coagent/internal/transcript"
)

func (s *Service) openSession(
	ctx context.Context,
	sessionID int64,
	workDir string,
	rec *sessionwire.SessionRecord,
	preserveStopped bool,
) (*session.Session, func(), error) {
	externalCalls, err := s.callOwners(ctx, sessionID)
	if err != nil {
		return nil, nil, err
	}

	root, err := s.sessionRoot(ctx, rec)
	if err != nil {
		return nil, nil, err
	}

	if root.KilledAt != nil {
		if err := s.closeProcessAdmission(ctx, rec.ID); err != nil {
			return nil, nil, err
		}
	}

	repoRoot, _ := root.Attributes["repo_root"].(string)

	in := s.build
	in.Record, in.WorkDir, in.RepoRoot = rec, workDir, repoRoot
	in.ExternalCalls = externalCalls
	in = in.WithAgent(s.agents.open(rec), rec.ID)
	in.CompactionDeferAnnounced = s.runners.deferAnnounced(sessionID)
	in.PreserveStoppedStatus = preserveStopped
	in.Loader = loader.New(in.MarketplaceCache)
	in.WaitGuard = s.schedules.WaitGuard(rec.ID)

	schedules, schedulesErr := s.schedules.Render(ctx, sessionID)
	if schedulesErr != nil {
		return nil, nil, fmt.Errorf("capture construction schedules: %w", schedulesErr)
	}

	in.Schedules = schedules

	status, statusErr := s.currentStatus(ctx, sessionRootID(rec))
	if statusErr != nil {
		return nil, nil, fmt.Errorf("capture construction status: %w", statusErr)
	}

	in.Status = status

	in.OutputEnabled = rec.ParentID == 0
	in.ToolTrail = in.OutputEnabled
	in.ActiveSubagents = s.activeSubagentInfos(ctx, sessionID)

	in.OwnerTools = s.ownerTools(rec, in.Loader)

	return s.buildSession(ctx, in)
}

func (s *Service) buildSession(ctx context.Context, in sessionbuild.BuildInput) (*session.Session, func(), error) {
	choice, err := s.openModel(ctx, in.Record)
	if err != nil {
		return nil, nil, fmt.Errorf("assemble session: %w", err)
	}

	in.ModelID, in.Effort = choice.Model, choice.Effort

	sess, cleanup, err := sessionbuild.Build(ctx, in)
	if err != nil {
		s.agents.server.CloseModel(in.Record.ID)
		return nil, nil, fmt.Errorf("assemble session: %w", err)
	}

	return sess, func() {
		s.agents.server.CloseModel(in.Record.ID)
		cleanup()
	}, nil
}

// Subagents do not copy root attributes, so confinement follows the durable root.
func (s *Service) sessionRoot(ctx context.Context, rec *sessionwire.SessionRecord) (*sessionwire.SessionRecord, error) {
	if rec.RootID == 0 {
		return rec, nil
	}

	root, err := s.store.GetSession(ctx, rec.RootID)
	if err != nil {
		return nil, fmt.Errorf("load root session %d for worktree policy: %w", rec.RootID, err)
	}

	if root == nil || root.ProjectID != rec.ProjectID {
		return nil, fmt.Errorf("root session %d does not match project %d", rec.RootID, rec.ProjectID)
	}

	return root, nil
}

// Ownership comes from producer ledgers and exact queued results, never tool names alone.
func (s *Service) callOwners(ctx context.Context, sessionID int64) (map[string]string, error) {
	stored, err := s.store.LoadActiveMessages(ctx, sessionID)
	if err != nil {
		return nil, fmt.Errorf("load pending external calls: %w", err)
	}

	unresolved, err := transcript.UnresolvedStoredCalls(stored)
	if err != nil {
		return nil, fmt.Errorf("load pending external calls: %w", err)
	}

	actual := make(map[string]string, len(unresolved))
	for _, call := range unresolved {
		actual[call.ID] = call.Name
	}

	calls := make(map[string]string)

	sleeps, err := s.schedules.PendingSleeps(ctx, sessionID)
	if err != nil {
		return nil, fmt.Errorf("load pending sleeps for session %d: %w", sessionID, err)
	}

	for _, sleep := range sleeps {
		calls[sleep.CallID] = tool.IDSleep
	}

	links, err := s.links.ListPendingChildLinks(ctx, sessionID)
	if err != nil {
		return nil, fmt.Errorf("load pending child calls for session %d: %w", sessionID, err)
	}

	for _, link := range links {
		if link.Blocking && link.TaskCallID != "" {
			calls[link.TaskCallID] = tool.IDTask
		}
	}

	// Producer delivery atomically trades its ledger claim for a queued result.
	if err := s.pendingResultOwners(ctx, sessionID, actual, calls); err != nil {
		return nil, fmt.Errorf("load pending external calls: %w", err)
	}

	for callID, name := range calls {
		if actual[callID] != name {
			delete(calls, callID)
		}
	}

	return calls, nil
}

func (s *Service) activeSubagentInfos(ctx context.Context, sessionID int64) []sessionprompt.ActiveSubagentInfo {
	links, err := s.links.ListPendingChildLinks(ctx, sessionID)
	if err != nil {
		logger.Ctx(ctx).Named("daemon.runner").
			Warn("list_pending_child_links", zap.Int64("session_id", sessionID), zap.Error(err))

		return nil
	}

	if len(links) == 0 {
		return nil
	}

	infos := make([]sessionprompt.ActiveSubagentInfo, 0, len(links))
	for _, l := range links {
		if l.State == subagent.StateStopped {
			continue
		}

		infos = append(infos, sessionprompt.ActiveSubagentInfo{
			ChildID:  l.ChildID,
			Blocking: l.Blocking,
			State:    string(l.State),
		})
	}

	return infos
}

func (s *Service) ownerTools(rec *sessionwire.SessionRecord, ldr *loader.Service) []tool.Tool {
	tools := []tool.Tool{
		subagent.NewTaskTool(subagent.Spawner(s), rec.ID, ldr, s.models.infos, s.browser),
		subagent.NewGetSubagentResultTool(subagent.Spawner(s), rec.ID),
		subagent.NewSendToSubagentTool(subagent.Spawner(s), rec.ID),
		subagent.NewStopSubagentTool(subagent.Spawner(s), rec.ID),
	}

	if rec.ParentID == 0 {
		tools = append(tools, schedule.NewScheduleTool(rec.ID, s.schedules, time.Local))
	}

	tools = append(tools, s.schedules.SleepTool(rec.ID))

	if rec.ParentID == 0 {
		tools = append(tools, s.administrationTools(rec, rec.ProjectID)...)
		if controllerapi.OrchestratorMode(rec.Attributes) {
			tools = append(tools, orchestrator.NewTools(orchestrator.Host(orchestratorHost{s}), rec.ID)...)
		}

		tools = append(
			tools,
			configapply.NewConfigEdit(rec.ID, s.applier),
			configapply.NewConfigRead(rec.ID, s.applier),
		)
	}

	return tools
}

func (s *Service) administrationTools(rec *sessionwire.SessionRecord, projectID int64) []tool.Tool {
	tools := mcpstore.NewTools(s.mcpStore, rec.ID, projectID)
	priced := s.models.priced(config.RunningModel(s.build.Config, rec.Model))

	return append(tools, budget.NewTool(budget.Store(s.store), rec.ID, priced))
}

func (s *Service) pendingResultOwners(ctx context.Context, sessionID int64, actual, calls map[string]string) error {
	pending, err := s.store.ListPending(ctx, sessionID)
	if err != nil {
		return fmt.Errorf("load pending result owners: %w", err)
	}

	for _, row := range pending {
		if row.Source == sessionwire.InputSourceCallResult {
			callID, _ := row.Attributes["call_id"].(string)

			toolID, _ := row.Attributes["tool_id"].(string)
			if actual[callID] == toolID && toolID != "" {
				calls[callID] = toolID
			}
		}
	}

	return nil
}
