package agentclient

import (
	"context"
	"encoding/json"

	"go.uber.org/zap"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/session"
	"github.com/pilat/coagent/internal/sessionevent"
)

var _ session.Events = (*events)(nil)

type events struct {
	client    *Client
	sessionID int64
}

func (c *Client) Events(sessionID int64) session.Events {
	return &events{client: c, sessionID: sessionID}
}

func (e *events) Emit(notification sessionevent.Notification) {
	log := logger.Named("agentclient.events")

	data, err := json.Marshal(notification)
	if err == nil {
		_, err = e.client.sessions.Emit(
			context.Background(),
			&agentv1.EmitRequest{SessionId: e.sessionID, Notification: data},
		)
	}

	if err != nil {
		log.Warn(
			"emit",
			zap.Int64("session_id", e.sessionID),
			zap.String("event_type", string(notification.Type)),
			zap.Error(restoreError(err)),
		)
	}
}
