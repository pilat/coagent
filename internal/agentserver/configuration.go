package agentserver

import (
	"context"

	"github.com/pilat/coagent/api/coagent/agent/v1"
)

// ReadConfig exposes only the owner's credential-safe document to a checked root.
func (s *Server) ReadConfig(
	ctx context.Context,
	request *agentv1.ReadConfigRequest,
) (*agentv1.ReadConfigResponse, error) {
	if _, err := s.rootCaller(ctx, request.GetSessionId()); err != nil {
		return nil, err
	}

	document, err := s.configuration.Read()
	if err != nil {
		return nil, maskedCallError(err)
	}

	return &agentv1.ReadConfigResponse{Document: document}, nil
}

// EditConfig returns a refused candidate as an outcome rather than a failed call.
func (s *Server) EditConfig(
	ctx context.Context,
	request *agentv1.EditConfigRequest,
) (*agentv1.EditConfigResponse, error) {
	root, err := s.rootCaller(ctx, request.GetSessionId())
	if err != nil {
		return nil, err
	}

	result, err := s.configuration.Edit(ctx, root.ID, request.GetDocument())
	if err != nil {
		return nil, maskedCallError(err)
	}

	return &agentv1.EditConfigResponse{Summary: result.Summary, Refusal: result.Refusal}, nil
}
