package managercontrol

import (
	"context"
	"fmt"
	"slices"

	"github.com/pilat/coagent/internal/controllerapi"
)

func (c *appController) StartRun(ctx context.Context, start controllerapi.RunStart) (int64, error) {
	start.IdempotencyKey = controllerapi.StartedByAppPrefix + authorKey(c.operator.managerID, start.IdempotencyKey)

	return c.operator.startRun(ctx, start, c.starter(), c.scope)
}

func (c *appController) ListRuns(
	ctx context.Context,
	query controllerapi.RunQuery,
) ([]controllerapi.Run, bool, error) {
	for _, workDir := range query.WorkDirs {
		if !c.scope.coversWorkDir(workDir) {
			return nil, false, fmt.Errorf("list runs: %w",
				controllerapi.OperatorRefusalError(fmt.Sprintf("no project at %q", cleanDir(workDir))))
		}
	}

	if query.WorkDirs == nil && len(c.scope) > 0 {
		query.WorkDirs = slices.Clone(c.scope)
	}

	return c.operator.ListRuns(ctx, query)
}

func (c *appController) Run(ctx context.Context, runID int64) (controllerapi.RunDetails, error) {
	details, err := c.operator.Run(ctx, runID)
	if err != nil {
		return controllerapi.RunDetails{}, err
	}

	if !c.scope.coversWorkDir(details.Run.WorkDir) {
		return controllerapi.RunDetails{}, fmt.Errorf("read run: %w",
			controllerapi.OperatorRefusalError(fmt.Sprintf("run %d not found", runID)))
	}

	return details, nil
}

func (c *appController) StopRun(ctx context.Context, runID int64) error {
	details, err := c.Run(ctx, runID)
	if err != nil {
		return err
	}

	if details.Run.StartedBy != c.starter() {
		return fmt.Errorf("stop run: %w", controllerapi.OperatorRefusalError(fmt.Sprintf(
			"run #%d was not started by this app; you can stop only runs you started", runID)))
	}

	return c.operator.stopRun(ctx, runID, c.operator.managerID)
}

func (*appController) RunAgain(context.Context, int64, string, int) error {
	return fmt.Errorf(
		"run again: %w",
		controllerapi.OperatorRefusalError("an app cannot run a block again; start a new run"),
	)
}

func (c *appController) starter() string {
	return controllerapi.StartedByAppPrefix + c.operator.managerID
}
