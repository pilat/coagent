package managercontrol

import (
	"context"
	"fmt"
)

func (c *controller) UploadFile(ctx context.Context, id int64, name string, content []byte) (string, error) {
	if err := requireManagerIdentity(c.managerID); err != nil {
		return "", err
	}

	if _, err := c.app.requireRoot(ctx, id); err != nil {
		return "", err
	}

	path, err := c.app.backend.SaveInputFile(ctx, id, name, content)
	if err != nil {
		// The daemon's text is the refusal shown to the caller.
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
		// The daemon's text is the refusal shown to the caller.
		return "", fmt.Errorf("%w", err)
	}

	return path, nil
}
