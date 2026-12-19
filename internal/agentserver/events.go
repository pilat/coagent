package agentserver

import (
	"context"
	"encoding/json"

	"connectrpc.com/connect/v2"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/sessionevent"
)

func (s *Server) Emit(ctx context.Context, request *agentv1.EmitRequest) (*agentv1.EmitResponse, error) {
	id, _, err := s.caller(ctx, request.GetSessionId())
	if err != nil {
		return nil, err
	}

	var notification sessionevent.Notification

	if err := json.Unmarshal(request.GetNotification(), &notification); err != nil {
		return nil, connect.Errorf(connect.CodeInvalidArgument, "%s", err.Error())
	}

	if notification.Type != sessionevent.NotifyMessage && notification.Type != sessionevent.NotifyHeartbeat &&
		notification.Type != sessionevent.NotifyModelWorking && notification.Type != sessionevent.NotifyContextChanged {
		return nil, connect.Errorf(
			connect.CodePermissionDenied,
			"event type %q is not emitted by the agent loop",
			notification.Type,
		)
	}

	notification.Message = logger.Redact(notification.Message)
	s.events.Emit(id, notification)

	return &agentv1.EmitResponse{}, nil
}
