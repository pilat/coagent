package agentserver

import (
	"context"
	"encoding/json"

	"connectrpc.com/connect/v2"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/internal/sessionwire"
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

func (s *Server) LookupRead(
	ctx context.Context,
	request *agentv1.LookupReadRequest,
) (*agentv1.LookupReadResponse, error) {
	id, _, err := s.caller(ctx, request.GetSessionId())
	if err != nil {
		return nil, err
	}

	record, found, err := s.store.LookupRead(ctx, id, request.GetPath())

	data, err := encode(record, err)
	if err != nil {
		return nil, err
	}

	return &agentv1.LookupReadResponse{Found: found, Record: data}, nil
}

func (s *Server) RecordRead(
	ctx context.Context,
	request *agentv1.RecordReadRequest,
) (*agentv1.RecordReadResponse, error) {
	id, _, err := s.caller(ctx, request.GetSessionId())
	if err != nil {
		return nil, err
	}

	var record sessionwire.FileReadRecord

	if err := json.Unmarshal(request.GetRecord(), &record); err != nil {
		return nil, connect.Errorf(connect.CodeInvalidArgument, "%s", err.Error())
	}

	if err := s.store.RecordRead(ctx, id, request.GetPath(), record); err != nil {
		return nil, storeError(err)
	}

	return &agentv1.RecordReadResponse{}, nil
}
