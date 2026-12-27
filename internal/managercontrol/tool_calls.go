package managercontrol

import (
	"context"
	"fmt"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionwire"
)

func (c *controller) ToolCall(
	ctx context.Context, id int64, callID string, maxBytes int,
) (controllerapi.ToolCallDetail, error) {
	if _, err := c.treeRoot(ctx, id); err != nil {
		return controllerapi.ToolCallDetail{}, err
	}

	detail, err := c.app.backend.ToolCall(ctx, id, callID, maxBytes)
	if err != nil {
		return controllerapi.ToolCallDetail{}, fmt.Errorf("read tool call: %w", err)
	}

	return detail, nil
}

func (c *appController) ToolCall(
	ctx context.Context, id int64, callID string, maxBytes int,
) (controllerapi.ToolCallDetail, error) {
	root, err := c.operator.treeRoot(ctx, id)
	if err != nil {
		return controllerapi.ToolCallDetail{}, err
	}

	if _, err = c.root(ctx, root); err != nil {
		return controllerapi.ToolCallDetail{}, fmt.Errorf("session %d not found", id)
	}

	return c.operator.ToolCall(ctx, id, callID, maxBytes)
}

func (c *controller) chatOutputs(
	ctx context.Context, record *sessionwire.SessionRecord, rows []sessionstore.ChatOutput,
) ([]controllerapi.ChatOutput, error) {
	outputs := make([]controllerapi.ChatOutput, 0, len(rows))

	var workDir string

	for _, row := range rows {
		output := chatOutput(record, row)

		if len(row.ToolCalls) == 0 {
			outputs = append(outputs, output)
			continue
		}

		if workDir == "" {
			dir, err := c.app.store.GetProjectWorkDir(ctx, record.ProjectID)
			if err != nil {
				return nil, fmt.Errorf("read output project: %w", err)
			}

			workDir = dir
		}

		output.ToolCalls = c.stepCalls(row.StepCalls, workDir)
		outputs = append(outputs, output)
	}

	return outputs, nil
}

func (c *controller) stepCalls(step sessionstore.StepCalls, workDir string) []controllerapi.ToolCallInfo {
	if len(step.ToolCalls) == 0 {
		return nil
	}

	calls := c.app.backend.TrailCalls(step.ToolCalls, workDir)

	for i := range calls {
		calls[i].State = step.States[calls[i].ID]
	}

	return calls
}
