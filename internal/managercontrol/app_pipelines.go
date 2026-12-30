package managercontrol

import (
	"context"
	"fmt"

	"github.com/pilat/coagent/internal/controllerapi"
)

func (c *appController) ListPipelines(ctx context.Context, workDir string) ([]controllerapi.Pipeline, error) {
	all, err := c.operator.ListPipelines(ctx, workDir)
	if err != nil {
		return nil, err
	}

	var pipelines []controllerapi.Pipeline

	for _, definition := range all {
		if c.scope.coversWorkDir(definition.WorkDir) {
			pipelines = append(pipelines, definition)
		}
	}

	return pipelines, nil
}

func (*appController) SavePipeline(
	context.Context, string, controllerapi.Pipeline,
) (controllerapi.Pipeline, []controllerapi.PipelineProblem, error) {
	return controllerapi.Pipeline{}, nil, fmt.Errorf(
		"save pipeline: %w",
		controllerapi.OperatorRefusalError("an app cannot change pipelines"),
	)
}

func (*appController) RemovePipeline(context.Context, int64) error {
	return fmt.Errorf("remove pipeline: %w", controllerapi.OperatorRefusalError("an app cannot remove pipelines"))
}
