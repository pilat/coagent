package daemon

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/sessionevent"
)

func TestKill_JoinsARootRunnerRegisteredDuringItsJoin(t *testing.T) {
	h := newHarness(t, harnessOptions{respond: trivialRespond})
	root := h.createRoot(nil)
	h.agentClient(root)
	firstCtx, cancelFirst := context.WithCancel(h.ctx)
	defer cancelFirst()
	first := newRunner(cancelFirst, h.workDir(), h.session(root), waitingRunner{sessionID: root}, false)
	require.True(t, h.mgr.runners.tryAdmit(false, 0))
	_, registered := h.mgr.runners.register(first)
	require.True(t, registered)
	events := h.collect()
	killed := make(chan error, 1)
	go func() {
		ending := h.treeEnding(root)
		defer ending.end()
		killed <- h.mgr.killLocked(h.ctx, root, ending)
	}()
	waitForScenarioSignal(t, firstCtx.Done(), "kill cancels its original root runner")
	unlock, err := h.mgr.lockSessionTree(h.ctx, root)
	require.NoError(t, err)
	h.mgr.releaseRunner(first)
	nextCtx, cancelNext := context.WithCancel(h.ctx)
	next := newRunner(cancelNext, h.workDir(), h.session(root), waitingRunner{sessionID: root}, false)
	require.True(t, h.mgr.runners.tryAdmit(false, 0))
	_, registered = h.mgr.runners.register(next)
	require.True(t, registered)
	joined := make(chan struct{})
	go func() {
		<-nextCtx.Done()
		release, lockErr := h.mgr.lockSessionTree(context.WithoutCancel(nextCtx), root)
		require.NoError(t, lockErr)
		h.mgr.releaseRunner(next)
		release()
		close(joined)
	}()
	t.Cleanup(func() {
		cancelNext()
		waitForScenarioSignal(t, joined, "replacement runner cleanup")
	})
	unlock()
	require.NoError(t, receiveRetirementValue(t, killed))
	require.ErrorIs(t, nextCtx.Err(), context.Canceled, "kill must cancel the replacement root runner")
	assert.False(t, h.mgr.HasActiveLoop(root), "kill must join every root runner before ending its agent")
	assert.Nil(t, h.treeAgent(root))
	assert.NotNil(t, h.session(root).KilledAt)
	events.waitState(root, controllerapi.StateIdle)
	count := 0
	for _, event := range events.snapshot() {
		if event.SessionID == root && event.Notification.Type == sessionevent.NotifyMessage &&
			event.Notification.Message == "Stopping session..." {
			count++
		}
	}
	assert.Equal(t, 1, count)
}
