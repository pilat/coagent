package subagent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/pilat/coagent/internal/tool"
)

var _ tool.Tool = (*stopSubagentTool)(nil)

type stopSubagentParams struct {
	ID int64 `json:"id"`
}

type stopSubagentTool struct {
	spawner  Spawner
	parentID int64
}

// NewStopSubagentTool binds stopping authority to the launching session.
func NewStopSubagentTool(sp Spawner, parentID int64) tool.Tool {
	return &stopSubagentTool{spawner: sp, parentID: parentID}
}

func (t *stopSubagentTool) ID() string { return "stop_subagent" }

func (t *stopSubagentTool) ParallelSafe() bool { return false }

func (t *stopSubagentTool) Description() string {
	return `Stop a subagent this session launched with task, now: its running model call and tool calls, its background processes and its own subagents end. Use it for a subagent that loops, runs away, burns budget or is no longer needed. Its session keeps its history and a later send_to_subagent starts a new round on it; no result arrives for the stopped round. Only your own subagents can be stopped, not theirs; a subagent that already finished is left as it is. A foreground task you are waiting on cannot be stopped this way.`
}

func (t *stopSubagentTool) Parameters() json.RawMessage {
	return json.RawMessage(`{
		"type": "object",
		"properties": {
			"id": {
				"type": "integer",
				"description": "Numeric subagent_id shown in the task result; not a process ID or tool-call ID"
			}
		},
		"required": ["id"]
	}`)
}

func (t *stopSubagentTool) Execute(ctx context.Context, params json.RawMessage) (*tool.Result, error) {
	if t.spawner == nil {
		return nil, errors.New("subagents are not available in this context")
	}

	var p stopSubagentParams
	if err := json.Unmarshal(params, &p); err != nil {
		return nil, fmt.Errorf("invalid parameters: %w", err)
	}

	if p.ID == 0 {
		return nil, errors.New("id is required")
	}

	res, err := t.spawner.StopChild(ctx, t.parentID, p.ID)
	if err != nil {
		return nil, fmt.Errorf("stop subagent: %w", err)
	}

	output := fmt.Sprintf("Subagent #%d is %s; nothing to stop.", res.ChildID, res.State)
	if res.Changed {
		output = fmt.Sprintf(
			"Stopped subagent #%d: whatever it was running — model and tool calls, its own subagents, its background processes and queued work — was cancelled. It keeps its history: send_to_subagent starts a new round on it. No result will arrive for the stopped round.",
			res.ChildID,
		)
	}

	return &tool.Result{
		Title:  fmt.Sprintf("stop subagent #%d", res.ChildID),
		Output: output,
		Metadata: map[string]any{
			"id":      res.ChildID,
			"state":   res.State,
			"changed": res.Changed,
		},
	}, nil
}
