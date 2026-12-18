package agentserver

import (
	"context"

	"github.com/pilat/coagent/api/coagent/agent/v1"
)

func (s *Server) HasBackgroundWakeSource(
	ctx context.Context,
	request *agentv1.HasBackgroundWakeSourceRequest,
) (*agentv1.HasBackgroundWakeSourceResponse, error) {
	id, _, err := s.caller(ctx, request.GetSessionId())
	if err != nil {
		return nil, err
	}

	value, err := s.store.HasBackgroundWakeSource(ctx, id)
	if err != nil {
		return nil, storeError(err)
	}

	return &agentv1.HasBackgroundWakeSourceResponse{HasSource: value}, nil
}

func (s *Server) HasOutstandingResponseRecovery(
	ctx context.Context,
	request *agentv1.HasOutstandingResponseRecoveryRequest,
) (*agentv1.HasOutstandingResponseRecoveryResponse, error) {
	id, _, err := s.caller(ctx, request.GetSessionId())
	if err != nil {
		return nil, err
	}

	value, err := s.store.HasOutstandingResponseRecovery(ctx, id)
	if err != nil {
		return nil, storeError(err)
	}

	return &agentv1.HasOutstandingResponseRecoveryResponse{Outstanding: value}, nil
}

func (s *Server) GetChildSessionStats(
	ctx context.Context,
	request *agentv1.GetChildSessionStatsRequest,
) (*agentv1.GetChildSessionStatsResponse, error) {
	_, root, err := s.caller(ctx, request.GetSessionId())
	if err != nil {
		return nil, err
	}

	count, iterations, err := s.store.GetChildSessionStats(ctx, root)
	if err != nil {
		return nil, storeError(err)
	}

	return &agentv1.GetChildSessionStatsResponse{Count: int64(count), Iterations: int64(iterations)}, nil
}

func (s *Server) GetSessionTreeUsage(
	ctx context.Context,
	request *agentv1.GetSessionTreeUsageRequest,
) (*agentv1.GetSessionTreeUsageResponse, error) {
	_, root, err := s.caller(ctx, request.GetSessionId())
	if err != nil {
		return nil, err
	}

	prompt, completion, cost, err := s.store.GetSessionTreeUsage(ctx, root)
	if err != nil {
		return nil, storeError(err)
	}

	return &agentv1.GetSessionTreeUsageResponse{
		PromptTokens:     int64(prompt),
		CompletionTokens: int64(completion),
		CostUsd:          cost,
	}, nil
}
