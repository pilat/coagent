package agentserver

import (
	"context"

	"connectrpc.com/connect/v2"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/api/coagent/agent/v1/agentv1connect"
	"github.com/pilat/coagent/internal/sessionwire"
)

// ReadConfig exposes only the owner's credential-safe document to a checked root.
func (s *Server) ReadConfig(
	ctx context.Context,
	request *agentv1.ReadConfigRequest,
) (*agentv1.ReadConfigResponse, error) {
	root, err := s.rootCaller(ctx, request.GetSessionId())
	if err != nil {
		return nil, err
	}

	if err := s.requireGrant(root.ID, agentv1connect.ConfigServiceReadConfigProcedure); err != nil {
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

	var result sessionwire.ConfigEdit

	err = s.spendGrant(root.ID, agentv1connect.ConfigServiceEditConfigProcedure, func() (bool, error) {
		if request.GetToolCallId() == "" {
			return false, connect.Errorf(connect.CodeInvalidArgument, "tool call id is required")
		}

		var changeErr error

		result, changeErr = s.configuration.Edit(ctx, root.ID, request.GetDocument())
		if changeErr != nil {
			return false, maskedCallError(changeErr)
		}

		if result.Refusal != "" {
			return false, nil
		}

		return true, s.postReceipt(
			ctx,
			root.ID,
			request.GetToolCallId(),
			"Config applied — the daemon restarts to load it.",
		)
	})
	if err != nil {
		return nil, err
	}

	return &agentv1.EditConfigResponse{Summary: result.Summary, Refusal: result.Refusal}, nil
}
