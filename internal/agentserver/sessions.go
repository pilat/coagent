package agentserver

import (
	"context"
	"encoding/json"

	"connectrpc.com/connect/v2"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/internal/sessionwire"
)

func (s *Server) Commit(ctx context.Context, request *agentv1.CommitRequest) (*agentv1.CommitResponse, error) {
	id, root, err := s.caller(ctx, request.GetSessionId())
	if err != nil {
		return nil, err
	}

	var commit sessionwire.Commit

	if err := json.Unmarshal(request.GetCommit(), &commit); err != nil {
		return nil, connect.Errorf(connect.CodeInvalidArgument, "%s", err.Error())
	}

	for _, outputs := range [][]sessionwire.Output{commit.Outputs, commit.Unfired.Outputs} {
		for _, output := range outputs {
			if output.Type != sessionwire.OutputMessage {
				return nil, connect.Errorf(
					connect.CodePermissionDenied,
					"output type %q is not written by the agent loop",
					output.Type,
				)
			}

			if output.Session != 0 && output.Session != id {
				return nil, connect.Errorf(
					connect.CodePermissionDenied,
					"output session %d is outside the calling session",
					output.Session,
				)
			}
		}
	}

	commit.SessionID, commit.RootID, commit.Mode = id, root, sessionwire.CommitLoop

	data, err := encode(s.store.Commit(ctx, commit))
	if err != nil {
		return nil, err
	}

	return &agentv1.CommitResponse{Result: data}, nil
}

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
