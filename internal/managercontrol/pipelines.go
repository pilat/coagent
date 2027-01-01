package managercontrol

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"

	"github.com/pilat/coagent/internal/controllerapi"
)

// PipelineReader is the view of stored pipeline documents required by managercontrol.
type PipelineReader interface {
	Pipelines(ctx context.Context, workDir string) ([]controllerapi.Pipeline, error)
	Pipeline(ctx context.Context, id int64) (controllerapi.Pipeline, error)
	BlockOutput(ctx context.Context, executionID int64, maxBytes int) (controllerapi.BlockOutput, error)
}

func (c *controller) ListPipelines(ctx context.Context, workDir string) ([]controllerapi.Pipeline, error) {
	pipelines, err := c.app.pipelines.Pipelines(ctx, cleanDir(workDir))
	if err != nil {
		return nil, fmt.Errorf("read pipelines: %w", err)
	}

	if workDir == "" {
		projects, err := c.ListRecentProjects(ctx)
		if err != nil {
			return nil, err
		}

		listed := make(map[string]bool, len(projects.Projects))
		for _, project := range projects.Projects {
			listed[project.Path] = true
		}

		pipelines = slices.DeleteFunc(pipelines, func(definition controllerapi.Pipeline) bool {
			return !listed[definition.WorkDir]
		})
	}

	return pipelines, nil
}

func (c *controller) SavePipeline(
	ctx context.Context,
	workDir string,
	definition controllerapi.Pipeline,
) (controllerapi.Pipeline, []controllerapi.PipelineProblem, error) {
	projectID, err := c.app.registeredProject(ctx, cleanDir(workDir))
	if err != nil {
		return controllerapi.Pipeline{}, nil, err
	}

	definition.SavedBy = controllerapi.SavedByOperator

	saved, problems, err := c.app.backend.SavePipeline(ctx, projectID, definition)
	if err != nil {
		return controllerapi.Pipeline{}, nil, fmt.Errorf("save pipeline: %w", err)
	}

	if len(problems) > 0 {
		return controllerapi.Pipeline{}, problems, nil
	}

	stored, err := c.pipeline(ctx, saved.ID)

	return stored, nil, err
}

func (c *controller) RemovePipeline(ctx context.Context, pipelineID int64) error {
	if err := c.app.backend.RemovePipeline(ctx, pipelineID); err != nil {
		return fmt.Errorf("remove pipeline: %w", err)
	}

	return nil
}

func (c *controller) pipeline(ctx context.Context, id int64) (controllerapi.Pipeline, error) {
	definition, err := c.app.pipelines.Pipeline(ctx, id)
	if err != nil {
		return controllerapi.Pipeline{}, fmt.Errorf("read pipeline: %w", err)
	}

	return definition, nil
}

// cleanDir keeps an empty path empty: it means every project.
func cleanDir(workDir string) string {
	if workDir == "" {
		return ""
	}

	return filepath.Clean(workDir)
}
