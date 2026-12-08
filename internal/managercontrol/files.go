package managercontrol

import (
	"context"
	"fmt"

	"github.com/pilat/coagent/internal/controllerapi"
)

func (c *controller) UploadFile(ctx context.Context, id int64, name string, content []byte) (string, error) {
	if _, err := c.app.requireRoot(ctx, id); err != nil {
		return "", err
	}

	path, err := c.app.backend.SaveInputFile(ctx, id, name, content)
	if err != nil {
		return "", fmt.Errorf("%w", err)
	}

	return path, nil
}

func (c *appController) UploadFile(ctx context.Context, id int64, name string, content []byte) (string, error) {
	if err := c.requireSend(ctx, id); err != nil {
		return "", err
	}

	path, err := c.operator.app.backend.SaveInputFile(ctx, id, name, content)
	if err != nil {
		return "", fmt.Errorf("%w", err)
	}

	return path, nil
}

func (c *appController) requireSend(ctx context.Context, id int64) error {
	if _, err := c.root(ctx, id); err != nil {
		return err
	}

	root, err := c.newest(ctx, id)
	if err != nil {
		return err
	}

	if len(c.scope) != 0 && controllerapi.OrchestratorMode(root.Attributes) {
		return fmt.Errorf("orchestrator mode is on for session #%d; a project-scoped app cannot send to it", root.ID)
	}

	return nil
}
