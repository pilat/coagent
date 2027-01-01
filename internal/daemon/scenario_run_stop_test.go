package daemon

import (
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/budget"
	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/pipelinestore"
	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestHarnessScenario_StopRunEndsEverySessionOfTheRun(t *testing.T) {
	respond, entered := blockedRespond(t)
	h := newHarness(t, harnessOptions{respond: respond})
	id := h.startRun(pipelineOf(
		[]controllerapi.Block{aiBlock("Left", "left"), aiBlock("Right", "right"), aiBlock("Join", "join")},
		after("", "Left"), after("", "Right"), after("Left", "Join"), after("Right", "Join"),
	), nil)
	waitForScenarioSignal(t, entered, "model call")

	require.NoError(t, h.mgr.StopRun(h.ctx, id, ""))
	details := h.runDetails(id)
	assert.Equal(t, controllerapi.RunStopped, details.Run.State)
	assert.Len(t, details.Executions, 2, "nothing more started")
	for _, execution := range details.Executions {
		h.waitWalk("session is stopped", func() bool {
			return h.session(execution.SessionID).Status == sessionwire.SessionStatusStopped &&
				!h.mgr.HasActiveLoop(execution.SessionID)
		})
	}
	require.NoError(t, h.mgr.StopRun(h.ctx, id, ""), "an interrupted stop can be repeated")
}

func TestHarnessScenario_StopRunLeavesTheOperatorsLaterTurnAlone(t *testing.T) {
	entered, talking, release := make(chan struct{}), make(chan struct{}), make(chan struct{})
	t.Cleanup(func() { close(release) })
	var first, second sync.Once
	h := newHarness(t, harnessOptions{respond: func(_ string, messages []llmwire.Message) *llmwire.Response {
		if hasUserContaining(messages, "a question of mine") {
			second.Do(func() { close(talking) })
		} else {
			first.Do(func() { close(entered) })
		}
		<-release
		return textReply("late")
	}})
	id := h.startRun(onlyAsk("ask"), nil)
	waitForScenarioSignal(t, entered, "model call")
	require.NoError(t, h.mgr.StopRun(h.ctx, id, ""))
	session := h.execution(id, "Ask").SessionID
	h.waitWalk(
		"session is stopped",
		func() bool { return h.session(session).Status == sessionwire.SessionStatusStopped },
	)

	h.say(session, "a question of mine")
	waitForScenarioSignal(t, talking, "the operator's own turn")
	require.NoError(t, h.mgr.StopRun(h.ctx, id, "some-app"))
	assert.Equal(t, sessionwire.SessionStatusActive, h.session(session).Status)
}

func TestHarnessScenario_StopRunNamesWhoAsked(t *testing.T) {
	for _, caller := range []string{"operator", "app", "chat"} {
		t.Run(caller, func(t *testing.T) {
			respond, entered := blockedRespond(t)
			h := newHarness(t, harnessOptions{respond: respond})
			id := h.startRun(onlyAsk("ask"), nil)
			waitForScenarioSignal(t, entered, "model call")
			session := h.execution(id, "Ask").SessionID
			want := "⏳ Stopping…"
			switch caller {
			case "chat":
				chat := h.openProjectChat()
				_, err := h.projectChat().StopRun(h.ctx, chat, id)
				require.NoError(t, err)
				want += fmt.Sprintf(" — asked by #%d %s", chat, projectChatName)
			case "app":
				require.NoError(t, h.mgr.StopRun(h.ctx, id, "bot"))
				want += " — asked by app bot"
			default:
				require.NoError(t, h.mgr.StopRun(h.ctx, id, ""))
			}
			assert.Equal(t, 1, h.countOutbox(session, func(content string) bool { return content == want }), want)
		})
	}
}

func TestHarnessScenario_StoppingOrKillingABlocksSessionStopsItsBlock(t *testing.T) {
	for _, command := range []string{"/stop", "/kill"} {
		t.Run(command, func(t *testing.T) {
			respond, entered := blockedRespond(t)
			h := newHarness(t, harnessOptions{respond: respond})
			id := h.startRun(askThen(controllerapi.OnAlways), nil)
			waitForScenarioSignal(t, entered, "model call")

			h.say(h.execution(id, "Ask").SessionID, command)
			h.waitRun(id, controllerapi.RunStopped)
			assert.Equal(t, controllerapi.BlockStopped, h.execution(id, "Ask").State)
			assert.Equal(t, controllerapi.BlockSkipped, h.execution(id, "Next").State)
		})
	}
}

func TestHarnessScenario_ClearIsRefusedInABlocksSession(t *testing.T) {
	h := newHarness(t, harnessOptions{respond: trivialRespond})
	id := h.startRun(onlyAsk("ask"), nil)
	h.waitRun(id, controllerapi.RunSucceeded)
	session := h.execution(id, "Ask").SessionID

	err := h.mgr.sendToSession(h.ctx, session, " /clear ")
	require.EqualError(t, err, fmt.Sprintf("this session is a block of run #%d; run the block again instead", id))
	pending, err := h.store.ListPending(h.ctx, session)
	require.NoError(t, err)
	assert.Empty(t, pending, "the refusal leaves nothing behind")

	h.reply(session, "one more question", "done")
	assert.Equal(t, 1, h.execution(id, "Ask").Attempt)
	assert.Equal(t, controllerapi.RunSucceeded, h.runDetails(id).Run.State, "talking on does not move the run")
}

func TestHarnessScenario_AParkedBlockGoesOnOrIsStopped(t *testing.T) {
	for _, tc := range []struct {
		name, input string
		state       controllerapi.RunState
	}{
		{name: "the operator writes", input: "go on", state: controllerapi.RunSucceeded},
		{name: "the operator stops it", input: "/stop", state: controllerapi.RunStopped},
	} {
		t.Run(tc.name, func(t *testing.T) {
			entered, release := make(chan struct{}), make(chan struct{})
			var once sync.Once
			h := newHarness(t, harnessOptions{respond: func(_ string, messages []llmwire.Message) *llmwire.Response {
				if hasUserContaining(messages, "go on") {
					return textReply("finished after the park")
				}
				once.Do(func() { close(entered) })
				<-release
				return textReply("not published")
			}})
			id := h.startRun(onlyAsk("ask"), nil)
			waitForScenarioSignal(t, entered, "model call")
			session := h.execution(id, "Ask").SessionID
			park(t, h, session, release)
			assert.Equal(t, controllerapi.BlockRunning, h.execution(id, "Ask").State, "a park is no end")

			h.say(session, tc.input)
			h.waitRun(id, tc.state)
		})
	}
}

func TestBlockEnd_LeavesBoundingToTheLedger(t *testing.T) {
	respond, entered := blockedRespond(t)
	h := newHarness(t, harnessOptions{respond: respond})
	id := h.startRun(onlyAsk("ask"), nil)
	waitForScenarioSignal(t, entered, "model call")
	session := h.execution(id, "Ask").SessionID
	_, err := h.store.EnqueueOutput(h.ctx, sessionstore.OutputDraft{
		SessionID: session, Type: sessionwire.OutputMessage, Content: strings.Repeat("e", 200*1024) + " the cause",
	})
	require.NoError(t, err)
	require.NoError(t, h.store.UpdateSessionStatus(h.ctx, session, sessionwire.SessionStatusError))

	end, ended, err := h.mgr.blockEnd(h.ctx, session)
	require.NoError(t, err)
	assert.True(t, ended)
	assert.Equal(t, controllerapi.BlockFailed, end.State)
	assert.Greater(t, len(end.Reason), pipelinestore.HandedOnBytes)
	assert.True(t, strings.HasSuffix(end.Reason, "the cause"))
	assert.False(t, end.ErrorsCut)
	unlock, err := h.mgr.lockSessionTree(h.ctx, session)
	require.NoError(t, err)
	require.NoError(t, h.mgr.endSessionBlock(h.ctx, session))
	unlock()
	stored := h.execution(id, "Ask")
	assert.LessOrEqual(t, len(stored.Reason), pipelinestore.HandedOnBytes)
	assert.True(t, strings.HasSuffix(stored.Reason, "the cause"))
	var cut bool
	require.NoError(
		t,
		h.db.QueryRowContext(h.ctx, `SELECT errors_cut FROM run_blocks WHERE id = ?`, stored.ID).Scan(&cut),
	)
	assert.True(t, cut)
}

// blockedRespond holds every model call until the test ends.
func blockedRespond(t *testing.T) (func(string, []llmwire.Message) *llmwire.Response, <-chan struct{}) {
	t.Helper()
	entered, release := make(chan struct{}), make(chan struct{})
	t.Cleanup(func() { close(release) })
	var once sync.Once
	return func(string, []llmwire.Message) *llmwire.Response {
		once.Do(func() { close(entered) })
		<-release
		return textReply("too late")
	}, entered
}

// park fires the budget of the block's session while its model call is held, and waits until the tree is parked.
func park(t *testing.T, h *harness, session int64, release chan struct{}) {
	t.Helper()
	seconds := int64(60)
	_, err := h.store.Arm(h.ctx, budget.Mutation{
		RootSessionID: session, InputID: 1, DurationSeconds: &seconds, Receipt: "Budget armed",
	})
	require.NoError(t, err)
	_, err = h.db.ExecContext(h.ctx, `UPDATE session_budgets SET armed_at = ? WHERE root_session_id = ?`,
		time.Now().UTC().Add(-time.Hour), session)
	require.NoError(t, err)
	close(release)
	h.waitWalk("session is parked", func() bool {
		return h.session(session).Status == sessionwire.SessionStatusStopped && !h.mgr.parks.active(session)
	})
}
