package daemon

import (
	"context"
	"fmt"

	"github.com/pilat/coagent/internal/config"
	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/pipeline"
	"github.com/pilat/coagent/internal/schedule"
)

// SavePipeline stores a pipeline for later runs, or returns what is wrong with it and stores nothing.
func (s *Service) SavePipeline(
	ctx context.Context,
	projectID int64,
	definition controllerapi.Pipeline,
) (controllerapi.Pipeline, []controllerapi.PipelineProblem, error) {
	problems := pipeline.Validate(
		definition,
		s.checkBlockModel,
		config.CheckBoxImage,
		schedule.Check,
	)
	if len(problems) > 0 {
		return controllerapi.Pipeline{}, problems, nil
	}

	saved, problems, err := s.pipelines.SavePipeline(ctx, projectID, definition)
	if err != nil {
		return controllerapi.Pipeline{}, nil, fmt.Errorf("store pipeline %q: %w", definition.Name, err)
	}

	return saved, problems, nil
}

// RemovePipeline takes a pipeline away; its runs go on.
func (s *Service) RemovePipeline(ctx context.Context, id int64) error {
	if err := s.pipelines.RemovePipeline(ctx, id); err != nil {
		return fmt.Errorf("remove pipeline %d: %w", id, err)
	}

	return nil
}

// checkBlockModel names the model in its refusal; an effort without a model is the default model's.
func (s *Service) checkBlockModel(model, effort string) error {
	if model != "" {
		if err := s.models.configured(model); err != nil {
			return err
		}
	}

	if effort == "" {
		return nil
	}

	_, err := s.models.effort(config.RunningModel(s.config, model), effort, "")

	return err
}
