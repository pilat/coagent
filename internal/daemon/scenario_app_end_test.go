package daemon

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/budget"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionwire"
)

var errCommandInterrupted = errors.New("interrupted after persisting command")

type interruptedCommandStore struct {
	Store
	inputID int64
}

func TestAppEndsOnlyWhatItStarted(t *testing.T) {
	release, entered := make(chan struct{}), make(chan struct{})
	h := newAppHarness(t, func(_ string, messages []llmwire.Message) *llmwire.Response {
		if hasUserContaining(messages, "queued work") {
			closeOnce(entered)
			<-release
		}
		return textReply("done")
	})
	t.Cleanup(func() { closeOnce(release) })
	other, err := h.mgr.SpawnForApp(h.ctx, "another", h.workDir(), "")
	require.NoError(t, err)
	human := h.createRoot(nil)
	child := h.createUnlinkedChild(human)
	for _, tc := range []struct {
		target int64
		want   string
	}{
		{other, appOwnershipRefusal(other)},
		{human, appOwnershipRefusal(human)},
		{child, fmt.Sprintf("session #%d is a subagent, not a root session", child)},
	} {
		before := endRowCounts(t, h, tc.target)
		_, err = h.mgr.StopForApp(h.ctx, "bot", tc.target)
		require.EqualError(t, err, tc.want)
		_, err = h.mgr.KillForApp(h.ctx, "bot", tc.target)
		require.EqualError(t, err, tc.want)
		assert.Equal(t, before, endRowCounts(t, h, tc.target))
	}
	for _, replacement := range []bool{false, true} {
		t.Run(fmt.Sprintf("replacement=%t", replacement), func(t *testing.T) {
			id, err := h.mgr.SpawnForApp(h.ctx, "bot", h.workDir(), "")
			require.NoError(t, err)
			target := id
			if replacement {
				target = clearScenarioRoot(t, h, id)
			}
			_, err = h.mgr.SendForApp(h.ctx, "bot", id, "queued work", "", nil)
			require.NoError(t, err)
			if replacement {
				h.startInboxWake()
				waitForScenarioSignal(t, entered, "replacement model call")
				require.True(t, h.mgr.HasActiveLoop(target))
			}
			resolved, err := h.mgr.StopForApp(h.ctx, "bot", id)
			require.NoError(t, err)
			assert.Equal(t, target, resolved)
			assert.Equal(t, sessionwire.SessionStatusStopped, h.session(target).Status)
			assert.Equal(t, 1, h.countOutbox(target, func(content string) bool {
				return content == "⏳ Stopping… — asked by app bot"
			}))
			assertAppTurnOver(t, h, id, target, true)
			resolved, err = h.mgr.KillForApp(h.ctx, "bot", id)
			require.NoError(t, err)
			assert.Equal(t, target, resolved)
			assert.NotNil(t, h.session(target).KilledAt)
			assert.Equal(t, 1, h.countOutbox(target, func(content string) bool {
				return content == "Stopping session... — asked by app bot"
			}))
			assertAppTurnOver(t, h, id, target, true)
			_, err = h.mgr.StopForApp(h.ctx, "bot", id)
			require.EqualError(t, err, fmt.Sprintf("session #%d is killed", target))
		})
	}
}

func TestAppEndCommandSurvivesRestart(t *testing.T) {
	for _, tc := range []struct {
		name, acknowledgement, terminal string
		end                             func(*Service, context.Context, string, int64) (int64, error)
		status                          sessionwire.SessionStatus
	}{
		{
			"stop", "⏳ Stopping… — asked by app bot", sessionstore.StopTerminalContent + "\nCancelled background processes: 0",
			(*Service).StopForApp, sessionwire.SessionStatusStopped,
		},
		{
			"kill", "Stopping session... — asked by app bot", "Session killed. Cancelled background processes: 0",
			(*Service).KillForApp, sessionwire.SessionStatusKilled,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newAppHarness(t)
			target, err := h.mgr.SpawnForApp(h.ctx, "bot", h.workDir(), "")
			require.NoError(t, err)
			_, err = h.mgr.SendForApp(h.ctx, "bot", target, "queued work", "", nil)
			require.NoError(t, err)
			interrupted := &interruptedCommandStore{Store: h.mgr.store}
			h.mgr.store = interrupted
			_, err = tc.end(h.mgr, h.ctx, "bot", target)
			require.ErrorIs(t, err, errCommandInterrupted)
			require.Equal(t, sessionwire.InputStatePending, stopRecoveryInputState(h, interrupted.inputID))
			assert.Zero(t, h.countOutbox(target, func(text string) bool { return text == tc.acknowledgement }))

			h = h.restart(trivialRespond)
			require.NoError(t, h.mgr.Start(h.ctx))
			h.waitUntil("recovered app command complete", func() bool {
				return h.session(target).Status == tc.status && h.countOutbox(target, func(text string) bool {
					return text == tc.terminal
				}) == 1
			})
			assert.Equal(t, sessionwire.InputStateHandled, stopRecoveryInputState(h, interrupted.inputID))
			assert.Equal(t, 1, h.countOutbox(target, func(text string) bool { return text == tc.acknowledgement }))
			assert.False(t, hasUserContaining(h.messages(target), "queued work"))
			assertAppTurnOver(t, h, target, target, true)
		})
	}
}

