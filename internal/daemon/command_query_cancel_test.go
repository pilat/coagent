package daemon

import (
	"context"
	"io"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/environment"
	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/pipelinestore"
)

func TestCommand_AStopDuringTheExecutionQueryDoesNotLogAnError(t *testing.T) {
	h := newHarness(t, harnessOptions{})
	h.db.SetMaxOpenConns(1)
	connection, err := h.db.Conn(h.ctx)
	require.NoError(t, err)
	defer connection.Close()
	core, logs := observer.New(zap.ErrorLevel)
	ctx, cancel := context.WithCancel(logger.ToContext(h.ctx, zap.New(core)))
	defer cancel()
	before := h.db.Stats().WaitCount
	done := make(chan struct{})
	go func() {
		h.mgr.runCommand(ctx, pipelinestore.Command{ExecutionID: 1})
		close(done)
	}()
	h.waitUntil("execution query waits for the connection", func() bool { return h.db.Stats().WaitCount > before })
	cancel()
	waitForScenarioSignal(t, done, "cancelled execution query returns")
	assert.Zero(t, logs.FilterMessage("check_command_failed").Len())
}

func TestHarnessScenario_AnAdmittedCommandDoesNotLaunchAfterServiceEnding(t *testing.T) {
	var calls atomic.Int32
	first := newHarness(
		t,
		harnessOptions{runCommand: func(context.Context, environment.Command, io.Writer, io.Writer) (int, error) {
			calls.Add(1)
			return 0, nil
		}},
	)
	ending := make(chan struct{})
	first.mgr.ending = ending
	progress := committedCommand(t, first)
	first.db.SetMaxOpenConns(1)
	connection, err := first.db.Conn(first.ctx)
	require.NoError(t, err)
	t.Cleanup(func() { _ = connection.Close() })
	before := first.db.Stats().WaitCount
	first.mgr.startCommands(first.ctx, progress)
	first.waitUntil(
		"admitted worker waits in its execution query",
		func() bool { return first.db.Stats().WaitCount > before },
	)
	close(ending)
	require.NoError(t, first.ctx.Err(), "service notice precedes lifetime cancellation")
	require.NoError(t, connection.Close())
	waitCommandWorkers(t, first)
	require.Zero(t, calls.Load())
	require.Equal(t, controllerapi.BlockRunning, first.execution(progress.RunID, "Build").State)
	second := first.restart(nil)
	require.NoError(t, second.mgr.Start(second.ctx))
	second.waitRun(progress.RunID, controllerapi.RunFailed)
	assert.Equal(t, interruptedByRestart, second.execution(progress.RunID, "Build").Reason)
	assert.Zero(t, calls.Load())
}
