package agentserver

import (
	"context"
	"encoding/json"

	"connectrpc.com/connect/v2"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/internal/sessionevent"
	"github.com/pilat/coagent/internal/sessionwire"
)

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

func (s *Server) Emit(ctx context.Context, request *agentv1.EmitRequest) (*agentv1.EmitResponse, error) {
	id, _, err := s.caller(ctx, request.GetSessionId())
	if err != nil {
		return nil, err
	}

	var notification sessionevent.Notification

	if err := json.Unmarshal(request.GetNotification(), &notification); err != nil {
		return nil, connect.Errorf(connect.CodeInvalidArgument, "%s", err.Error())
	}

	s.events.Emit(id, notification)

	return &agentv1.EmitResponse{}, nil
}
