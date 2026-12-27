package daemon

import (
	"context"
	"fmt"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/controllerapi"
	"github.com/pilat/coagent/internal/sessionevent"
)

func TestManager_NormalCompletion(t *testing.T) {
	h, factory, ch := newMockHarness(t)
	mgr, s := h.mgr, h.store
	sess := &mockSession{completeAfter: 50 * time.Millisecond}
	factory.nextSess = sess
	ctx := context.Background()
	pid := testProject(t, s, t.TempDir())
	id, err := mgr.Send(ctx, pid, "hi", "", nil)
	require.NoError(t, err)
	ch.waitState(id, controllerapi.StateIdle)

	// Verify session removed from in-memory map
	assert.False(t, mgr.HasActiveLoop(id))
}

func TestManager_ErrorPath(t *testing.T) {
	h, factory, ch := newMockHarness(t)
	mgr, s := h.mgr, h.store
	sess := &mockSession{completeAfter: 50 * time.Millisecond, runErr: fmt.Errorf("something went wrong")}
	factory.nextSess = sess
	ctx := context.Background()
	pid := testProject(t, s, t.TempDir())
	id, err := mgr.Send(ctx, pid, "init", "", nil)
	require.NoError(t, err)

	// A model error publishes its message and leaves the session idle and resumable rather than killing it.
	var errMessage string
	ch.waitFor(t, "error and idle", func(events []controllerapi.SessionNotification) bool {
		for _, sn := range events {
			if sn.SessionID != id {
				continue
			}
			if sn.Notification.Type == sessionevent.NotifyMessage {
				errMessage = sn.Notification.Message
			}
			if sn.Notification.Type == sessionevent.NotifyStateChanged &&
				sn.Notification.Status == controllerapi.StateIdle {
				return true
			}
		}
		return false
	})
	assert.Contains(t, errMessage, "something went wrong")
}

func TestStopWaitsForACancelledRunnerOutsideTheFence(t *testing.T) {
	h := newHarness(t, harnessOptions{respond: trivialRespond})
	root := h.createRoot(nil)
	synctest.Test(t, func(t *testing.T) {
		runnerCtx, cancel := context.WithCancel(h.ctx)
		rs := newRunner(cancel, h.workDir(), h.session(root), waitingRunner{sessionID: root}, false)
		require.True(t, h.mgr.runners.tryAdmit(false, 0))
		_, registered := h.mgr.runners.register(rs)
		require.True(t, registered)
		stopped := make(chan error, 1)
		go func() { stopped <- h.mgr.stop(h.ctx, lifecycleInput(h.ctx, t, h.mgr, root, "/stop")) }()
		waitForScenarioSignal(t, runnerCtx.Done(), "stop cancels the held runner")
		fenceCtx, fenceCancel := context.WithTimeout(h.ctx, time.Second)
		defer fenceCancel()
		unlock, err := h.mgr.lockSessionTree(fenceCtx, root)
		require.NoError(t, err, "stop must wait for the cancelled runner outside the tree fence")
		finalized := make(chan struct{})
		go func() {
			h.mgr.finishRunner(runnerCtx, rs, runOutcome{}, nil)
			close(finalized)
		}()
		// Quiescence proves finalization reached the held fence rather than only entering its goroutine.
		synctest.Wait()
		select {
		case <-rs.Done():
			assert.Fail(t, "cancelled runner joined before its fenced finalization")
		default:
		}
		assert.True(t, h.mgr.HasActiveLoop(root), "runner removal cannot cross the held fence")
		select {
		case <-finalized:
			assert.Fail(t, "runner finalization crossed the held fence")
		default:
		}
		unlock()
		waitForScenarioSignal(t, rs.Done(), "runner join follows finalization")
		assert.False(t, h.mgr.HasActiveLoop(root), "the runner is removed before its join returns")
		waitForScenarioSignal(t, finalized, "runner finalization returns")
		require.NoError(t, <-stopped)
	})
}
