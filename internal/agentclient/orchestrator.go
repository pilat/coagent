package agentclient

import (
	"context"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/internal/orchestrator"
)

// ListSessions leaves visibility and the current mode check with the server.
func (c *Client) ListSessions(ctx context.Context, callerID int64, filter string) ([]orchestrator.Entry, int, error) {
	response, err := c.orchestrator.ListSessions(ctx, &agentv1.ListSessionsRequest{SessionId: callerID, Filter: filter})
	if err != nil {
		return nil, 0, restoreError(err)
	}

	var entries []orchestrator.Entry
	for _, entry := range response.GetSessions() {
		entries = append(entries, orchestrator.Entry{
			ID:         entry.GetId(),
			Name:       entry.GetName(),
			State:      entry.GetState(),
			Activity:   entry.GetActivity().AsTime(),
			Self:       entry.GetSelf(),
			Spawned:    entry.GetSpawned(),
			Subscribed: entry.GetSubscribed(),
			Armed:      entry.GetArmed(),
			Signalled:  entry.GetSignalled(),
		})
	}

	return entries, int(response.GetTotal()), nil
}

// SendToSession returns the resolved target and whether its previous signal remains unread.
func (c *Client) SendToSession(ctx context.Context, callerID, targetID int64, message string) (int64, bool, error) {
	response, err := c.orchestrator.SendToSession(ctx, &agentv1.SendToSessionRequest{
		SessionId: callerID, TargetSessionId: targetID, Message: message,
	})

	return response.GetTargetSessionId(), response.GetSignalUnread(), restoreError(err)
}

// SpawnSession leaves the new root's model, admission and project rules with the server.
func (c *Client) SpawnSession(
	ctx context.Context,
	callerID int64,
	request orchestrator.SpawnRequest,
) (int64, string, error) {
	response, err := c.orchestrator.SpawnSession(ctx, &agentv1.SpawnSessionRequest{
		SessionId: callerID,
		Project:   request.Project,
		Worktree:  request.Worktree,
		Prompt:    request.Prompt,
		Model:     request.Model,
		Effort:    request.Effort,
	})

	return response.GetSpawnedSessionId(), response.GetProject(), restoreError(err)
}

// ReadSession advances only the caller's server-owned read position.
func (c *Client) ReadSession(ctx context.Context, callerID, targetID int64, latest bool) (orchestrator.Page, error) {
	response, err := c.orchestrator.ReadSession(ctx, &agentv1.ReadSessionRequest{
		SessionId: callerID, TargetSessionId: targetID, Latest: latest,
	})
	if err != nil {
		return orchestrator.Page{}, restoreError(err)
	}

	page := orchestrator.Page{
		Requested:        response.GetRequestedSessionId(),
		ID:               response.GetTargetSessionId(),
		Name:             response.GetName(),
		State:            response.GetState(),
		Skipped:          int(response.GetSkipped()),
		Remaining:        int(response.GetRemaining()),
		RemainingAnswers: int(response.GetRemainingAnswers()),
	}
	for _, row := range response.GetRows() {
		page.Rows = append(page.Rows, orchestrator.Row{
			ID:      row.GetId(),
			Kind:    row.GetKind(),
			Content: row.GetContent(),
			Clipped: int(row.GetClipped()),
			At:      row.GetAt().AsTime(),
		})
	}

	return page, nil
}

// Subscribe returns the resolved target without clearing a still-unread signal.
func (c *Client) Subscribe(ctx context.Context, callerID, targetID int64) (int64, bool, error) {
	response, err := c.orchestrator.Subscribe(ctx, &agentv1.SubscribeRequest{
		SessionId: callerID, TargetSessionId: targetID,
	})

	return response.GetTargetSessionId(), response.GetSignalUnread(), restoreError(err)
}

// Unsubscribe preserves any one-shot obligation the server still owes.
func (c *Client) Unsubscribe(ctx context.Context, callerID, targetID int64) (int64, bool, error) {
	response, err := c.orchestrator.Unsubscribe(ctx, &agentv1.UnsubscribeRequest{
		SessionId: callerID, TargetSessionId: targetID,
	})

	return response.GetTargetSessionId(), response.GetWasSubscribed(), restoreError(err)
}

// StopSession uses the server's mode, provenance and lifecycle checks.
func (c *Client) StopSession(ctx context.Context, callerID, targetID int64) (orchestrator.Ended, error) {
	response, err := c.orchestrator.StopSession(ctx, &agentv1.StopSessionRequest{
		SessionId: callerID, TargetSessionId: targetID,
	})
	if err != nil {
		return orchestrator.Ended{}, restoreError(err)
	}

	return endedResult(response.GetEnded()), nil
}

// KillSession uses the server's mode, provenance and lifecycle checks.
func (c *Client) KillSession(ctx context.Context, callerID, targetID int64) (orchestrator.Ended, error) {
	response, err := c.orchestrator.KillSession(ctx, &agentv1.KillSessionRequest{
		SessionId: callerID, TargetSessionId: targetID,
	})
	if err != nil {
		return orchestrator.Ended{}, restoreError(err)
	}

	return endedResult(response.GetEnded()), nil
}

func endedResult(message *agentv1.EndedSession) orchestrator.Ended {
	return orchestrator.Ended{
		ID:      message.GetId(),
		State:   message.GetState(),
		Running: message.GetRunning(),
		Changed: message.GetChanged(),
	}
}
