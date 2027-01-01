package daemon

import (
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/budget"
	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/llmwire"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestAppTurnOverAfterAnEmptyResponse(t *testing.T) {
	for _, followUp := range []bool{false, true} {
		name := "first response"
		if followUp {
			name = "answer then empty follow-up"
		}
		t.Run(name, func(t *testing.T) {
			var h *harness
			var target int64
			var queueOnce sync.Once
			queued := make(chan error, 1)
			h = newAppHarness(t, func(_ string, messages []llmwire.Message) *llmwire.Response {
				if !followUp || hasUserContaining(messages, "another question") {
					return &llmwire.Response{FinishType: llmwire.FinishStop}
				}
				if hasUserContaining(messages, completionNudgeMarker) {
					queueOnce.Do(func() {
						_, err := h.mgr.SendForApp(h.ctx, "bot", target, "another question", "", nil)
						queued <- err
					})
				}
				return textReply("first answer")
			})
			var err error
			target, err = h.mgr.SpawnForApp(h.ctx, "bot", h.workDir(), "")
			require.NoError(t, err)
			_, err = h.mgr.SendForApp(h.ctx, "bot", target, "work", "", nil)
			require.NoError(t, err)
			assertAppTurnOver(t, h, target, target, false)
			h.startInboxWake()
			if followUp {
				require.NoError(t, receiveRetirementValue(t, queued))
			}
			h.waitUntil("empty response ended the turn", func() bool {
				return h.session(target).Status == sessionwire.SessionStatusError && !h.mgr.HasActiveLoop(target)
			})
			assert.Equal(t, 1, h.countOutbox(target, func(text string) bool {
				return strings.Contains(text, "consecutive empty responses. Session paused")
			}))
			if followUp {
				assert.Equal(t, 1, h.countOutbox(target, func(text string) bool { return text == "first answer" }))
				assert.True(t, hasUserContaining(h.messages(target), "another question"))
			}
			assertAppTurnOver(t, h, target, target, true)
		})
	}
}

func TestAppTurnOverAfterABudgetPark(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	h := newAppHarness(t, func(string, []llmwire.Message) *llmwire.Response {
		closeOnce(entered)
		<-release
		return textReply("out of time")
	})
	t.Cleanup(func() { closeOnce(release) })
	target, err := h.mgr.SpawnForApp(h.ctx, "bot", h.workDir(), "")
	require.NoError(t, err)
	h.startInboxWake()
	_, err = h.mgr.SendForApp(h.ctx, "bot", target, "work", "", nil)
	require.NoError(t, err)
	waitForScenarioSignal(t, entered, "budgeted turn")
	assertAppTurnOver(t, h, target, target, false)
	park(t, h, target, release)

	checkpoint, err := h.store.Get(h.ctx, target)
	require.NoError(t, err)
	assert.Equal(t, budget.Fired, checkpoint.State)
	assert.Equal(t, 1, h.countOutbox(target, func(text string) bool {
		return strings.HasPrefix(strings.ToLower(text), "budget checkpoint reached")
	}))
	assertAppTurnOver(t, h, target, target, true)
}

func TestHarnessScenario_ABlockEndsWhenRecoveryCannotStartItsSession(t *testing.T) {
	h := newHarness(t, harnessOptions{respond: func(string, []llmwire.Message) *llmwire.Response {
		t.Error("failed recovery reached the model")
		return textReply("unexpected answer")
	}})
	h.mgr.processStore = &failedOccupancyQuery{Store: h.mgr.processStore}
	holdRunnerCapacity(t, h)
	id := h.startRun(onlyAsk("work"), nil)
	target := h.execution(id, "Ask").SessionID
	require.Positive(t, target)
	h.waitUntil("block session waits for an admission slot", func() bool {
		return h.mgr.WaitingForAdmission(target)
	})
	h.mgr.unrecovered.Store(target, true)
	_, err := h.mgr.SendForApp(h.ctx, "bot", target, "more context", "", nil)
	require.NoError(t, err)
	h.waitUntil("failed recovery ends the run", func() bool {
		return h.runDetails(id).Run.State == controllerapi.RunFailed
	})

	block := h.execution(id, "Ask")
	assert.Equal(t, controllerapi.BlockFailed, block.State)
	assert.Contains(t, block.Reason, "list leftover processes for tree")
	assert.Equal(t, sessionwire.SessionStatusError, h.session(target).Status)
	assert.False(t, h.mgr.HasActiveLoop(target))
	require.Len(t, lossErrorRows(h, target), 1)
	pending, err := h.store.ListPending(h.ctx, target)
	require.NoError(t, err)
	require.Len(t, pending, 2)
	assert.Equal(t, "more context", pending[1].RawContent)
}
