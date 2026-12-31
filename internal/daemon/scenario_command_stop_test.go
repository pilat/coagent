package daemon

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/pipelinestore"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestHarnessScenario_StopRunStopsSessionsBeforeJoiningCommands(t *testing.T) {
	respond, entered := blockedRespond(t)
	probe := newCommandJoinProbe(t)
	h := newHarness(t, harnessOptions{respond: respond, runCommand: probe.run})
	t.Cleanup(func() { closeOnce(probe.release) })
	id := h.startRun(sideBySidePipeline(), nil)
	waitForScenarioSignal(t, entered, "AI block at work")
	waitForScenarioSignal(t, probe.started, "command at work")
	ctx, cancel := context.WithCancel(h.ctx)
	defer cancel()
	stopped := make(chan error, 1)
	go func() { stopped <- h.mgr.StopRun(ctx, id, "") }()
	waitForScenarioSignal(t, probe.ending, "command cleanup")
	session := h.execution(id, "Ask").SessionID
	h.waitUntil("AI stopped while command cleanup waits", func() bool {
		return h.session(session).Status == sessionwire.SessionStatusStopped && !h.mgr.HasActiveLoop(session)
	})
	cancel()
	require.ErrorContains(t, receiveRetirementValue(t, stopped), "programs of run")
	assert.Equal(t, controllerapi.RunStopped, h.runDetails(id).Run.State)
	assert.Zero(t, h.execution(id, "Join").ID)
	closeOnce(probe.release)
	waitForScenarioSignal(t, probe.gone, "command cleanup completed")
	require.NoError(t, h.mgr.StopRun(h.ctx, id, ""))
}

func TestHarnessScenario_RunAgainWaitsForCancelledCommands(t *testing.T) {
	probe := newCommandJoinProbe(t)
	h := newHarness(t, harnessOptions{runCommand: probe.run})
	t.Cleanup(func() { closeOnce(probe.release) })
	id := h.startRun(commandOnlyDefinition(), nil)
	waitForScenarioSignal(t, probe.started, "running command")
	before := h.execution(id, "Build")
	ctx, cancel := context.WithCancel(h.ctx)
	defer cancel()
	stopped := make(chan error, 1)
	go func() { stopped <- h.mgr.StopRun(ctx, id, "") }()
	waitForScenarioSignal(t, probe.ending, "cancelled program still ending")
	cancel()
	require.ErrorContains(t, receiveRetirementValue(t, stopped), "still being ended")
	err := h.mgr.RunAgain(ctx, id, "Build")
	require.ErrorIs(t, err, context.Canceled)
	require.ErrorContains(t, err, "still being ended")
	assert.Equal(t, before.ID, h.execution(id, "Build").ID, "no new execution commits before cleanup")
	assert.Equal(t, int32(1), probe.calls.Load())
	closeOnce(probe.release)
	waitForScenarioSignal(t, probe.gone, "old command is gone")
	require.NoError(t, h.mgr.RunAgain(h.ctx, id, "Build"))
	h.waitRun(id, controllerapi.RunSucceeded)
	assert.Equal(t, 2, h.execution(id, "Build").Attempt)
}

func TestHarnessScenario_StopRunCancelsOnlyTheLedgersExecutions(t *testing.T) {
	probe := newCommandJoinProbe(t)
	h := newHarness(t, harnessOptions{runCommand: probe.run})
	t.Cleanup(func() { closeOnce(probe.release) })
	id := h.startRun(commandOnlyDefinition(), nil)
	waitForScenarioSignal(t, probe.started, "command belonging to the ledger")
	ctx, finish := h.mgr.registerCommand(h.ctx, pipelinestore.Command{ExecutionID: -1, RunID: id})
	defer finish()
	closeOnce(probe.release)
	require.NoError(t, h.mgr.StopRun(h.ctx, id, ""))
	assert.NoError(t, ctx.Err(), "a registry entry absent from the stopped list is not cancelled")
	assert.Equal(t, controllerapi.RunStopped, h.runDetails(id).Run.State)
}

func TestHarnessScenario_AStoppedSessionWaitsForCommandsInBothLoopShapes(t *testing.T) {
	for _, round := range []bool{false, true} {
		t.Run(map[bool]string{false: "after a loop", true: "a new round"}[round], func(t *testing.T) {
			f := newCommandLoop(t, round)
			session := f.h.execution(f.id, f.origin).SessionID
			require.NoError(t, f.h.mgr.sendToSession(f.h.ctx, session, "/stop"))
			assert.Equal(t, f.before, f.h.execution(f.id, f.next).ID)
			closeOnce(f.probe.finish)
			waitForScenarioSignal(t, f.probe.ending, "command joins work after its own exit")
			assert.Equal(t, f.before, f.h.execution(f.id, f.next).ID)
			assert.Equal(t, controllerapi.BlockRunning, f.h.execution(f.id, "L").State)
			closeOnce(f.probe.release)
			waitForScenarioSignal(t, f.probe.gone, "command work is gone")
			f.h.waitUntil("next work starts after the command join", func() bool {
				return f.h.execution(f.id, f.next).ID != f.before
			})
		})
	}
}

func TestHarnessScenario_StopRunJoinsCommandsInBothLoopShapes(t *testing.T) {
	for _, round := range []bool{false, true} {
		t.Run(map[bool]string{false: "after a loop", true: "a new round"}[round], func(t *testing.T) {
			f := newCommandLoop(t, round)
			stopped := make(chan error, 1)
			go func() { stopped <- f.h.mgr.StopRun(f.h.ctx, f.id, "") }()
			waitForScenarioSignal(t, f.probe.ending, "stop joins the command")
			assert.Equal(t, f.before, f.h.execution(f.id, f.next).ID)
			assert.Equal(t, controllerapi.RunStopped, f.h.runDetails(f.id).Run.State)
			closeOnce(f.probe.release)
			require.NoError(t, receiveRetirementValue(t, stopped))
			waitForScenarioSignal(t, f.probe.gone, "stopped command is gone")
			assert.Equal(t, f.before, f.h.execution(f.id, f.next).ID)
		})
	}
}

func TestHarnessScenario_StopRunJoinsTheAIBlockBeforeCommandsInBothLoopShapes(t *testing.T) {
	for _, round := range []bool{false, true} {
		t.Run(map[bool]string{false: "after a loop", true: "a new round"}[round], func(t *testing.T) {
			h, id, session, hold := heldRunBlock(t, round, true)
			next := map[bool]string{false: "Z", true: "T"}[round]
			before := h.execution(id, next).ID
			stopped := make(chan error, 1)
			go func() { stopped <- h.mgr.StopRun(h.ctx, id, "") }()
			waitForScenarioSignal(t, hold.cancelled, "stop joins the AI runner")
			assert.Equal(t, before, h.execution(id, next).ID)
			assert.Equal(t, controllerapi.RunStopped, h.runDetails(id).Run.State)
			assert.True(t, h.mgr.HasActiveLoop(session))
			closeOnce(hold.release)
			require.NoError(t, receiveRetirementValue(t, stopped))
			assert.False(t, h.mgr.HasActiveLoop(session))
			assert.Equal(t, controllerapi.BlockStopped, h.execution(id, "L").State)
			assert.Equal(t, before, h.execution(id, next).ID)
		})
	}
}
