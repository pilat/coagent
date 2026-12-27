package agentclient

import (
	"context"
	"strings"

	"github.com/pilat/coagent/api/coagent/agent/v1"
	"github.com/pilat/coagent/internal/sessionwire"
)

// Spawn sends the call and type definition's choices for the server to settle.
func (c *Client) Spawn(ctx context.Context, request sessionwire.SubagentSpawn) (sessionwire.SubagentResult, error) {
	response, err := c.subagents.SpawnSubagent(ctx, &agentv1.SpawnSubagentRequest{
		SessionId:      request.ParentID,
		AgentType:      request.AgentType,
		AgentTypeModel: request.AgentModel,
		Prompt:         strings.ToValidUTF8(request.Prompt, "\uFFFD"),
		Model:          request.Model,
		Effort:         request.ReasoningLevel,
		Foreground:     request.Blocking,
		TaskCallId:     request.TaskCallID,
	})
	if err != nil {
		return sessionwire.SubagentResult{}, restoreError(err)
	}

	return subagentResult(response.GetSubagent()), nil
}

// Result reads a snapshot only when the server accepts the caller's ancestry.
func (c *Client) Result(ctx context.Context, callerID, childID int64) (sessionwire.SubagentResult, error) {
	response, err := c.subagents.GetSubagentResult(ctx, &agentv1.GetSubagentResultRequest{
		SessionId: callerID, SubagentId: childID,
	})
	if err != nil {
		return sessionwire.SubagentResult{}, restoreError(err)
	}

	return subagentResult(response.GetSubagent()), nil
}

// SendToChild preserves the originating call id when a follow-up opens another round.
func (c *Client) SendToChild(ctx context.Context, callerID, childID int64, callID, message string) (int64, error) {
	response, err := c.subagents.SendToSubagent(ctx, &agentv1.SendToSubagentRequest{
		SessionId:  callerID,
		SubagentId: childID,
		ToolCallId: callID,
		Message:    message,
	})

	return response.GetParentId(), restoreError(err)
}

// StopChild leaves launching-parent authority and the subtree stop boundary on the server.
func (c *Client) StopChild(ctx context.Context, parentID, childID int64) (sessionwire.SubagentStop, error) {
	response, err := c.subagents.StopSubagent(ctx, &agentv1.StopSubagentRequest{
		SessionId: parentID, SubagentId: childID,
	})
	if err != nil {
		return sessionwire.SubagentStop{}, restoreError(err)
	}

	return sessionwire.SubagentStop{
		ChildID: response.GetSubagentId(),
		State:   sessionwire.SubagentState(response.GetState()),
		Changed: response.GetStopped(),
	}, nil
}

// LinkPending checks an exact persisted task call before the tool renders its skill.
func (c *Client) LinkPending(ctx context.Context, parentID int64, taskCallID string) (bool, error) {
	response, err := c.subagents.LinkPending(ctx, &agentv1.LinkPendingRequest{
		SessionId: parentID, TaskCallId: taskCallID,
	})

	return response.GetPending(), restoreError(err)
}

func subagentResult(message *agentv1.Subagent) sessionwire.SubagentResult {
	return sessionwire.SubagentResult{
		ChildID:   message.GetId(),
		State:     sessionwire.SubagentState(message.GetState()),
		Terminal:  message.GetTerminal(),
		Output:    message.GetOutput(),
		Iteration: int(message.GetIterations()),
		Outcome:   sessionwire.SubagentOutcome(message.GetOutcome()),
	}
}
