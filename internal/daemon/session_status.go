package daemon

import (
	"context"
	"fmt"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/progress"
	"github.com/pilat/coagent/internal/sessionbuild"
	"github.com/pilat/coagent/internal/sessionstore"
)

// SessionStatus returns the /status facts of a root as data, with its environment.
func (s *Service) SessionStatus(ctx context.Context, rootID int64) (controllerapi.SessionStatusInfo, error) {
	snapshot, err := s.progress.Snapshot(ctx, rootID)
	if err != nil {
		return controllerapi.SessionStatusInfo{}, fmt.Errorf("session status: %w", err)
	}

	rec, err := s.store.GetSession(ctx, rootID)
	if err != nil {
		return controllerapi.SessionStatusInfo{}, fmt.Errorf("session status: %w", err)
	}

	info := controllerapi.SessionStatusInfo{
		SessionID: rootID, PromptTokens: snapshot.Lifetime.PromptTokens,
		CompletionTokens: snapshot.Lifetime.CompletionTokens, CacheReadTokens: snapshot.Lifetime.CacheReadTokens,
		CacheWriteTokens: snapshot.Lifetime.CacheWriteTokens, CostUSD: snapshot.Lifetime.CostUSD,
		Budget: budgetInfo(snapshot.Budget), SubagentsActive: snapshot.ActiveSubagents,
		SubagentsBackground: snapshot.BackgroundSubagents, SubagentsTotal: snapshot.ChildCount,
		Waits: len(snapshot.Waiting), RootIteration: snapshot.RootIteration, ChildIterations: snapshot.ChildIterations,
		ObservedAt: snapshot.ObservedAt,
	}

	info.Context, err = s.contextUsage(ctx, snapshot.Context, rec)
	if err != nil {
		return controllerapi.SessionStatusInfo{}, err
	}

	if snapshot.EpisodeElapsed != nil {
		started := snapshot.ObservedAt.Add(-*snapshot.EpisodeElapsed)
		info.EpisodeStartedAt = &started
	}

	for _, process := range snapshot.BackgroundProcesses {
		info.BackgroundProcesses = append(info.BackgroundProcesses, controllerapi.BackgroundProcessInfo{
			ID: process.ProcessID, OwnerSessionID: process.OwnerID, State: process.State,
			StartedAt: snapshot.ObservedAt.Add(-process.Elapsed), DeadlineAt: process.DeadlineAt,
			OutputBytes: process.OutputSize,
		})
	}

	for _, item := range snapshot.Todos {
		info.Todos = append(info.Todos, controllerapi.TodoInfo{
			Content: item.Content, Status: item.Status, Priority: item.Priority,
		})
	}

	info.Environment, err = s.sessionEnvironment(ctx, rec)
	if err != nil {
		return controllerapi.SessionStatusInfo{}, err
	}

	return info, nil
}

// contextUsage prefers the live projection; an idle root falls back to its last
// measured request, with parts from its stored conversation and remembered overhead.
func (s *Service) contextUsage(
	ctx context.Context,
	live progress.Context,
	rec *sessionstore.SessionRecord,
) (*controllerapi.ContextUsageInfo, error) {
	usage := &controllerapi.ContextUsageInfo{
		Used: live.Used, Window: live.Max, Approximate: live.Approximate, Live: true, Parts: live.Parts,
	}

	if !live.Available || live.Max <= 0 {
		idle, ok, err := s.idleContextUsage(ctx, rec)
		if !ok || err != nil {
			return nil, err
		}

		usage = &idle
	}

	usage.OutputReserve = int((1 - llmwire.ContextInputFraction) * float64(usage.Window))
	usage.CompactionAt = usage.Window - usage.OutputReserve

	return usage, nil
}

