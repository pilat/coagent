package builtin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/pilat/coagent/internal/tool"
)

// SendToSubagentParams are the parameters for send_to_subagent.
type SendToSubagentParams struct {
	ID      int64  `json:"id"`
	Message string `json:"message"`
}

// sendToSubagentTool durably queues follow-up work for an existing
// subagent session, re-engaging it when necessary.
type sendToSubagentTool struct {
	spawner  Spawner
	callerID int64
}

var _ tool.Tool = (*sendToSubagentTool)(nil)

// NewSendToSubagentTool binds follow-up authority to callerID's descendants.
func NewSendToSubagentTool(sp Spawner, callerID int64) tool.Tool {
	return &sendToSubagentTool{spawner: sp, callerID: callerID}
}

func (t *sendToSubagentTool) ID() string { return tool.IDSendToSubagent }

func (t *sendToSubagentTool) ParallelSafe() bool { return false }

func (t *sendToSubagentTool) Description() string {
	return `Durably enqueue a follow-up message to the same subagent session previously launched with task, whether it was foreground or background.

Use this for related follow-up work while preserving that session's full context, including when re-engaging a finished subagent. For browser follow-ups, start a new task with the previous findings unless continuing an unfinished flow that needs this session's action history. Treat explore as a single research assignment; do not routinely resume it or request confirmation of its findings. After a completed foreground task, this follow-up runs asynchronously and its result arrives automatically in a later turn. Continue only useful independent work; when none remains, briefly report what is still running and end the response to wait for the result. This is not a status check. Do not use sleep or schedule to poll.`
}

func (t *sendToSubagentTool) Parameters() json.RawMessage {
	return json.RawMessage(`{
		"type": "object",
		"properties": {
			"id": {
				"type": "integer",
				"description": "Numeric subagent_id shown in the task result; not a process ID or tool-call ID"
			},
			"message": {
				"type": "string",
				"description": "The follow-up instruction for the subagent"
			}
		},
		"required": ["id", "message"]
	}`)
}

func (t *sendToSubagentTool) Execute(ctx context.Context, params json.RawMessage) (*tool.Result, error) {
	if t.spawner == nil {
		return nil, errors.New("subagents are not available in this context")
	}

	var p SendToSubagentParams
	if err := json.Unmarshal(params, &p); err != nil {
		return nil, fmt.Errorf("invalid parameters: %w", err)
	}

	if p.ID == 0 {
		return nil, errors.New("id is required")
	}

	if p.Message == "" {
		return nil, errors.New("message is required")
	}

	parentID, err := t.spawner.SendToChild(ctx, t.callerID, p.ID, tool.CallIDFromContext(ctx), p.Message)
	if err != nil {
		return nil, fmt.Errorf("send to subagent: %w", err)
	}

	output := fmt.Sprintf(
		"Follow-up durably accepted for subagent session #%d. Its next result will arrive automatically in a new turn; do not poll. "+
			"Do not poll with sleep, schedule, or get_subagent_result. "+
			"Do not poll with tools; continue only useful independent work. "+
			"When no useful independent work remains, briefly report what is still running and end the response",
		p.ID,
	)
	if parentID != t.callerID {
		output = fmt.Sprintf(
			"Message queued for subagent #%d. Its result goes to its parent #%d, not to you; #%[2]d reports to you as usual.",
			p.ID,
			parentID,
		)
	}

	return &tool.Result{
		Title:  fmt.Sprintf("sent to subagent #%d", p.ID),
		Output: output,
		Metadata: map[string]any{
			"id": p.ID,
		},
	}, nil
}
