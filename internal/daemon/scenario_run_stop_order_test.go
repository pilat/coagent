package daemon

import (
	"context"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/budget"
	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/sessionwire"
)

type heldLifecycleStore struct {
	Store
	entered chan struct{}
	release chan struct{}
	once    sync.Once
}

func TestHarnessScenario_StopRunRepeatedWhileItsSessionIsEnding(t *testing.T) {
	for _, command := range []string{"/stop", "/kill"} {
		t.Run(command, func(t *testing.T) {
			respond, entered := blockedRespond(t)
			h := newHarness(t, harnessOptions{respond: respond})
			store := &heldLifecycleStore{Store: h.mgr.store, entered: make(chan struct{}), release: make(chan struct{})}
			h.mgr.store = store
			t.Cleanup(func() { closeOnce(store.release) })
			id := h.startRun(onlyAsk("work"), nil)
			waitForScenarioSignal(t, entered, "working block")
			session := h.execution(id, "Ask").SessionID
			first := make(chan error, 1)
			go func() {
				if command == "/stop" {
					first <- h.mgr.StopRun(h.ctx, id, "")
				} else {
					first <- h.mgr.sendToSession(h.ctx, session, command)
				}
			}()
			waitForScenarioSignal(t, store.entered, "accepted lifecycle command")
			require.NoError(t, h.mgr.StopRun(h.ctx, id, ""), "an accepted stop or kill is already ending the session")
			closeOnce(store.release)
			require.NoError(t, <-first)
			assert.Equal(t, controllerapi.RunStopped, h.runDetails(id).Run.State)
		})
	}
}

func TestHarnessScenario_StopEndsABlockWhileItsBudgetIsFired(t *testing.T) {
	respond, entered := blockedRespond(t)
	h := newHarness(t, harnessOptions{respond: respond})
	id := h.startRun(askThen(controllerapi.OnAlways), nil)
	waitForScenarioSignal(t, entered, "working block")
	session := h.execution(id, "Ask").SessionID
	seconds := int64(60)
	armed, err := h.store.Arm(h.ctx, budget.Mutation{
		RootSessionID: session, InputID: 1, DurationSeconds: &seconds, Receipt: "Budget armed",
	})
	require.NoError(t, err)
	_, _, err = h.store.FireBudget(h.ctx, session, armed.Generation, "cost", 1, "checkpoint")
	require.NoError(t, err)
	h.say(session, "/stop")
	assert.Equal(t, controllerapi.RunStopped, h.runDetails(id).Run.State)
	assert.Equal(t, controllerapi.BlockStopped, h.execution(id, "Ask").State)
	assert.Zero(t, h.execution(id, "Next").SessionID)
}

func TestHarnessScenario_RestartOfABudgetParkKeepsItsBlockRunning(t *testing.T) {
	respond, entered := blockedRespond(t)
	first := newHarness(t, harnessOptions{respond: respond})
	id := first.startRun(askThen(controllerapi.OnAlways), nil)
	waitForScenarioSignal(t, entered, "working block")
	session := first.execution(id, "Ask").SessionID
	limit := 1.0
	armed, err := first.store.Arm(first.ctx, budget.Mutation{
		RootSessionID: session, InputID: 1, CostLimitUSD: &limit, Receipt: "Budget armed",
	})
	require.NoError(t, err)
	_, _, err = first.store.FireBudget(first.ctx, session, armed.Generation, "cost", 2, "checkpoint")
	require.NoError(t, err)
	stopping, err := first.store.StopFiredBudgetRoot(first.ctx, session)
	require.NoError(t, err)
	require.True(t, stopping)
	second := first.restart(trivialRespond)
	require.NoError(t, second.mgr.Start(second.ctx))
	require.Equal(t, controllerapi.BlockRunning, second.execution(id, "Ask").State)
	require.Equal(t, controllerapi.RunRunning, second.runDetails(id).Run.State)
	second.reply(session, "continue after parking", "done")
	second.waitRun(id, controllerapi.RunSucceeded)
}

func (s *heldLifecycleStore) BeginLifecycleInput(
	ctx context.Context, inputID int64, command, content string,
) (*sessionwire.OutputCommit, error) {
	result, err := s.Store.BeginLifecycleInput(ctx, inputID, command, content)
	if err == nil {
		s.once.Do(func() { close(s.entered) })
		<-s.release
	}

	return result, err
}
