package pipelinestore

import (
	"context"
	"fmt"
	"slices"

	"github.com/pilat/coagent/internal/controllerapi"
)

// Pipelines returns one registered project's pipelines, or every project's when workDir is empty, in creation order.
func (s *Store) Pipelines(ctx context.Context, workDir string) ([]controllerapi.Pipeline, error) {
	return s.listPipelines(ctx, pipelineSelect+`(?1 = '' OR j.work_dir = ?1) ORDER BY p.id`, workDir)
}

// Pipeline returns one pipeline unless it has been removed.
func (s *Store) Pipeline(ctx context.Context, id int64) (controllerapi.Pipeline, error) {
	found, err := s.listPipelines(ctx, pipelineSelect+`p.id = ?1 ORDER BY p.id`, id)
	if err != nil {
		return controllerapi.Pipeline{}, err
	}

	if len(found) == 0 {
		return controllerapi.Pipeline{}, controllerapi.ErrNoPipeline
	}

	return found[0], nil
}

func (s *Store) listPipelines(ctx context.Context, query string, value any) ([]controllerapi.Pipeline, error) {
	rows, err := s.db.QueryContext(ctx, query, value)
	if err != nil {
		return nil, fmt.Errorf("list pipelines: %w", err)
	}
	defer rows.Close()

	var pipelines []controllerapi.Pipeline

	for rows.Next() {
		definition, err := scanPipeline(rows)
		if err != nil {
			return nil, err
		}

		pipelines = append(pipelines, s.describe(definition))
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate pipelines: %w", err)
	}

	if err := s.addLastRuns(ctx, pipelines); err != nil {
		return nil, err
	}

	for i := range pipelines {
		if err := s.addScheduleHistory(ctx, &pipelines[i]); err != nil {
			return nil, err
		}
	}

	return pipelines, nil
}

// describe adds what an AI block would start on now. Without a usable model it reads as having none.
func (s *Store) describe(definition controllerapi.Pipeline) controllerapi.Pipeline {
	definition.Blocks = s.describeBlocks(definition.Blocks)

	return definition
}

func (s *Store) describeBlocks(blocks []controllerapi.Block) []controllerapi.Block {
	described := slices.Clone(blocks)

	for i, block := range described {
		if block.Kind == controllerapi.BlockKindAI {
			settings := block.Settings()
			described[i].RunningModel, described[i].RunningEffort, _ = s.settle(settings.Model, settings.Effort)
		}

		if block.Group != nil {
			group := *block.Group
			group.Blocks = s.describeBlocks(group.Blocks)
			described[i].Group = &group
		}
	}

	return described
}
