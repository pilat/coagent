package daemon

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/logger"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestHarnessScenario_ABlocksFailedEndStillStopsItsSession(t *testing.T) {
	for _, command := range []string{"/stop", "/kill", "StopRun"} {
		t.Run(command, func(t *testing.T) {
			h, id, session := blockWaitingToStop(t)
			refuseNextRoot(t, h)
			err := h.mgr.sendToSession(h.ctx, session, "/stop")
			require.ErrorContains(t, err, "next root refused")
			assertStoppedWithUnendedBlock(t, h, id, session)
			allowNextRoot(t, h)
			if command == "StopRun" {
				require.NoError(t, h.mgr.StopRun(h.ctx, id, ""))
				assert.Zero(t, h.execution(id, "Z").SessionID)
			} else {
				require.NoError(t, h.mgr.sendToSession(h.ctx, session, command))
				h.waitBlock(id, "Z", controllerapi.BlockDone)
				assert.Equal(t, 1, h.execution(id, "Z").Attempt)
			}
			assert.Equal(t, controllerapi.BlockStopped, h.execution(id, "L").State)
		})
	}
}

func TestHarnessScenario_ABlocksFailedEndAtBootDoesNotAbortStartup(t *testing.T) {
	for _, status := range []sessionwire.SessionStatus{sessionwire.SessionStatusStopping, sessionwire.SessionStatusStopped} {
		t.Run(string(status), func(t *testing.T) {
			first, id, session := blockWaitingToStop(t)
			input, err := first.store.Enqueue(first.ctx, sessionstore.Input{
				SessionID: session, Source: sessionwire.InputSourceUser, Content: "/stop",
			})
			require.NoError(t, err)
			_, err = first.store.BeginLifecycleInput(first.ctx, input.Input.ID, "stop", "Stopping")
			require.NoError(t, err)
			second := first.restart(trivialRespond)
			require.NoError(t, second.store.UpdateSessionStatus(second.ctx, session, status))
			refuseNextRoot(t, second)
			core, logs := observer.New(zap.InfoLevel)
			ctx := logger.ToContext(second.ctx, zap.New(core))
			require.NoError(t, second.mgr.Start(ctx), "a block-end error must not abort startup")
			second.mgr.resumeAfterRestart(ctx, nil)
			assert.Positive(t, logs.FilterMessage("end_block_failed").Len())
			assertStoppedWithUnendedBlock(t, second, id, session)
			allowNextRoot(t, second)
			second.say(session, "/stop")
			second.waitBlock(id, "Z", controllerapi.BlockDone)
			assert.Equal(t, 1, second.execution(id, "Z").Attempt)
		})
	}
}

func blockWaitingToStop(t *testing.T) (*harness, int64, int64) {
	t.Helper()
	blocked, entered := blockedRespond(t)
	h := newHarness(t, harnessOptions{respond: func(system string, messages []llmwire.Message) *llmwire.Response {
		if hasUserContaining(messages, "HOLD_TARGET") {
			return blocked(system, messages)
		}
		return textReply("ready")
	}})
	id := h.startRun(stopJoinDefinition(false), nil)
	waitForScenarioSignal(t, entered, "working block")
	session := h.execution(id, "L").SessionID
	_, err := h.store.Enqueue(h.ctx, sessionstore.Input{
		SessionID: session, Source: sessionwire.InputSourceSchedule, Content: "scheduled work",
		DeliveryKey: "later-schedule",
	})
	require.NoError(t, err)
	return h, id, session
}

func assertStoppedWithUnendedBlock(t *testing.T, h *harness, id, session int64) {
	t.Helper()
	assert.False(t, h.mgr.HasActiveLoop(session), "cleanup must join the runner despite a ledger error")
	assert.Equal(t, sessionwire.SessionStatusStopped, h.session(session).Status)
	assert.Equal(t, controllerapi.BlockRunning, h.execution(id, "L").State)
	assert.Zero(t, h.execution(id, "Z").SessionID)
	rows, err := h.store.ListPending(h.ctx, session)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	assert.Equal(t, sessionwire.InputSourceSchedule, rows[0].Source)
}

func refuseNextRoot(t *testing.T, h *harness) {
	t.Helper()
	_, err := h.db.ExecContext(h.ctx, `CREATE TRIGGER refuse_next_root BEFORE INSERT ON sessions
		BEGIN SELECT RAISE(ABORT, 'next root refused'); END`)
	require.NoError(t, err)
}

func allowNextRoot(t *testing.T, h *harness) {
	t.Helper()
	_, err := h.db.ExecContext(h.ctx, `DROP TRIGGER refuse_next_root`)
	require.NoError(t, err)
}
