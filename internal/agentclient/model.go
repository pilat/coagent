package agentclient

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/session"
)

var _ session.Model = (*model)(nil)

type model struct {
	client    *Client
	sessionID int64
}

func (c *Client) Model(sessionID int64) session.Model {
	return &model{client: c, sessionID: sessionID}
}

func (m *model) Chat(ctx context.Context, request llmwire.Request) (*llmwire.Response, error) {
	data, err := json.Marshal(request)
	if err != nil {
		return nil, fmt.Errorf("encode model request: %w", err)
	}

	slots := request.ImageSlots()
	images := make([][]byte, len(slots))

	for i, slot := range slots {
		images[i] = slot.Data
	}

	response, err := m.client.models.Chat(ctx, &agentv1.ChatRequest{
		SessionId: m.sessionID, Request: data, Images: images,
	})
	if err != nil {
		return nil, restoreError(err)
	}

	return decode[*llmwire.Response](response.GetResponse())
}