func TestAppStopRefusesAnArmedBudget(t *testing.T) {
	h := newAppHarness(t)
	target, err := h.mgr.SpawnForApp(h.ctx, "bot", h.workDir(), "")
	require.NoError(t, err)
	_, err = h.mgr.SendForApp(h.ctx, "bot", target, "queued work", "", nil)
	require.NoError(t, err)
	limit := 1.0
	_, err = h.store.Arm(
		h.ctx,
		budget.Mutation{RootSessionID: target, InputID: 1, CostLimitUSD: &limit, Receipt: "armed"},
	)
	require.NoError(t, err)
	before := endRowCounts(t, h, target)
	_, err = h.mgr.StopForApp(h.ctx, "bot", target)
	require.EqualError(t, err, fmt.Sprintf(
		"session #%d runs under a budget the human set; leave it to the human, or end it for good with KillSession",
		target,
	))
	assert.Equal(t, before, endRowCounts(t, h, target))
	record, err := h.store.Get(h.ctx, target)
	require.NoError(t, err)
	assert.Equal(t, budget.Armed, record.State)
	assertAppTurnOver(t, h, target, target, false)

	resolved, err := h.mgr.KillForApp(h.ctx, "bot", target)
	require.NoError(t, err)
	assert.Equal(t, target, resolved)
	assert.NotNil(t, h.session(target).KilledAt)
	require.DirExists(t, h.workDir())
}

func TestAppStopWithNothingToStop(t *testing.T) {
	h := newAppHarness(t)
	target, err := h.mgr.SpawnForApp(h.ctx, "bot", h.workDir(), "")
	require.NoError(t, err)
	_, err = h.mgr.SendForApp(h.ctx, "bot", target, "finish", "", nil)
	require.NoError(t, err)
	h.startInboxWake()
	waitSettledAnswer(t, h, target, "done")
	for _, state := range []string{"idle", "stopped", "parked"} {
		t.Run(state, func(t *testing.T) {
			switch state {
			case "stopped":
				h.say(target, "/stop")
			case "parked":
				fireScenarioBudget(t, h, target)
			}
			before := endRowCounts(t, h, target)
			record := h.session(target)
			resolved, err := h.mgr.StopForApp(h.ctx, "bot", target)
			require.NoError(t, err)
			assert.Equal(t, target, resolved)
			assert.Equal(t, record, h.session(target))
			assert.Equal(t, before, endRowCounts(t, h, target))
			assertAppTurnOver(t, h, target, target, true)
			if state == "parked" {
				budgetRecord, err := h.store.Get(h.ctx, target)
				require.NoError(t, err)
				assert.Equal(t, budget.Fired, budgetRecord.State)
				resolved, err := h.mgr.KillForApp(h.ctx, "bot", target)
				require.NoError(t, err)
				assert.Equal(t, target, resolved)
				assert.NotNil(t, h.session(target).KilledAt)
				budgetRecord, err = h.store.Get(h.ctx, target)
				require.NoError(t, err)
				assert.Equal(t, budget.Fired, budgetRecord.State)
				require.DirExists(t, h.workDir())
			}
		})
	}
}

func TestAppStopCancelsQueuedInput(t *testing.T) {
	h := newAppHarness(t)
	target, err := h.mgr.SpawnForApp(h.ctx, "bot", h.workDir(), "")
	require.NoError(t, err)
	_, err = h.mgr.SendForApp(h.ctx, "bot", target, "queued work", "", nil)
	require.NoError(t, err)
	pending, err := h.store.ListPending(h.ctx, target)
	require.NoError(t, err)
	require.Len(t, pending, 1)
	require.Equal(t, sessionwire.InputSourceAgent, pending[0].Source)
	require.False(t, h.mgr.HasActiveLoop(target))
	resolved, err := h.mgr.StopForApp(h.ctx, "bot", target)
	require.NoError(t, err)
	assert.Equal(t, target, resolved)
	assert.Equal(t, sessionwire.InputStateCancelled, stopRecoveryInputState(h, pending[0].ID))
	assert.Equal(t, sessionwire.SessionStatusStopped, h.session(target).Status)
	assert.False(t, h.mgr.HasActiveLoop(target))
	assert.Empty(t, h.messages(target))
	assertAppTurnOver(t, h, target, target, true)
}

func appOwnershipRefusal(target int64) string {
	return fmt.Sprintf(
		"session #%d was not started by this app; you can stop or kill only sessions you started",
		target,
	)
}

func (s *interruptedCommandStore) Enqueue(
	ctx context.Context,
	input sessionstore.Input,
) (*sessionstore.Enqueued, error) {
	queued, err := s.Store.Enqueue(ctx, input)
	if err != nil {
		return nil, err
	}
	s.inputID = queued.Input.ID

	// Leave the committed command pending at the restart boundary.
	return nil, errCommandInterrupted
}
