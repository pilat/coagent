package controllerapi

import "context"

// PipelineController keeps projects' pipelines.
type PipelineController interface {
	// ListPipelines lists one project's pipelines, or every visible project's when workDir is empty.
	ListPipelines(ctx context.Context, workDir string) ([]Pipeline, error)
	// SavePipeline stores nothing when it returns problems.
	SavePipeline(ctx context.Context, workDir string, definition Pipeline) (Pipeline, []PipelineProblem, error)
	RemovePipeline(ctx context.Context, pipelineID int64) error
}
