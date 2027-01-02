package managercontrol

import (
	"context"
	"fmt"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/sessionwire"
)

// RunReader is the view of runs and their sessions required by managercontrol.
type RunReader interface {
	Runs(ctx context.Context, query controllerapi.RunQuery) ([]controllerapi.Run, bool, error)
	Run(ctx context.Context, id int64) (controllerapi.RunDetails, error)
	SessionRuns(ctx context.Context, sessionIDs []int64) (map[int64]int64, error)
}

func (c *controller) StartRun(ctx context.Context, start controllerapi.RunStart) (int64, error) {
	start.IdempotencyKey = "user:" + authorKey(c.managerID, start.IdempotencyKey)

	return c.startRun(ctx, start, controllerapi.StartedByOperator, nil)
}

func (c *controller) ListRuns(ctx context.Context, query controllerapi.RunQuery) ([]controllerapi.Run, bool, error) {
	for i, workDir := range query.WorkDirs {
		query.WorkDirs[i] = cleanDir(workDir)
	}

	runs, more, err := c.app.runs.Runs(ctx, query)
	if err != nil {
		return nil, false, fmt.Errorf("read runs: %w", err)
	}

	return runs, more, nil
}

func (c *controller) Run(ctx context.Context, runID int64) (controllerapi.RunDetails, error) {
	details, err := c.app.runs.Run(ctx, runID)
	if err != nil {
		return controllerapi.RunDetails{}, fmt.Errorf("read run: %w", err)
	}

	return details, nil
}

func (c *controller) StopRun(ctx context.Context, runID int64) error {
	return c.stopRun(ctx, runID, "")
}

func (c *controller) RunAgain(ctx context.Context, runID int64, block string, item int) error {
	if err := c.app.backend.RunAgain(ctx, runID, block, item); err != nil {
		return fmt.Errorf("request another execution: %w", err)
	}

	return nil
}

func (c *controller) startRun(
	ctx context.Context, start controllerapi.RunStart, startedBy string, scope projectScope,
) (int64, error) {
	if err := requireManagerIdentity(c.managerID); err != nil {
		return 0, err
	}

	if id, err := c.previousRun(ctx, start.IdempotencyKey, scope); err != nil || id != 0 {
		return id, err
	}

	definition, err := c.startPipeline(ctx, start.PipelineID, startedBy, scope)
	if err != nil {
		return 0, err
	}

	if err := c.app.environments.CheckFolder(ctx, definition.WorkDir); err != nil {
		return 0, fmt.Errorf("check the project of the pipeline: %w", err)
	}

	id, err := c.app.backend.StartRun(ctx, start, startedBy)
	if err != nil {
		return 0, fmt.Errorf("request pipeline launch: %w", err)
	}

	return id, nil
}

func (c *controller) stopRun(ctx context.Context, runID int64, app string) error {
	if err := c.app.backend.StopRun(ctx, runID, app); err != nil {
		return fmt.Errorf("request run stop: %w", err)
	}

	return nil
}

// recordRuns maps the roots that carry out a block to their runs.
func (s *service) recordRuns(ctx context.Context, records []*sessionwire.SessionRecord) (map[int64]int64, error) {
	ids := make([]int64, 0, len(records))
	for _, record := range records {
		ids = append(ids, record.ID)
	}

	runs, err := s.runs.SessionRuns(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("read the runs of sessions: %w", err)
	}

	return runs, nil
}
