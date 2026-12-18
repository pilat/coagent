package agentclient

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/internal/sessionwire"
	"github.com/pilat/coagent/internal/transcript"
)

func (c *Client) Commit(ctx context.Context, commit sessionwire.Commit) (*sessionwire.CommitResult, error) {
	data, err := json.Marshal(commit)
	if err != nil {
		return nil, fmt.Errorf("encode commit: %w", err)
	}

	response, err := c.sessions.Commit(ctx, &agentv1.CommitRequest{SessionId: commit.SessionID, Commit: data})
	if err != nil {
		return nil, restoreError(err)
	}

	return decode[*sessionwire.CommitResult](response.GetResult())
}

func (c *Client) ListPending(ctx context.Context, sessionID int64) ([]*sessionwire.InboxInput, error) {
	response, err := c.sessions.ListPending(ctx, &agentv1.ListPendingRequest{SessionId: sessionID})
	if err != nil {
		return nil, restoreError(err)
	}

	return decode[[]*sessionwire.InboxInput](response.GetInputs())
}

func (c *Client) LoadActiveMessages(ctx context.Context, sessionID int64) ([]*transcript.Message, error) {
	response, err := c.sessions.LoadActiveMessages(ctx, &agentv1.LoadActiveMessagesRequest{SessionId: sessionID})
	if err != nil {
		return nil, restoreError(err)
	}

	return decode[[]*transcript.Message](response.GetMessages())
}

func (c *Client) LoadCompletionCheckState(
	ctx context.Context,
	sessionID int64,
) (*sessionwire.CompletionCheckState, error) {
	response, err := c.sessions.LoadCompletionCheckState(
		ctx,
		&agentv1.LoadCompletionCheckStateRequest{SessionId: sessionID},
	)
	if err != nil {
		return nil, restoreError(err)
	}

	return decode[*sessionwire.CompletionCheckState](response.GetState())
}
