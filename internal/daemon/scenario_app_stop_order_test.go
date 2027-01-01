package daemon

import (
	"fmt"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/sessionstore"
	"github.com/pilat/coagent/internal/sessionwire"
)

func TestAppStopMeetsTheOperatorsStop(t *testing.T) {
	respond, entered := blockedRespond(t)
	h := newHarness(t, harnessOptions{respond: respond})
	store := &heldLifecycleStore{Store: h.mgr.store, entered: make(chan struct{}), release: make(chan struct{})}
	h.mgr.store = store
	t.Cleanup(func() { closeOnce(store.release) })
	target, err := h.mgr.SpawnForApp(h.ctx, "bot", h.workDir(), "")
	require.NoError(t, err)
	h.startInboxWake()
	_, err = h.mgr.SendForApp(h.ctx, "bot", target, "work", "", nil)
	require.NoError(t, err)
	waitForScenarioSignal(t, entered, "working app session")

	ending := h.treeEnding(target)
	releaseEnding := sync.OnceFunc(ending.end)
	t.Cleanup(releaseEnding)
	operatorDone, appDone := make(chan struct{}), make(chan struct{})
	var operatorErr, appErr error
	var resolved int64
	go func() {
		defer close(operatorDone)
		operatorErr = h.mgr.sendToSession(h.ctx, target, "/stop")
	}()
	go func() {
		defer close(appDone)
		resolved, appErr = h.mgr.StopForApp(h.ctx, "bot", target)
	}()
	h.waitUntil("both stop commands queued before admission", func() bool {
		pending, err := h.store.ListPending(h.ctx, target)
		return err == nil && len(pending) == 2 && pending[0].RawContent == "/stop" && pending[1].RawContent == "/stop"
	})
	releaseEnding()

	waitForScenarioSignal(t, store.entered, "a stop command is admitted")
	require.Equal(t, sessionwire.SessionStatusStopping, h.session(target).Status)
	assertAppTurnOver(t, h, target, target, false)
	before := endRowCounts(t, h, target)
	_, err = h.mgr.SendForApp(h.ctx, "bot", target, "too late", "", nil)
	require.EqualError(t, err, fmt.Sprintf("session #%d is stopping; try again shortly", target))
	assert.Equal(t, before, endRowCounts(t, h, target))
	closeOnce(store.release)

	waitForScenarioSignal(t, operatorDone, "operator stop returns")
	require.NoError(t, operatorErr)
	waitForScenarioSignal(t, appDone, "app stop returns")
	require.NoError(t, appErr)
	assert.Equal(t, target, resolved)
	assert.Equal(t, sessionwire.SessionStatusStopped, h.session(target).Status)
	assert.False(t, h.mgr.HasActiveLoop(target))
	assert.Equal(t, 1, h.countOutbox(target, func(text string) bool {
		return text == sessionstore.StopTerminalContent+"\nCancelled background processes: 0"
	}))
	assertAppTurnOver(t, h, target, target, true)
}
