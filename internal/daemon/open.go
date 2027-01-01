package daemon

import (
	"context"
	"errors"
	"fmt"

	"go.uber.org/zap"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/tool"
	"github.com/pilat/coagent/internal/transcript"
)

func (s *Service) openSession(
	ctx context.Context,
	sessionID int64,
	rec *sessionwire.SessionRecord,
	root *sessionwire.SessionRecord,
	preserveStopped bool,
) (sessionwire.Opening, error) {
	externalCalls, err := s.callOwners(ctx, sessionID)
	if err != nil {
		return sessionwire.Opening{}, err
	}

	schedules, schedulesErr := s.schedules.Render(ctx, sessionID)
	if schedulesErr != nil {
		return sessionwire.Opening{}, fmt.Errorf("capture construction schedules: %w", schedulesErr)
	}

	status, statusErr := s.currentStatus(ctx, sessionRootID(rec))
	if statusErr != nil {
		return sessionwire.Opening{}, fmt.Errorf("capture construction status: %w", statusErr)
	}

	activeSubagents := s.activeSubagentInfos(ctx, sessionID)

	memories, err := s.memories.ListMemoryTexts(ctx, rec.ProjectID)
	if err != nil {
		logger.Ctx(ctx).Named("daemon.runner").
			Warn("list_memories", zap.Int64("session_id", sessionID), zap.Error(err))

		memories = nil
	}

	instructions, err := s.pipelines.Instructions(ctx, sessionID)
	if err != nil {
		return sessionwire.Opening{}, fmt.Errorf("load block instructions: %w", err)
	}

	choice, err := s.openModel(ctx, rec)
	if err != nil {
		return sessionwire.Opening{}, errors.New(sessionwire.AssemblyErrorText(err.Error()))
	}

	_, projectChat, err := s.store.ChatProject(ctx, sessionID)
	if err != nil {
		return sessionwire.Opening{}, fmt.Errorf("check for the project's chat: %w", err)
	}

	return sessionwire.Opening{
		Record:                   rec,
		Instructions:             instructions,
		Memories:                 memories,
		Model:                    choice.Model,
		Effort:                   choice.Effort,
		ModelPriced:              s.models.priced(choice.Model),
		ExternalCalls:            externalCalls,
		Schedules:                schedules,
		Status:                   status,
		ActiveSubagents:          activeSubagents,
		OrchestratorMode:         rec.ParentID == 0 && controllerapi.OrchestratorMode(rec.Attributes),
		ProjectChat:              projectChat,
		CompactionDeferAnnounced: s.runners.deferAnnounced(sessionID),
		PreserveStopped:          preserveStopped,
		RootKilled:               root.KilledAt != nil,
	}, nil
}

// Agent startup, process recovery and kill state belong to the durable root.
func (s *Service) sessionRoot(ctx context.Context, rec *sessionwire.SessionRecord) (*sessionwire.SessionRecord, error) {
	if rec.RootID == 0 {
		return rec, nil
	}

	root, err := s.store.GetSession(ctx, rec.RootID)
	if err != nil {
		return nil, fmt.Errorf("load root session %d: %w", rec.RootID, err)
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

func (s *Service) activeSubagentInfos(ctx context.Context, sessionID int64) []sessionwire.ActiveSubagent {
	links, err := s.links.ListPendingChildLinks(ctx, sessionID)
	if err != nil {
		logger.Ctx(ctx).Named("daemon.runner").
			Warn("list_pending_child_links", zap.Int64("session_id", sessionID), zap.Error(err))

		return nil
	}

	if len(links) == 0 {
		return nil
	}

	infos := make([]sessionwire.ActiveSubagent, 0, len(links))
	for _, l := range links {
		if l.State == sessionwire.SubagentStateStopped {
			continue
		}

		infos = append(infos, sessionwire.ActiveSubagent{
			ChildID:  l.ChildID,
			Blocking: l.Blocking,
			State:    string(l.State),
		})
	}

	return infos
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
