package managercontrol

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/pilat/coagent/internal/controllerapi"
)

func (c *controller) BackgroundProcesses(
	ctx context.Context, id int64, before string, limit int,
) ([]controllerapi.BackgroundProcessInfo, bool, error) {
	if _, err := c.treeRoot(ctx, id); err != nil {
		return nil, false, err
	}

	rows, more, err := c.app.backend.BackgroundProcesses(ctx, id, before, limit)
	if err != nil {
		return nil, false, fmt.Errorf("read background processes: %w", err)
	}

	return rows, more, nil
}

func (c *controller) BackgroundProcessOutput(
	ctx context.Context, id int64, processID string, maxBytes int,
) (controllerapi.BackgroundProcessOutput, error) {
	if _, err := c.treeRoot(ctx, id); err != nil {
		return controllerapi.BackgroundProcessOutput{}, err
	}

	output, err := c.app.backend.BackgroundProcessOutput(ctx, id, processID, maxBytes)
	if err != nil {
		return controllerapi.BackgroundProcessOutput{}, fmt.Errorf("read background process output: %w", err)
	}

	return output, nil
}

func (c *appController) BackgroundProcesses(
	ctx context.Context, id int64, before string, limit int,
) ([]controllerapi.BackgroundProcessInfo, bool, error) {
	root, err := c.operator.treeRoot(ctx, id)
	if err != nil {
		return nil, false, err
	}

	if _, err = c.root(ctx, root); err != nil {
		return nil, false, fmt.Errorf("session %d not found", id)
	}

	return c.operator.BackgroundProcesses(ctx, id, before, limit)
}

func (c *appController) BackgroundProcessOutput(
	ctx context.Context, id int64, processID string, maxBytes int,
) (controllerapi.BackgroundProcessOutput, error) {
	root, err := c.operator.treeRoot(ctx, id)
	if err != nil {
		return controllerapi.BackgroundProcessOutput{}, err
	}

	if _, err = c.root(ctx, root); err != nil {
		return controllerapi.BackgroundProcessOutput{}, fmt.Errorf("session %d not found", id)
	}

	return c.operator.BackgroundProcessOutput(ctx, id, processID, maxBytes)
}

func (c *controller) treeRoot(ctx context.Context, id int64) (int64, error) {
	if err := requireManagerIdentity(c.managerID); err != nil {
		return 0, err
	}

	record, err := c.app.store.GetSession(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, fmt.Errorf("session %d not found", id)
	}

	if err != nil {
		return 0, fmt.Errorf("load session %d: %w", id, err)
	}

	if record.ParentID != 0 {
		return record.RootID, nil
	}

	return record.ID, nil
}
