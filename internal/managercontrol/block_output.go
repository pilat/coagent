package managercontrol

import (
	"context"
	"errors"
	"fmt"

	"github.com/pilat/coagent/internal/controllerapi"
)

// BlockOutput returns the masked tail of a command execution's combined streams.
func (c *controller) BlockOutput(
	ctx context.Context, executionID int64, maxBytes int,
) (controllerapi.BlockOutput, error) {
	output, err := c.app.pipelines.BlockOutput(ctx, executionID, maxBytes)
	if err != nil {
		return controllerapi.BlockOutput{}, fmt.Errorf("read block output: %w", err)
	}

	return output, nil
}

// BlockOutput answers for another project's execution as for one that does not exist.
func (c *appController) BlockOutput(
	ctx context.Context, executionID int64, maxBytes int,
) (controllerapi.BlockOutput, error) {
	output, err := c.operator.BlockOutput(ctx, executionID, maxBytes)
	if err != nil {
		return controllerapi.BlockOutput{}, err
	}

	if _, err := c.Run(ctx, output.RunID); err != nil {
		if _, refused := errors.AsType[controllerapi.OperatorRefusalError](err); !refused {
			return controllerapi.BlockOutput{}, err
		}

		return controllerapi.BlockOutput{}, fmt.Errorf("read block output: %w", controllerapi.ErrNoBlockOutput)
	}

	return output, nil
}
