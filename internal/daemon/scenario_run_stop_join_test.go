package daemon

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/llmwire"
)

func TestHarnessScenario_ABlocksStopJoinsItsRunnerBeforeTheRunGoesOn(t *testing.T) {
	for _, tc := range []struct {
		name     string
		round    bool
		commands bool
	}{
		{name: "after a loop"},
		{name: "a new round", round: true},
		{name: "after a loop with commands", commands: true},
		{name: "a new round with commands", round: true, commands: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, id, session, hold := heldRunBlock(t, tc.round, tc.commands)
			next := map[bool]string{false: "Z", true: "T"}[tc.round]
			before := h.execution(id, next).ID
			runner, found := h.mgr.runners.load(session)
			require.True(t, found)
			finished := make(chan error, 1)
			go func() { finished <- h.mgr.sendToSession(h.ctx, session, "/stop") }()
			waitForScenarioSignal(t, hold.cancelled, "stopped runner is held in its join")
			assert.Equal(t, before, h.execution(id, next).ID, "next work waits for the stopped runner")
			execution, err := h.mgr.pipelines.SessionExecution(h.ctx, session)
			require.NoError(t, err)
			assert.Equal(t, controllerapi.BlockRunning, execution.State)
			select {
			case <-runner.Done():
				t.Error("the held runner must still be joining")
			default:
			}
			closeOnce(hold.release)
			require.NoError(t, receiveRetirementValue(t, finished))
			waitForScenarioSignal(t, runner.Done(), "the stopped runner ended")
			h.waitUntil("the run goes on after the runner ends", func() bool {
				return h.execution(id, next).ID != before
			})
			execution, err = h.mgr.pipelines.SessionExecution(h.ctx, session)
			require.NoError(t, err)
			assert.Equal(t, controllerapi.BlockStopped, execution.State)
		})
	}
}

func heldRunBlock(t *testing.T, round, commands bool) (*harness, int64, int64, *runnerHold) {
	t.Helper()
	entered, release := make(chan struct{}), make(chan struct{})
	h := newHarness(
		t,
		harnessOptions{runCommand: realProgram, respond: func(_ string, messages []llmwire.Message) *llmwire.Response {
			if hasUserContaining(messages, "HOLD_TARGET") && !hasToolResultFor(messages, "ls") {
				closeOnce(entered)
				<-release
				return callReply("block-bootstrap", "ls", `{"path":"."}`)
			}
			if hasUserContaining(messages, "FAIL_TARGET") {
				return &llmwire.Response{Text: "failed", FinishType: llmwire.FinishUnknown}
			}
			return textReply("ready")
		}},
	)
	t.Cleanup(func() { closeOnce(release) })
	definition := stopJoinDefinition(round)
	if commands {
		definition = commandLoopDefinition(round, false)
	}
	id := h.startRun(definition, nil)
	waitForScenarioSignal(t, entered, "working block")
	session := h.execution(id, "L").SessionID
	hold := h.holdRunner(session)
	closeOnce(release)
	waitForScenarioSignal(t, hold.entered, "block runner is held")
	if round {
		h.waitUntil("M holds the way back", func() bool {
			return h.execution(id, "M").State == controllerapi.BlockFailed
		})
	}
	return h, id, session, hold
}

func stopJoinDefinition(round bool) controllerapi.Pipeline {
	if round {
		return pipelineOf([]controllerapi.Block{
			aiBlock("T", "root"), aiBlock("L", "HOLD_TARGET"),
			aiBlock("M", "FAIL_TARGET"),
		}, after("", "T"), after("T", "L"), after("T", "M"),
			controllerapi.Connection{From: "M", To: "T", On: controllerapi.OnFailure, Limit: 1},
			controllerapi.Connection{From: "L", To: "T", On: controllerapi.OnFailure, Limit: 1})
	}
	return pipelineOf([]controllerapi.Block{
		aiBlock("I", "root"), aiBlock("L", "HOLD_TARGET"),
		aiBlock("Z", "publish"),
	}, after("", "I"), after("I", "L"), after("I", "Z"),
		controllerapi.Connection{From: "L", To: "I", On: controllerapi.OnFailure, Limit: 1})
}
