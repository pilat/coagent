package managercontrol

import (
	"context"
	"errors"
	"fmt"

	"github.com/pilat/coagent/internal/controllerapi"
)

func (c *controller) previousRun(ctx context.Context, key string, scope projectScope) (int64, error) {
	if key == "" {
		return 0, nil
	}

	runs, _, err := c.app.runs.Runs(ctx, controllerapi.RunQuery{StartKey: key, Limit: 1})
	if err != nil {
		return 0, fmt.Errorf("read previous start: %w", err)
	}

	if len(runs) == 0 {
		return 0, nil
	}

	if !scope.coversWorkDir(runs[0].WorkDir) {
		return 0, missingRunPipeline()
	}

	return runs[0].ID, nil
}

func (c *controller) startPipeline(
	ctx context.Context, id int64, startedBy string, scope projectScope,
) (controllerapi.Pipeline, error) {
	definition, err := c.pipeline(ctx, id)
	if startedBy != controllerapi.StartedByOperator && errors.Is(err, controllerapi.ErrNoPipeline) {
		return controllerapi.Pipeline{}, missingRunPipeline()
	}

	if err != nil {
		return controllerapi.Pipeline{}, err
	}

	if !scope.coversWorkDir(definition.WorkDir) {
		return controllerapi.Pipeline{}, missingRunPipeline()
	}

	return definition, nil
}

func missingRunPipeline() error {
	return fmt.Errorf("read pipeline: %w: %w",
		controllerapi.OperatorRefusalError("pipeline not found"), controllerapi.ErrNoPipeline)
}
