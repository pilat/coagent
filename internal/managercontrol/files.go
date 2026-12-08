package managercontrol

import (
	"context"
	"fmt"

	"github.com/pilat/coagent/internal/controllerapi"
)

func (c *controller) OutputFile(
	ctx context.Context, id, outputID, offset int64, maxBytes int,
) (controllerapi.OutputFileContent, error) {
	record, err := c.chatSession(ctx, id)
	if err != nil {
		return controllerapi.OutputFileContent{}, err
	}

	content, err := c.app.backend.OutputFile(ctx, record.ID, outputID, offset, maxBytes)
	if err != nil {
		// The daemon's text is the refusal shown to the caller.
		return controllerapi.OutputFileContent{}, fmt.Errorf("%w", err)
	}

	return content, nil
}

func (c *appController) OutputFile(
	ctx context.Context, id, outputID, offset int64, maxBytes int,
) (controllerapi.OutputFileContent, error) {
	if _, err := c.root(ctx, id); err != nil {
		return controllerapi.OutputFileContent{}, err
	}

	return c.operator.OutputFile(ctx, id, outputID, offset, maxBytes)
}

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
