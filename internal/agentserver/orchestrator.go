package agentserver

import (
	"context"

	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/internal/orchestrator"
)

// ListSessions delegates visibility and the current mode check to the host.
func (s *Server) ListSessions(
	ctx context.Context,
	request *agentv1.ListSessionsRequest,
) (*agentv1.ListSessionsResponse, error) {
	id, _, err := s.caller(ctx, request.GetSessionId())
	if err != nil {
		return nil, err
	}

	entries, total, err := s.orchestrator.ListSessions(ctx, id, request.GetFilter())
	if err != nil {
		return nil, callError(err)
	}

	response := &agentv1.ListSessionsResponse{Total: int64(total)}
	for _, entry := range entries {
		response.Sessions = append(response.Sessions, &agentv1.SessionEntry{
			Id:         entry.ID,
			Name:       entry.Name,
			State:      entry.State,
			Activity:   timestamppb.New(entry.Activity),
			Self:       entry.Self,
			Spawned:    entry.Spawned,
			Subscribed: entry.Subscribed,
			Armed:      entry.Armed,
			Signalled:  entry.Signalled,
		})
	}

	return response, nil
}

// SendToSession delegates target authorization and provenance to the host.
func (s *Server) SendToSession(
	ctx context.Context,
	request *agentv1.SendToSessionRequest,
) (*agentv1.SendToSessionResponse, error) {
	id, _, err := s.caller(ctx, request.GetSessionId())
	if err != nil {
		return nil, err
	}

	target, unread, err := s.orchestrator.SendToSession(ctx, id, request.GetTargetSessionId(), request.GetMessage())
	if err != nil {
		return nil, callError(err)
	}

	return &agentv1.SendToSessionResponse{TargetSessionId: target, SignalUnread: unread}, nil
}

// SpawnSession leaves the new root's model, admission and project rules with the host.
func (s *Server) SpawnSession(
	ctx context.Context,
	request *agentv1.SpawnSessionRequest,
) (*agentv1.SpawnSessionResponse, error) {
	id, _, err := s.caller(ctx, request.GetSessionId())
	if err != nil {
		return nil, err
	}

	target, project, err := s.orchestrator.SpawnSession(ctx, id, orchestrator.SpawnRequest{
		Project:  request.GetProject(),
		Worktree: request.GetWorktree(),
		Prompt:   request.GetPrompt(),
		Model:    request.GetModel(),
		Effort:   request.GetEffort(),
	})
	if err != nil {
		return nil, callError(err)
	}

	return &agentv1.SpawnSessionResponse{SpawnedSessionId: target, Project: project}, nil
}

// ReadSession advances only the checked caller's host-owned read position.
func (s *Server) ReadSession(
	ctx context.Context,
	request *agentv1.ReadSessionRequest,
) (*agentv1.ReadSessionResponse, error) {
	id, _, err := s.caller(ctx, request.GetSessionId())
	if err != nil {
		return nil, err
	}

	page, err := s.orchestrator.ReadSession(ctx, id, request.GetTargetSessionId(), request.GetLatest())
	if err != nil {
		return nil, callError(err)
	}

	return pageMessage(page), nil
}

// Subscribe leaves watch authorization and unread signal state with the host.
func (s *Server) Subscribe(ctx context.Context, request *agentv1.SubscribeRequest) (*agentv1.SubscribeResponse, error) {
	id, _, err := s.caller(ctx, request.GetSessionId())
	if err != nil {
		return nil, err
	}

	target, unread, err := s.orchestrator.Subscribe(ctx, id, request.GetTargetSessionId())
	if err != nil {
		return nil, callError(err)
	}

	return &agentv1.SubscribeResponse{TargetSessionId: target, SignalUnread: unread}, nil
}

// Unsubscribe preserves any one-shot obligation the host still owes.
func (s *Server) Unsubscribe(
	ctx context.Context,
	request *agentv1.UnsubscribeRequest,
) (*agentv1.UnsubscribeResponse, error) {
	id, _, err := s.caller(ctx, request.GetSessionId())
	if err != nil {
		return nil, err
	}

	target, subscribed, err := s.orchestrator.Unsubscribe(ctx, id, request.GetTargetSessionId())
	if err != nil {
		return nil, callError(err)
	}

	return &agentv1.UnsubscribeResponse{TargetSessionId: target, WasSubscribed: subscribed}, nil
}

// StopSession uses the host's mode, provenance and lifecycle checks.
func (s *Server) StopSession(
	ctx context.Context,
	request *agentv1.StopSessionRequest,
) (*agentv1.StopSessionResponse, error) {
	id, _, err := s.caller(ctx, request.GetSessionId())
	if err != nil {
		return nil, err
	}

	ended, err := s.orchestrator.StopSession(ctx, id, request.GetTargetSessionId())
	if err != nil {
		return nil, callError(err)
	}

	return &agentv1.StopSessionResponse{Ended: endedMessage(ended)}, nil
}

// KillSession uses the host's mode, provenance and lifecycle checks.
func (s *Server) KillSession(
	ctx context.Context,
	request *agentv1.KillSessionRequest,
) (*agentv1.KillSessionResponse, error) {
	id, _, err := s.caller(ctx, request.GetSessionId())
	if err != nil {
		return nil, err
	}

	ended, err := s.orchestrator.KillSession(ctx, id, request.GetTargetSessionId())
	if err != nil {
		return nil, callError(err)
	}

	return &agentv1.KillSessionResponse{Ended: endedMessage(ended)}, nil
}

func pageMessage(page orchestrator.Page) *agentv1.ReadSessionResponse {
	message := &agentv1.ReadSessionResponse{
		RequestedSessionId: page.Requested,
		TargetSessionId:    page.ID,
		Name:               page.Name,
		State:              page.State,
		Skipped:            int64(page.Skipped),
		Remaining:          int64(page.Remaining),
		RemainingAnswers:   int64(page.RemainingAnswers),
	}
	for _, row := range page.Rows {
		message.Rows = append(message.Rows, &agentv1.SessionOutput{
			Id:      row.ID,
			Kind:    row.Kind,
			Content: row.Content,
			Clipped: int64(row.Clipped),
			At:      timestamppb.New(row.At),
		})
	}

	return message
}

func endedMessage(ended orchestrator.Ended) *agentv1.EndedSession {
	return &agentv1.EndedSession{
		Id:      ended.ID,
		State:   ended.State,
		Running: ended.Running,
		Changed: ended.Changed,
	}
}
