package daemon

import (
	"context"
	"fmt"
	"slices"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/pipeline"
	"github.com/pilat/coagent/internal/pipelinetext"
	"github.com/pilat/coagent/internal/sessionstore"
)

func (h projectChatHost) ListRuns(
	ctx context.Context, callerID int64, name, state string,
) (string, error) {
	project, err := h.project(ctx, callerID)
	if err != nil {
		return "", err
	}

	query := controllerapi.RunQuery{
		WorkDirs: []string{project.WorkDir}, State: controllerapi.RunState(state), Limit: pipelinetext.ListedRuns,
	}

	if name != "" {
		definition, err := h.pipeline(ctx, project, name)
		if err != nil {
			return "", err
		}

		query.PipelineID = definition.ID
	}

	runs, more, err := h.s.pipelines.Runs(ctx, query)
	if err != nil {
		return "", fmt.Errorf("read the project's runs: %w", err)
	}

	return pipelinetext.RunsText(runs, more), nil
}

func (h projectChatHost) ReadRun(
	ctx context.Context, callerID, runID int64, block string, item int,
) (string, error) {
	project, err := h.project(ctx, callerID)
	if err != nil {
		return "", err
	}

	details, err := h.run(ctx, project, runID)
	if err != nil {
		return "", err
	}

	if block == "" {
		return pipelinetext.RunText(details, item), nil
	}

	output, err := h.output(ctx, details, block, item)
	if err != nil {
		return "", err
	}

	// Without an item both parts of the answer are about the one whose output was found.
	if item == 0 {
		item = output.Execution.Item
	}

	return pipelinetext.RunText(details, item) + "\n\n" + pipelinetext.OutputText(output), nil
}

func (h projectChatHost) StartRun(
	ctx context.Context, callerID int64, name string, inputs map[string]string,
) (string, error) {
	project, err := h.project(ctx, callerID)
	if err != nil {
		return "", err
	}

	definition, err := h.pipeline(ctx, project, name)
	if err != nil {
		return "", err
	}

	if err := h.s.environments.CheckFolder(ctx, project.WorkDir); err != nil {
		return "", fmt.Errorf("check the project of the pipeline: %w", err)
	}

	id, err := h.s.StartRun(ctx, controllerapi.RunStart{
		PipelineID: definition.ID, Inputs: inputs,
	}, controllerapi.StartedByChat)
	if err != nil {
		return "", err
	}

	return fmt.Sprintf("Started run #%d of %q. You get one message when it ends.", id, definition.Name), nil
}

func (h projectChatHost) StopRun(ctx context.Context, callerID, runID int64) (string, error) {
	project, err := h.project(ctx, callerID)
	if err != nil {
		return "", err
	}

	if _, err := h.run(ctx, project, runID); err != nil {
		return "", err
	}

	if err := h.s.stopRun(ctx, runID, delegate{chatID: callerID}); err != nil {
		return "", err
	}

	return fmt.Sprintf("Stopped run #%d.", runID), nil
}

func (h projectChatHost) run(
	ctx context.Context, project sessionstore.ProjectRow, runID int64,
) (controllerapi.RunDetails, error) {
	details, err := h.s.pipelines.Run(ctx, runID)
	if err != nil {
		return controllerapi.RunDetails{}, fmt.Errorf("%w", err)
	}

	// The same words as for a number that names no run.
	if details.Run.WorkDir != project.WorkDir {
		return controllerapi.RunDetails{}, fmt.Errorf("run %d not found", runID)
	}

	return details, nil
}

// output reads what the newest execution of the block has written: a working agent's latest message, an ended
// one's answer, or the end of a command's log. Inside the newest execution of a group, 0 asks for the newest item.
func (h projectChatHost) output(
	ctx context.Context, details controllerapi.RunDetails, block string, item int,
) (pipelinetext.Output, error) {
	execution := newestExecution(details, block, item)
	found := pipelinetext.Output{Execution: execution}

	if execution.ID == 0 {
		return found, fmt.Errorf("run #%d has not come to a block %q", details.Run.ID, block)
	}

	group := slices.ContainsFunc(details.Pipeline.Blocks, func(block controllerapi.Block) bool {
		return block.Name == execution.Block && block.Kind == controllerapi.BlockKindGroup
	})
	if group && !execution.State.Ended() {
		return found, nil
	}

	if execution.SessionID == 0 && !group {
		log, err := h.s.pipelines.BlockOutput(ctx, execution.ID, pipelinetext.OutputBytes)
		if err != nil {
			return found, fmt.Errorf("read the output of block %q: %w", block, err)
		}

		found.Text, found.Cut = string(log.Content), log.OmittedBytes > 0

		return found, nil
	}

	var err error

	if execution.State.Ended() {
		found.Text, err = h.s.pipelines.HandedOn(ctx, execution.ID)
	} else {
		found.Text, err = h.s.store.LatestMessage(ctx, execution.SessionID)
	}

	if err != nil {
		return found, fmt.Errorf("read the output of block %q: %w", block, err)
	}

	text, dropped := logger.RedactTail(found.Text, pipelinetext.OutputBytes)
	found.Text, found.Cut = text, dropped > 0

	return found, nil
}

// newestExecution returns the last execution of a block, or a zero value. Inside a group only the group's newest
// execution counts; item 0 asks for its newest item.
func newestExecution(details controllerapi.RunDetails, block string, item int) controllerapi.BlockExecution {
	groupID := func() int64 {
		group, inside := pipeline.GroupOf(details.Pipeline, block)
		if !inside {
			return 0
		}

		for _, execution := range slices.Backward(details.Executions) {
			if execution.Block == group.Name {
				return execution.ID
			}
		}

		return 0
	}()

	for _, execution := range slices.Backward(details.Executions) {
		if execution.Block == block && execution.GroupID == groupID &&
			(groupID == 0 || item == 0 || execution.Item == item) {
			return execution
		}
	}

	return controllerapi.BlockExecution{}
}
