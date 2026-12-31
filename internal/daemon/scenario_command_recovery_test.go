package daemon

import (
	"context"
	"io"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/environment"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestHarnessScenario_CommandRegistrationPrecedesTheWorker(t *testing.T) {
	probe := newCommandJoinProbe(t)
	h := newHarness(t, harnessOptions{runCommand: probe.run})
	t.Cleanup(func() { closeOnce(probe.release) })
	progress := committedCommand(t, h)
	h.mgr.life.mu.Lock()
	unlock := sync.OnceFunc(h.mgr.life.mu.Unlock)
	t.Cleanup(unlock)
	started := make(chan struct{})
	go func() {
		h.mgr.startCommands(h.ctx, progress)
		close(started)
	}()
	h.waitUntil("command is registered before worker admission", func() bool {
		_, registered := h.mgr.commands.Load(progress.Commands[0].ExecutionID)
		return registered
	})
	unlock()
	waitForScenarioSignal(t, started, "command start registered")
	waitForScenarioSignal(t, probe.started, "registered worker starts")
	closeOnce(probe.release)
	require.NoError(t, h.mgr.StopRun(h.ctx, progress.RunID, ""))
}

func TestHarnessScenario_CallerCancellationLeavesTheCommandRunning(t *testing.T) {
	probe := newCommandJoinProbe(t)
	contexts := make(chan context.Context, 1)
	h := newHarness(
		t,
		harnessOptions{
			runCommand: func(ctx context.Context, command environment.Command, out, errOut io.Writer) (int, error) {
				contexts <- ctx
				return probe.run(ctx, command, out, errOut)
			},
		},
	)
	t.Cleanup(func() { closeOnce(probe.release) })
	progress := committedCommand(t, h)
	ctx, cancel := context.WithCancel(h.ctx)
	defer cancel()
	h.mgr.startCommands(ctx, progress)
	waitForScenarioSignal(t, probe.started, "command started in daemon lifetime")
	commandContext := receiveRetirementValue(t, contexts)
	cancel()
	require.NoError(t, commandContext.Err(), "ending the request leaves its program running")
	closeOnce(probe.release)
	require.NoError(t, h.mgr.StopRun(h.ctx, progress.RunID, ""))
}

func TestHarnessScenario_AStopBetweenCommitAndCommandRegistrationStartsNothing(t *testing.T) {
	probe := newCommandJoinProbe(t)
	h := newHarness(t, harnessOptions{runCommand: probe.run})
	t.Cleanup(func() { closeOnce(probe.release) })
	progress := committedCommand(t, h)
	require.NoError(t, h.mgr.StopRun(h.ctx, progress.RunID, ""))
	h.mgr.startCommands(h.ctx, progress)
	h.waitUntil("late registration observes the stored stop", func() bool {
		_, registered := h.mgr.commands.Load(progress.Commands[0].ExecutionID)
		return !registered
	})
	assert.Zero(t, probe.calls.Load())
	assert.Equal(t, controllerapi.RunStopped, h.runDetails(progress.RunID).Run.State)
	assert.Equal(t, 1, h.execution(progress.RunID, "Build").Attempt)
}

func TestHarnessScenario_BootKeepsACommandStartedByStopConvergence(t *testing.T) {
	first, id, session, probe := commandWaitingForBootStop(t)
	input, err := first.store.Enqueue(first.ctx, sessionstore.Input{
		SessionID: session, Source: sessionwire.InputSourceUser, Content: "/stop",
	})
	require.NoError(t, err)
	_, err = first.store.BeginLifecycleInput(first.ctx, input.Input.ID, "stop", "Stopping")
	require.NoError(t, err)
	second := first.restart(trivialRespond)
	t.Cleanup(func() { closeOnce(probe.release) })
	require.NoError(t, second.store.UpdateSessionStatus(second.ctx, session, sessionwire.SessionStatusStopped))
	require.NoError(t, second.mgr.Start(second.ctx))
	current := second.execution(id, "T")
	require.Equal(t, 2, current.Attempt)
	require.Equal(t, controllerapi.BlockRunning, current.State)
	assert.Empty(t, current.Reason)
	waitForScenarioSignal(t, probe.started, "new command started by stop convergence")
	closeOnce(probe.finish)
	closeOnce(probe.release)
	second.waitRun(id, controllerapi.RunSucceeded)
	assert.Equal(t, current.ID, second.execution(id, "T").ID)
}