// idleContextUsage reports false, not an error, for an unknown window or an empty conversation.
func (s *Service) idleContextUsage(
	ctx context.Context,
	rec *sessionstore.SessionRecord,
) (controllerapi.ContextUsageInfo, bool, error) {
	model := sessionbuild.RunningModel(s.build.Config, rec.Model)

	window := s.models.contextWindow(model)
	if window <= 0 {
		return controllerapi.ContextUsageInfo{}, false, nil
	}

	baseline := rec.ContextBaseline()
	if baseline != nil && baseline.Model != model {
		baseline = nil
	}

	measured := 0
	if baseline != nil {
		measured = baseline.MessageCount
	}

	parts, measuredConversation, err := s.idleConversationParts(ctx, rec.ID, measured)
	if err != nil {
		return controllerapi.ContextUsageInfo{}, false, err
	}

	usage := controllerapi.ContextUsageInfo{Window: window, Parts: parts}
	overhead := rec.ContextOverhead()

	switch {
	case overhead != nil:
		parts[controllerapi.ContextPartSystemPrompt] = overhead.SystemPrompt
		parts[controllerapi.ContextPartTools] = overhead.Tools
		usage.RememberedAt = &overhead.MeasuredAt
	case baseline != nil:
		parts[controllerapi.ContextPartRemainder] = max(0, baseline.PromptTokens-measuredConversation)
	}

	if baseline != nil {
		usage.Used = baseline.PromptTokens

		return usage, true, nil
	}

	usage.Approximate = true
	for _, tokens := range parts {
		usage.Used += tokens
	}

	return usage, usage.Used > 0, nil
}

func (s *Service) sessionEnvironment(
	ctx context.Context,
	rec *sessionstore.SessionRecord,
) (controllerapi.SessionEnvironmentInfo, error) {
	workDir, err := s.store.GetProjectWorkDir(ctx, rec.ProjectID)
	if err != nil {
		return controllerapi.SessionEnvironmentInfo{}, fmt.Errorf("session environment: %w", err)
	}

	model := sessionbuild.RunningModel(s.build.Config, rec.Model)
	env := controllerapi.SessionEnvironmentInfo{
		WorkDir: workDir, WorktreeRepoRoot: controllerapi.WorktreeRepoRoot(rec.Attributes),
		Model: model, Effort: rec.ReasoningLevel, AgentType: rec.AgentType,
		Orchestrator: controllerapi.OrchestratorMode(rec.Attributes), Branch: s.workDirBranch(ctx, workDir),
	}

	if cfg := s.build.Config; cfg != nil && cfg.UnifiedConfig != nil {
		env.SandboxEnabled = cfg.UnifiedConfig.Sandbox.Enabled
	}

	if s.mcpStore != nil {
		servers, err := s.mcpStore.ListForProject(ctx, rec.ProjectID)
		if err != nil {
			return controllerapi.SessionEnvironmentInfo{}, fmt.Errorf("session environment: %w", err)
		}

		for _, server := range servers {
			env.MCPServers = append(env.MCPServers, server.Name)
		}
	}

	return env, nil
}

// workDirBranch reads no branch for a non-repository or a failed probe: status must not fail on git.
func (s *Service) workDirBranch(ctx context.Context, workDir string) string {
	if s.build.GitClient == nil {
		return ""
	}

	branch, err := s.build.GitClient.Branch(ctx, workDir)
	if err != nil {
		return ""
	}

	return branch
}

func budgetInfo(value *progress.Budget) *controllerapi.BudgetInfo {
	if value == nil {
		return nil
	}

	info := &controllerapi.BudgetInfo{
		State: value.State, Generation: value.Generation, CostLimitUSD: value.CostLimitUSD,
		CostRemainingUSD: value.CostRemainingUSD, DurationLimit: value.DurationLimit, Elapsed: value.Elapsed,
		DurationRemaining: value.DurationRemaining, FiredReason: value.FiredReason,
	}
	if value.CostUsedUSD != nil {
		info.CostSpentUSD = *value.CostUsedUSD
	}

	return info
}

func (m models) contextWindow(id string) int {
	for _, model := range m.entries {
		if model.ID == id {
			return model.ContextWindow
		}
	}

	return 0
}
