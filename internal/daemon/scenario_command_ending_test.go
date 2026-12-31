package daemon

import (
	"context"
	"io"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/environment"
)

func TestHarnessScenario_ServiceEndingLeavesACommandForBoot(t *testing.T) {
	for _, loop := range []bool{false, true} {
		t.Run(map[bool]string{false: "failure path", true: "limited way back"}[loop], func(t *testing.T) {
			ending := make(chan struct{})
			var calls atomic.Int32
			first := newHarness(
				t,
				harnessOptions{
					runCommand: func(ctx context.Context, _ environment.Command, _, _ io.Writer) (int, error) {
						if calls.Add(1) == 1 {
							close(ending)
						}
						require.NoError(t, ctx.Err())
						return -1, assert.AnError
					},
				},
			)
			first.mgr.ending = ending
			id := first.startRun(endingCommandDefinition(loop), nil)
			waitCommandWorkers(t, first)
			require.Equal(t, controllerapi.BlockRunning, first.execution(id, "Deploy").State)
			require.Zero(t, first.execution(id, "Rollback").ID)
			assert.Equal(t, int32(1), calls.Load())
			first.opts.runCommand = func(context.Context, environment.Command, io.Writer, io.Writer) (int, error) {
				calls.Add(1)
				return 0, nil
			}
			second := first.restart(nil)
			require.NoError(t, second.mgr.Start(second.ctx))
			second.waitRun(id, controllerapi.RunSucceeded)
			assert.Equal(t, 1, second.execution(id, "Rollback").Attempt)
			if loop {
				assert.Equal(t, 2, second.execution(id, "Deploy").Attempt)
				assert.Equal(t, int32(3), calls.Load())
			} else {
				assert.Equal(t, interruptedByRestart, second.execution(id, "Deploy").Reason)
				assert.Equal(t, int32(2), calls.Load())
			}
		})
	}
}

func TestHarnessScenario_ServiceEndingKeepsACommandsOwnEndWithoutStartingItsSuccessor(t *testing.T) {
	ending := make(chan struct{})
	var calls atomic.Int32
	first := newHarness(
		t,
		harnessOptions{runCommand: func(context.Context, environment.Command, io.Writer, io.Writer) (int, error) {
			if calls.Add(1) == 1 {
				close(ending)
			}
			return 0, nil
		}},
	)
	first.mgr.ending = ending
	id := first.startRun(pipelineOf([]controllerapi.Block{bashBlock("Deploy", "deploy"), bashBlock("Next", "next")},
		after("", "Deploy"), after("Deploy", "Next")), nil)
	waitCommandWorkers(t, first)
	require.Equal(t, controllerapi.BlockDone, first.execution(id, "Deploy").State)
	require.Equal(t, controllerapi.BlockRunning, first.execution(id, "Next").State)
	assert.Equal(t, int32(1), calls.Load())
	second := first.restart(nil)
	require.NoError(t, second.mgr.Start(second.ctx))
	second.waitRun(id, controllerapi.RunFailed)
	assert.Equal(t, interruptedByRestart, second.execution(id, "Next").Reason)
	assert.Equal(t, controllerapi.BlockDone, second.execution(id, "Deploy").State)
	assert.Equal(t, int32(1), calls.Load())
}

func TestHarnessScenario_ServiceEndingDoesNotLaunchACommittedCommand(t *testing.T) {
	var calls atomic.Int32
	h := newHarness(
		t,
		harnessOptions{runCommand: func(context.Context, environment.Command, io.Writer, io.Writer) (int, error) {
			calls.Add(1)
			return 0, nil
		}},
	)
	ending := make(chan struct{})
	h.mgr.ending = ending
	close(ending)
	id := h.startRun(commandOnlyDefinition(), nil)
	waitCommandWorkers(t, h)
	assert.Zero(t, calls.Load())
	assert.Equal(t, controllerapi.BlockRunning, h.execution(id, "Build").State)
}

func endingCommandDefinition(loop bool) controllerapi.Pipeline {
	definition := pipelineOf([]controllerapi.Block{bashBlock("Deploy", "deploy"), bashBlock("Rollback", "rollback")},
		after("", "Deploy"), controllerapi.Connection{From: "Deploy", To: "Rollback", On: controllerapi.OnFailure})
	if loop {
		definition.Connections = append(
			definition.Connections,
			controllerapi.Connection{From: "Rollback", To: "Deploy", Limit: 1},
		)
	}
	return definition
}

func waitCommandWorkers(t *testing.T, h *harness) {
	t.Helper()
	h.waitUntil("all registered command workers return", func() bool {
		empty := true
		h.mgr.commands.Range(func(_, _ any) bool {
			empty = false
			return false
		})
		return empty
	})
}
