package agentserver

import (
	"context"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/internal/sessionwire"
)

// LinkPending checks the caller's exact task call before a replay can spawn again.
func (s *Server) LinkPending(
	ctx context.Context,
	request *agentv1.LinkPendingRequest,
) (*agentv1.LinkPendingResponse, error) {
	id, _, err := s.caller(ctx, request.GetSessionId())
	if err != nil {
		return nil, err
	}

	pending, err := s.subagents.LinkPending(ctx, id, request.GetTaskCallId())
	if err != nil {
		return nil, callError(err)
	}

	return &agentv1.LinkPendingResponse{Pending: pending}, nil
}

// SpawnSubagent derives the parent from the checked envelope before admission.
func (s *Server) SpawnSubagent(
	ctx context.Context,
	request *agentv1.SpawnSubagentRequest,
) (*agentv1.SpawnSubagentResponse, error) {
	id, _, err := s.caller(ctx, request.GetSessionId())
	if err != nil {
		return nil, err
	}

	result, err := s.subagents.Spawn(ctx, sessionwire.SubagentSpawn{
		ParentID:       id,
		AgentType:      request.GetAgentType(),
		AgentModel:     request.GetAgentTypeModel(),
		Prompt:         request.GetPrompt(),
		Model:          request.GetModel(),
		ReasoningLevel: request.GetEffort(),
		Blocking:       request.GetForeground(),
		TaskCallID:     request.GetTaskCallId(),
	})
	if err != nil {
		return nil, callError(err)
	}

	return &agentv1.SpawnSubagentResponse{Subagent: subagentMessage(result)}, nil
}

// GetSubagentResult leaves descendant authorization with the link owner.
func (s *Server) GetSubagentResult(
	ctx context.Context,
	request *agentv1.GetSubagentResultRequest,
) (*agentv1.GetSubagentResultResponse, error) {
	id, _, err := s.caller(ctx, request.GetSessionId())
	if err != nil {
		return nil, err
	}

	result, err := s.subagents.Result(ctx, id, request.GetSubagentId())
	if err != nil {
		return nil, callError(err)
	}

	return &agentv1.GetSubagentResultResponse{Subagent: subagentMessage(result)}, nil
}

// SendToSubagent keeps the originating call id beside its follow-up input.
func (s *Server) SendToSubagent(
	ctx context.Context,
	request *agentv1.SendToSubagentRequest,
) (*agentv1.SendToSubagentResponse, error) {
	id, _, err := s.caller(ctx, request.GetSessionId())
	if err != nil {
		return nil, err
	}

	parent, err := s.subagents.SendToChild(
		ctx,
		id,
		request.GetSubagentId(),
		request.GetToolCallId(),
		request.GetMessage(),
	)
	if err != nil {
		return nil, callError(err)
	}

	return &agentv1.SendToSubagentResponse{ParentId: parent}, nil
}

// StopSubagent leaves launching-parent authority and the stop boundary with the owner.
func (s *Server) StopSubagent(
	ctx context.Context,
	request *agentv1.StopSubagentRequest,
) (*agentv1.StopSubagentResponse, error) {
	id, _, err := s.caller(ctx, request.GetSessionId())
	if err != nil {
		return nil, err
	}

	result, err := s.subagents.StopChild(ctx, id, request.GetSubagentId())
	if err != nil {
		return nil, callError(err)
	}

	return &agentv1.StopSubagentResponse{
		SubagentId: result.ChildID,
		State:      string(result.State),
		Stopped:    result.Changed,
	}, nil
}

func subagentMessage(result sessionwire.SubagentResult) *agentv1.Subagent {
	return &agentv1.Subagent{
		Id:         result.ChildID,
		State:      string(result.State),
		Terminal:   result.Terminal,
		Output:     result.Output,
		Iterations: int64(result.Iteration),
		Outcome:    string(result.Outcome),
	}
}
