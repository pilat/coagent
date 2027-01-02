package controllerapi

import "context"

// PipelineController keeps projects' pipelines and launches, reads and steers their runs.
type PipelineController interface {
	// ListPipelines lists one project's pipelines, or every visible project's when workDir is empty.
	ListPipelines(ctx context.Context, workDir string) ([]Pipeline, error)
	// SavePipeline stores nothing when it returns problems.
	SavePipeline(ctx context.Context, workDir string, definition Pipeline) (Pipeline, []PipelineProblem, error)
	RemovePipeline(ctx context.Context, pipelineID int64) error
	StartRun(ctx context.Context, start RunStart) (int64, error)
	// ListRuns pages backwards and reports whether older runs remain.
	ListRuns(ctx context.Context, query RunQuery) ([]Run, bool, error)
	Run(ctx context.Context, runID int64) (RunDetails, error)
	StopRun(ctx context.Context, runID int64) error
	RunAgain(ctx context.Context, runID int64, block string, item int) error
	BlockOutput(ctx context.Context, executionID int64, maxBytes int) (BlockOutput, error)
}
