package agentclient

import (
	"context"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/internal/sessionwire"
)

// ReadConfig returns the current document with the server's secret placeholders.
func (c *Client) ReadConfig(ctx context.Context, sessionID int64) (string, error) {
	response, err := c.configuration.ReadConfig(ctx, &agentv1.ReadConfigRequest{SessionId: sessionID})
	if err != nil {
		return "", restoreError(err)
	}

	return response.GetDocument(), nil
}

// EditConfig preserves a refused candidate separately from transport and apply errors.
func (c *Client) EditConfig(
	ctx context.Context,
	sessionID int64,
	callID string,
	document string,
) (sessionwire.ConfigEdit, error) {
	response, err := c.configuration.EditConfig(ctx, &agentv1.EditConfigRequest{
		SessionId:  sessionID,
		ToolCallId: callID,
		Document:   document,
	})
	if err != nil {
		return sessionwire.ConfigEdit{}, restoreError(err)
	}

	return sessionwire.ConfigEdit{Summary: response.GetSummary(), Refusal: response.GetRefusal()}, nil
}
