package agentserver

import (
	"context"

	"github.com/pilat/coagent/api/coagent/agent/v1"
)

func (s *Server) ListPending(
	ctx context.Context,
	request *agentv1.ListPendingRequest,
) (*agentv1.ListPendingResponse, error) {
	id, _, err := s.caller(ctx, request.GetSessionId())
	if err != nil {
		return nil, err
	}

	data, err := encode(s.store.ListPending(ctx, id))
	if err != nil {
		return nil, err
	}

	return &agentv1.ListPendingResponse{Inputs: data}, nil
}

func (s *Server) LoadActiveMessages(
	ctx context.Context,
	request *agentv1.LoadActiveMessagesRequest,
) (*agentv1.LoadActiveMessagesResponse, error) {
	id, _, err := s.caller(ctx, request.GetSessionId())
	if err != nil {
		return nil, err
	}

	data, err := encode(s.store.LoadActiveMessages(ctx, id))
	if err != nil {
		return nil, err
	}

	return &agentv1.LoadActiveMessagesResponse{Messages: data}, nil
}

func (s *Server) LoadCompletionCheckState(
	ctx context.Context,
	request *agentv1.LoadCompletionCheckStateRequest,
) (*agentv1.LoadCompletionCheckStateResponse, error) {
	id, _, err := s.caller(ctx, request.GetSessionId())
	if err != nil {
		return nil, err
	}

	data, err := encode(s.store.LoadCompletionCheckState(ctx, id))
	if err != nil {
		return nil, err
	}

	return &agentv1.LoadCompletionCheckStateResponse{State: data}, nil
}
