package daemon

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestHarnessScenario_StopEndsABlockBeforeItsPendingSchedule(t *testing.T) {
	h, id, session := blockWithPendingSchedule(t)
	h.say(session, "/stop")
	h.waitAnswer(session, "scheduled answer")
	assertStoppedBeforeSchedule(t, h, id, session)
}

func TestHarnessScenario_RestartFinishesABlocksAcceptedStopBeforeItsSchedule(t *testing.T) {
	first, id, session := blockWithPendingSchedule(t)
	input, err := first.store.Enqueue(first.ctx, sessionstore.Input{
		SessionID: session, Source: sessionwire.InputSourceUser, Content: "/stop",
	})
	require.NoError(t, err)
	_, err = first.store.BeginLifecycleInput(first.ctx, input.Input.ID, "stop", "Stopping")
	require.NoError(t, err)
	second := first.restart(trivialRespond)
	require.NoError(t, second.mgr.Start(second.ctx))
	second.waitAnswer(session, "done")
	assertStoppedBeforeSchedule(t, second, id, session)
}

func TestHarnessScenario_RestartSettlesAnAlreadyStoppedBlockBeforeItsSchedule(t *testing.T) {
	first, id, session := blockWithPendingSchedule(t)
	input, err := first.store.Enqueue(first.ctx, sessionstore.Input{
		SessionID: session, Source: sessionwire.InputSourceUser, Content: "/stop",
	})
	require.NoError(t, err)
	_, err = first.store.BeginLifecycleInput(first.ctx, input.Input.ID, "stop", "Stopping")
	require.NoError(t, err)
	second := first.restart(trivialRespond)
	_, err = second.db.ExecContext(second.ctx, `UPDATE sessions SET status = 'stopped' WHERE id = ?`, session)
	require.NoError(t, err)
	owed, err := second.store.SelectInterruptedExplicitStops(second.ctx)
	require.NoError(t, err)
	require.Len(t, owed, 1)
	require.Equal(t, session, owed[0].SessionID)
	require.Equal(t, controllerapi.BlockRunning, second.execution(id, "Ask").State)
	require.NoError(t, second.mgr.Start(second.ctx))
	second.waitAnswer(session, "done")
	assertStoppedBeforeSchedule(t, second, id, session)
}

func assertStoppedBeforeSchedule(t *testing.T, h *harness, id, session int64) {
	t.Helper()
	unlock, err := h.mgr.lockSessionTree(h.ctx, session)
	require.NoError(t, err)
	defer unlock()

	assert.Equal(t, controllerapi.RunStopped, h.runDetails(id).Run.State)
	assert.Equal(t, controllerapi.BlockStopped, h.execution(id, "Ask").State)
	assert.Zero(t, h.execution(id, "Next").SessionID)
}

func blockWithPendingSchedule(t *testing.T) (*harness, int64, int64) {
	t.Helper()
	blocked, entered := blockedRespond(t)
	h := newHarness(t, harnessOptions{respond: func(system string, messages []llmwire.Message) *llmwire.Response {
		if hasToolResultFor(messages, "schedule") {
			return textReply("scheduled answer")
		}
		return blocked(system, messages)
	}})
	id := h.startRun(askThen(controllerapi.OnAlways), nil)
	waitForScenarioSignal(t, entered, "working block")
	session := h.execution(id, "Ask").SessionID
	_, err := h.store.Enqueue(h.ctx, sessionstore.Input{
		SessionID: session, Source: sessionwire.InputSourceSchedule, Content: "scheduled question",
		DeliveryKey: "block-schedule",
	})
	require.NoError(t, err)

	return h, id, session
}