func commandWaitingForBootStop(t *testing.T) (*harness, int64, int64, *commandJoinProbe) {
	t.Helper()
	blocked, entered := blockedRespond(t)
	probe := newCommandJoinProbe(t)
	var calls atomic.Int32
	h := newHarness(
		t,
		harnessOptions{
			runCommand: func(ctx context.Context, command environment.Command, out, errOut io.Writer) (int, error) {
				if calls.Add(1) == 1 {
					return 0, nil
				}

				return probe.run(ctx, command, out, errOut)
			},
			respond: func(system string, messages []llmwire.Message) *llmwire.Response {
				if hasUserContaining(messages, "HOLD_TARGET") {
					return blocked(system, messages)
				}
				if hasUserContaining(messages, "FAIL_TARGET") {
					return &llmwire.Response{Text: "failed", FinishType: llmwire.FinishUnknown}
				}

				return textReply("ready")
			},
		},
	)
	t.Cleanup(func() { closeOnce(probe.release) })
	definition := stopJoinDefinition(true)
	definition.Blocks[0] = bashBlock("T", "root command")
	id := h.startRun(definition, nil)
	waitForScenarioSignal(t, entered, "session waiting to stop")
	h.waitBlock(id, "M", controllerapi.BlockFailed)

	return h, id, h.execution(id, "L").SessionID, probe
}

func TestHarnessScenario_ShutdownLeavesACommandForRestartAfterItsWorkEnds(t *testing.T) {
	probe := newCommandJoinProbe(t)
	first := newHarness(t, harnessOptions{runCommand: probe.run})
	t.Cleanup(func() { closeOnce(probe.release) })
	id := first.startRun(commandOnlyDefinition(), nil)
	waitForScenarioSignal(t, probe.started, "command at shutdown")
	closeOnce(probe.release)
	first.shutdown()
	waitForScenarioSignal(t, probe.gone, "shutdown ended the physical work")
	assert.Equal(t, controllerapi.BlockRunning, first.execution(id, "Build").State)
	second := first.restart(nil)
	require.NoError(t, second.mgr.Start(second.ctx))
	second.waitRun(id, controllerapi.RunFailed)
	assert.Equal(t, interruptedByRestart, second.execution(id, "Build").Reason)
	assert.Equal(t, int32(1), probe.calls.Load())
}

func TestHarnessScenario_ShutdownKeepsACommandsObservedNaturalEnd(t *testing.T) {
	probe := newCommandJoinProbe(t)
	probe.naturalOnCancel = true
	first := newHarness(t, harnessOptions{runCommand: probe.run})
	t.Cleanup(func() { closeOnce(probe.release) })
	id := first.startRun(commandOnlyDefinition(), nil)
	waitForScenarioSignal(t, probe.started, "command completing during shutdown")
	closeOnce(probe.release)
	first.shutdown()
	waitForScenarioSignal(t, probe.gone, "natural completion joined")
	assert.Equal(t, controllerapi.RunSucceeded, first.runDetails(id).Run.State)
	completed := first.execution(id, "Build")
	require.NotNil(t, completed.ExitStatus)
	assert.Zero(t, *completed.ExitStatus)
	second := first.restart(nil)
	require.NoError(t, second.mgr.Start(second.ctx))
	assert.Equal(t, completed, second.execution(id, "Build"))
	assert.Equal(t, int32(1), probe.calls.Load())
}
