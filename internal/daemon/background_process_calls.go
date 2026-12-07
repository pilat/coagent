package daemon

import (
	"context"
	"fmt"
	"slices"

	"github.com/pilat/coagent/internal/backgroundprocess"
	"github.com/pilat/coagent/internal/controllerapi"
)

func (s *Service) backgroundProcessInfos(
	ctx context.Context,
	rows []backgroundprocess.Process,
	projectID int64,
) ([]controllerapi.BackgroundProcessInfo, error) {
	if len(rows) == 0 {
		return nil, nil
	}

	var owners []int64

	callIDs := make([]string, 0, len(rows))
	for _, row := range rows {
		if !slices.Contains(owners, row.SessionID) {
			owners = append(owners, row.SessionID)
		}

		callIDs = append(callIDs, row.ToolCallID)
	}

	messages, err := s.store.CallMessages(ctx, owners, callIDs)
	if err != nil {
		return nil, fmt.Errorf("read background process calls: %w", err)
	}

	workDir, err := s.store.GetProjectWorkDir(ctx, projectID)
	if err != nil {
		return nil, fmt.Errorf("read background process project: %w", err)
	}

	calls := make(map[int64]map[string][]controllerapi.ToolCallInfo)
	for _, message := range messages {
		if calls[message.SessionID] == nil {
			calls[message.SessionID] = make(map[string][]controllerapi.ToolCallInfo)
		}

		for _, call := range s.TrailCalls(message.ToolCalls, workDir) {
			calls[message.SessionID][call.ID] = append(calls[message.SessionID][call.ID], call)
		}
	}

	infos := make([]controllerapi.BackgroundProcessInfo, 0, len(rows))
	for _, row := range rows {
		info := backgroundProcessInfo(row)
		if matches := calls[row.SessionID][row.ToolCallID]; len(matches) == 1 {
			info.ToolCall = &matches[0]
		}

		infos = append(infos, info)
	}

	return infos, nil
}

func backgroundProcessInfo(row backgroundprocess.Process) controllerapi.BackgroundProcessInfo {
	info := controllerapi.BackgroundProcessInfo{
		ID: row.ID, OwnerSessionID: row.SessionID, State: string(row.State),
		StartedAt: row.CreatedAt, DeadlineAt: row.Deadline, OutputBytes: row.OutputSize, EndedAt: row.FinishedAt,
	}
	if row.State == backgroundprocess.StateCompleted || row.State == backgroundprocess.StateFailed {
		info.ExitCode = row.ExitCode
	}

	return info
}
